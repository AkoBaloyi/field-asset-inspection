package external

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// MockLinkStore provides an in-memory implementation for testing.
type MockLinkStore struct {
	links      map[string]*ExternalLink
	accessLogs map[uuid.UUID][]ExternalAccessLog
}

func NewMockLinkStore() *MockLinkStore {
	return &MockLinkStore{
		links:      make(map[string]*ExternalLink),
		accessLogs: make(map[uuid.UUID][]ExternalAccessLog),
	}
}

func (m *MockLinkStore) Store(link *ExternalLink) {
	m.links[link.Token] = link
}

func (m *MockLinkStore) Get(token string) *ExternalLink {
	return m.links[token]
}

func (m *MockLinkStore) Revoke(token string) bool {
	if link, exists := m.links[token]; exists {
		link.IsRevoked = true
		return true
	}
	return false
}

func (m *MockLinkStore) LogAccess(linkID uuid.UUID, ipAddress, userAgent string) *ExternalAccessLog {
	log := &ExternalAccessLog{
		ID:         uuid.New(),
		LinkID:     linkID,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		AccessedAt: time.Now(),
	}
	m.accessLogs[linkID] = append(m.accessLogs[linkID], *log)
	
	// Increment access count on the link
	for _, link := range m.links {
		if link.ID == linkID {
			link.AccessCount++
			break
		}
	}
	
	return log
}

func (m *MockLinkStore) GetAccessLogs(linkID uuid.UUID) []ExternalAccessLog {
	return m.accessLogs[linkID]
}

// generateLink creates a link with the given parameters for testing.
func generateLink(inspectionID, createdBy uuid.UUID, expiresIn time.Duration) *ExternalLink {
	token, _ := generateSecureToken()
	return &ExternalLink{
		ID:           uuid.New(),
		Token:        token,
		InspectionID: inspectionID,
		CreatedBy:    createdBy,
		ExpiresAt:    time.Now().Add(expiresIn),
		IsRevoked:    false,
		AccessCount:  0,
		CreatedAt:    time.Now(),
	}
}

// validateLink checks if a link is valid (not expired, not revoked).
func validateLink(link *ExternalLink) (bool, string) {
	if link == nil {
		return false, "link not found"
	}
	if link.IsRevoked {
		return false, "link has been revoked"
	}
	if time.Now().After(link.ExpiresAt) {
		return false, "link expired"
	}
	return true, ""
}

// =============================================================================
// Property 12: External Link Generation
// For any external link request by an authorized user, the system SHALL generate
// a unique, time-limited token that provides read-only access to the specified inspection.
// Validates: Requirements 4.1
// =============================================================================

func TestProperty12_ExternalLinkGeneration(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property 12.1: Generated tokens are unique
	properties.Property("generated tokens are unique", prop.ForAll(
		func(count int) bool {
			tokens := make(map[string]bool)
			for i := 0; i < count; i++ {
				token, err := generateSecureToken()
				if err != nil {
					return false
				}
				if tokens[token] {
					return false // Duplicate found
				}
				tokens[token] = true
			}
			return true
		},
		gen.IntRange(10, 50),
	))

	// Property 12.2: Generated tokens have correct length (64 hex chars = 32 bytes)
	properties.Property("generated tokens have correct length", prop.ForAll(
		func(_ int) bool {
			token, err := generateSecureToken()
			if err != nil {
				return false
			}
			return len(token) == 64
		},
		gen.Int(),
	))


	// Property 12.3: Links are associated with correct inspection
	properties.Property("links are associated with correct inspection", prop.ForAll(
		func(inspectionIDBytes, createdByBytes []byte) bool {
			inspectionID := uuid.New()
			createdBy := uuid.New()
			
			link := generateLink(inspectionID, createdBy, 24*time.Hour)
			
			return link.InspectionID == inspectionID && link.CreatedBy == createdBy
		},
		gen.SliceOfN(16, gen.UInt8()),
		gen.SliceOfN(16, gen.UInt8()),
	))

	// Property 12.4: Links have correct expiration time
	properties.Property("links have correct expiration time", prop.ForAll(
		func(hours int) bool {
			duration := time.Duration(hours) * time.Hour
			before := time.Now()
			link := generateLink(uuid.New(), uuid.New(), duration)
			after := time.Now()
			
			expectedMin := before.Add(duration)
			expectedMax := after.Add(duration)
			
			return !link.ExpiresAt.Before(expectedMin) && !link.ExpiresAt.After(expectedMax)
		},
		gen.IntRange(1, 168), // 1 hour to 1 week
	))

	// Property 12.5: New links are not revoked
	properties.Property("new links are not revoked", prop.ForAll(
		func(_ int) bool {
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			return !link.IsRevoked
		},
		gen.Int(),
	))

	// Property 12.6: New links have zero access count
	properties.Property("new links have zero access count", prop.ForAll(
		func(_ int) bool {
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			return link.AccessCount == 0
		},
		gen.Int(),
	))

	// Property 12.7: Valid links pass validation
	properties.Property("valid links pass validation", prop.ForAll(
		func(hours int) bool {
			link := generateLink(uuid.New(), uuid.New(), time.Duration(hours)*time.Hour)
			valid, _ := validateLink(link)
			return valid
		},
		gen.IntRange(1, 168),
	))

	// Property 12.8: Expired links fail validation
	properties.Property("expired links fail validation", prop.ForAll(
		func(_ int) bool {
			link := generateLink(uuid.New(), uuid.New(), -1*time.Hour) // Already expired
			valid, msg := validateLink(link)
			return !valid && msg == "link expired"
		},
		gen.Int(),
	))

	properties.TestingRun(t)
}

// =============================================================================
// Property 16: Link Revocation
// For any revoked external link, subsequent access attempts SHALL fail immediately.
// Validates: Requirements 4.6
// =============================================================================

func TestProperty16_LinkRevocation(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property 16.1: Revoked links fail validation
	properties.Property("revoked links fail validation", prop.ForAll(
		func(_ int) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			// Verify link is valid before revocation
			validBefore, _ := validateLink(store.Get(link.Token))
			if !validBefore {
				return false
			}
			
			// Revoke the link
			store.Revoke(link.Token)
			
			// Verify link fails validation after revocation
			validAfter, msg := validateLink(store.Get(link.Token))
			return !validAfter && msg == "link has been revoked"
		},
		gen.Int(),
	))

	// Property 16.2: Revocation is immediate
	properties.Property("revocation is immediate", prop.ForAll(
		func(_ int) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			// Revoke and immediately check
			store.Revoke(link.Token)
			revokedLink := store.Get(link.Token)
			
			return revokedLink.IsRevoked
		},
		gen.Int(),
	))

	// Property 16.3: Revocation persists
	properties.Property("revocation persists", prop.ForAll(
		func(accessAttempts int) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			store.Revoke(link.Token)
			
			// Multiple access attempts should all fail
			for i := 0; i < accessAttempts; i++ {
				valid, _ := validateLink(store.Get(link.Token))
				if valid {
					return false
				}
			}
			return true
		},
		gen.IntRange(1, 10),
	))

	// Property 16.4: Revocation of non-existent link returns false
	properties.Property("revocation of non-existent link returns false", prop.ForAll(
		func(_ int) bool {
			store := NewMockLinkStore()
			return !store.Revoke("non-existent-token")
		},
		gen.Int(),
	))

	// Property 16.5: Only specified link is revoked
	properties.Property("only specified link is revoked", prop.ForAll(
		func(linkCount int) bool {
			store := NewMockLinkStore()
			links := make([]*ExternalLink, linkCount)
			
			// Create multiple links
			for i := 0; i < linkCount; i++ {
				links[i] = generateLink(uuid.New(), uuid.New(), 24*time.Hour)
				store.Store(links[i])
			}
			
			if linkCount == 0 {
				return true
			}
			
			// Revoke only the first link
			store.Revoke(links[0].Token)
			
			// First link should be revoked
			if !store.Get(links[0].Token).IsRevoked {
				return false
			}
			
			// Other links should not be revoked
			for i := 1; i < linkCount; i++ {
				if store.Get(links[i].Token).IsRevoked {
					return false
				}
			}
			
			return true
		},
		gen.IntRange(1, 10),
	))

	properties.TestingRun(t)
}


// =============================================================================
// Property 15: External Access Logging
// For any external link access, the system SHALL create an access log entry
// with timestamp, IP address, and link identifier.
// Validates: Requirements 4.5
// =============================================================================

func TestProperty15_ExternalAccessLogging(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property 15.1: Access logs are created with correct link ID
	properties.Property("access logs are created with correct link ID", prop.ForAll(
		func(ipOctets []uint8) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			ipAddress := formatIP(ipOctets)
			log := store.LogAccess(link.ID, ipAddress, "TestAgent/1.0")
			
			return log.LinkID == link.ID
		},
		gen.SliceOfN(4, gen.UInt8()),
	))

	// Property 15.2: Access logs contain IP address
	properties.Property("access logs contain IP address", prop.ForAll(
		func(ipOctets []uint8) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			ipAddress := formatIP(ipOctets)
			log := store.LogAccess(link.ID, ipAddress, "TestAgent/1.0")
			
			return log.IPAddress == ipAddress
		},
		gen.SliceOfN(4, gen.UInt8()),
	))

	// Property 15.3: Access logs contain user agent
	properties.Property("access logs contain user agent", prop.ForAll(
		func(userAgent string) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			log := store.LogAccess(link.ID, "192.168.1.1", userAgent)
			
			return log.UserAgent == userAgent
		},
		gen.AnyString(),
	))

	// Property 15.4: Access logs have timestamp
	properties.Property("access logs have timestamp", prop.ForAll(
		func(_ int) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			before := time.Now()
			log := store.LogAccess(link.ID, "192.168.1.1", "TestAgent/1.0")
			after := time.Now()
			
			return !log.AccessedAt.Before(before) && !log.AccessedAt.After(after)
		},
		gen.Int(),
	))

	// Property 15.5: Multiple accesses create multiple logs
	properties.Property("multiple accesses create multiple logs", prop.ForAll(
		func(accessCount int) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			for i := 0; i < accessCount; i++ {
				store.LogAccess(link.ID, "192.168.1.1", "TestAgent/1.0")
			}
			
			logs := store.GetAccessLogs(link.ID)
			return len(logs) == accessCount
		},
		gen.IntRange(1, 20),
	))

	// Property 15.6: Access count is incremented
	properties.Property("access count is incremented", prop.ForAll(
		func(accessCount int) bool {
			store := NewMockLinkStore()
			link := generateLink(uuid.New(), uuid.New(), 24*time.Hour)
			store.Store(link)
			
			for i := 0; i < accessCount; i++ {
				store.LogAccess(link.ID, "192.168.1.1", "TestAgent/1.0")
			}
			
			// Find the link and check access count
			storedLink := store.Get(link.Token)
			return storedLink.AccessCount == accessCount
		},
		gen.IntRange(1, 20),
	))

	properties.TestingRun(t)
}

// formatIP formats IP octets as a string.
func formatIP(octets []uint8) string {
	if len(octets) < 4 {
		return "0.0.0.0"
	}
	return string(rune('0'+octets[0]%10)) + "." +
		string(rune('0'+octets[1]%10)) + "." +
		string(rune('0'+octets[2]%10)) + "." +
		string(rune('0'+octets[3]%10))
}

// =============================================================================
// Additional Property Tests for Link Service
// =============================================================================

func TestProperty_TokenSecurityProperties(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property: Tokens are hexadecimal
	properties.Property("tokens are hexadecimal", prop.ForAll(
		func(_ int) bool {
			token, err := generateSecureToken()
			if err != nil {
				return false
			}
			for _, c := range token {
				if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
					return false
				}
			}
			return true
		},
		gen.Int(),
	))

	// Property: Tokens have sufficient entropy (256 bits = 32 bytes = 64 hex chars)
	properties.Property("tokens have sufficient entropy", prop.ForAll(
		func(_ int) bool {
			token, err := generateSecureToken()
			if err != nil {
				return false
			}
			// 64 hex characters = 32 bytes = 256 bits
			return len(token) == 64
		},
		gen.Int(),
	))

	properties.TestingRun(t)
}

func TestProperty_LinkExpirationBehavior(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property: Links with positive duration are valid
	properties.Property("links with positive duration are valid", prop.ForAll(
		func(minutes int) bool {
			link := generateLink(uuid.New(), uuid.New(), time.Duration(minutes)*time.Minute)
			valid, _ := validateLink(link)
			return valid
		},
		gen.IntRange(1, 10080), // 1 minute to 1 week
	))

	// Property: Links with zero or negative duration are expired
	properties.Property("links with zero or negative duration are expired", prop.ForAll(
		func(minutes int) bool {
			link := generateLink(uuid.New(), uuid.New(), time.Duration(-minutes)*time.Minute)
			valid, msg := validateLink(link)
			return !valid && msg == "link expired"
		},
		gen.IntRange(1, 1440), // 1 minute to 1 day in the past
	))

	properties.TestingRun(t)
}


// =============================================================================
// Property 14: Report Hash Generation and Verification
// For any PDF report, the system SHALL compute a SHA-256 hash, and the verification
// endpoint SHALL return valid for matching hashes and invalid for non-matching hashes.
// Validates: Requirements 4.3, 4.4
// =============================================================================

func TestProperty14_ReportHashGenerationAndVerification(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property 14.1: Hash is deterministic (same content produces same hash)
	properties.Property("hash is deterministic", prop.ForAll(
		func(content []byte) bool {
			hash1 := GenerateHash(content)
			hash2 := GenerateHash(content)
			return hash1 == hash2
		},
		gen.SliceOf(gen.UInt8()),
	))

	// Property 14.2: Hash has correct length (64 hex chars = 32 bytes = SHA-256)
	properties.Property("hash has correct length", prop.ForAll(
		func(content []byte) bool {
			hash := GenerateHash(content)
			return len(hash) == 64
		},
		gen.SliceOf(gen.UInt8()),
	))

	// Property 14.3: Different content produces different hashes
	properties.Property("different content produces different hashes", prop.ForAll(
		func(content1, content2 []byte) bool {
			// Skip if contents are equal
			if len(content1) == len(content2) {
				equal := true
				for i := range content1 {
					if content1[i] != content2[i] {
						equal = false
						break
					}
				}
				if equal {
					return true // Skip this case
				}
			}
			
			hash1 := GenerateHash(content1)
			hash2 := GenerateHash(content2)
			return hash1 != hash2
		},
		gen.SliceOfN(10, gen.UInt8()),
		gen.SliceOfN(10, gen.UInt8()),
	))

	// Property 14.4: Hash is hexadecimal
	properties.Property("hash is hexadecimal", prop.ForAll(
		func(content []byte) bool {
			hash := GenerateHash(content)
			for _, c := range hash {
				if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
					return false
				}
			}
			return true
		},
		gen.SliceOf(gen.UInt8()),
	))

	// Property 14.5: Empty content produces valid hash
	properties.Property("empty content produces valid hash", prop.ForAll(
		func(_ int) bool {
			hash := GenerateHash([]byte{})
			return len(hash) == 64
		},
		gen.Int(),
	))

	// Property 14.6: Hash verification with mock store
	properties.Property("stored hash can be verified", prop.ForAll(
		func(content []byte) bool {
			store := NewMockHashStore()
			inspectionID := uuid.New()
			generatedBy := uuid.New()
			
			// Store the hash
			reportHash := store.Store(inspectionID, generatedBy, content, "")
			
			// Verify the hash
			verification := store.Verify(reportHash.ReportHash)
			
			return verification.IsValid && verification.InspectionID == inspectionID
		},
		gen.SliceOf(gen.UInt8()),
	))

	// Property 14.7: Non-existent hash returns invalid
	properties.Property("non-existent hash returns invalid", prop.ForAll(
		func(content []byte) bool {
			store := NewMockHashStore()
			hash := GenerateHash(content)
			
			verification := store.Verify(hash)
			
			return !verification.IsValid && verification.Message == "hash not found in system"
		},
		gen.SliceOf(gen.UInt8()),
	))

	// Property 14.8: Modified content fails verification
	properties.Property("modified content fails verification", prop.ForAll(
		func(content []byte) bool {
			if len(content) == 0 {
				return true // Skip empty content
			}
			
			store := NewMockHashStore()
			inspectionID := uuid.New()
			generatedBy := uuid.New()
			
			// Store the original hash
			store.Store(inspectionID, generatedBy, content, "")
			
			// Modify content
			modifiedContent := make([]byte, len(content))
			copy(modifiedContent, content)
			modifiedContent[0] = modifiedContent[0] ^ 0xFF // Flip bits
			
			// Verify modified content
			modifiedHash := GenerateHash(modifiedContent)
			verification := store.Verify(modifiedHash)
			
			return !verification.IsValid
		},
		gen.SliceOfN(10, gen.UInt8()),
	))

	properties.TestingRun(t)
}

// MockHashStore provides an in-memory implementation for testing hash operations.
type MockHashStore struct {
	hashes map[string]*ReportHash
}

func NewMockHashStore() *MockHashStore {
	return &MockHashStore{
		hashes: make(map[string]*ReportHash),
	}
}

func (m *MockHashStore) Store(inspectionID, generatedBy uuid.UUID, content []byte, reportURL string) *ReportHash {
	hashValue := GenerateHash(content)
	reportHash := &ReportHash{
		ID:           uuid.New(),
		InspectionID: inspectionID,
		ReportHash:   hashValue,
		ReportURL:    reportURL,
		GeneratedAt:  time.Now(),
		GeneratedBy:  generatedBy,
	}
	m.hashes[hashValue] = reportHash
	return reportHash
}

func (m *MockHashStore) Verify(hashValue string) *ReportVerification {
	if rh, exists := m.hashes[hashValue]; exists {
		return &ReportVerification{
			ReportHash:   hashValue,
			IsValid:      true,
			GeneratedAt:  rh.GeneratedAt,
			InspectionID: rh.InspectionID,
			Message:      "hash verified successfully",
		}
	}
	return &ReportVerification{
		ReportHash: hashValue,
		IsValid:    false,
		Message:    "hash not found in system",
	}
}

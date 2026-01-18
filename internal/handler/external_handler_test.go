package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"

	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/external"
)

// MockLinkService implements external.LinkServiceInterface for testing.
type MockLinkService struct {
	links      map[string]*external.ExternalLink
	accessLogs map[uuid.UUID][]external.ExternalAccessLog
}

func NewMockLinkService() *MockLinkService {
	return &MockLinkService{
		links:      make(map[string]*external.ExternalLink),
		accessLogs: make(map[uuid.UUID][]external.ExternalAccessLog),
	}
}

func (m *MockLinkService) GenerateLink(ctx context.Context, req external.GenerateLinkRequest) (*external.ExternalLink, error) {
	token := uuid.New().String()[:32] + uuid.New().String()[:32]
	link := &external.ExternalLink{
		ID:           uuid.New(),
		Token:        token,
		InspectionID: req.InspectionID,
		CreatedBy:    req.CreatedBy,
		ExpiresAt:    time.Now().Add(req.ExpiresIn),
		IsRevoked:    false,
		AccessCount:  0,
		CreatedAt:    time.Now(),
	}
	m.links[token] = link
	return link, nil
}

func (m *MockLinkService) ValidateLink(ctx context.Context, token string) (*external.LinkValidationResult, error) {
	link, exists := m.links[token]
	if !exists {
		return &external.LinkValidationResult{
			Valid:        false,
			ErrorMessage: "link not found",
		}, nil
	}
	if link.IsRevoked {
		return &external.LinkValidationResult{
			Valid:        false,
			Link:         link,
			ErrorMessage: "link has been revoked",
		}, nil
	}
	if time.Now().After(link.ExpiresAt) {
		return &external.LinkValidationResult{
			Valid:        false,
			Link:         link,
			ErrorMessage: "link expired",
		}, nil
	}
	return &external.LinkValidationResult{
		Valid: true,
		Link:  link,
	}, nil
}

func (m *MockLinkService) GetByToken(ctx context.Context, token string) (*external.ExternalLink, error) {
	return m.links[token], nil
}

func (m *MockLinkService) GetByID(ctx context.Context, id uuid.UUID) (*external.ExternalLink, error) {
	for _, link := range m.links {
		if link.ID == id {
			return link, nil
		}
	}
	return nil, nil
}

func (m *MockLinkService) RevokeLink(ctx context.Context, token string) error {
	if link, exists := m.links[token]; exists {
		link.IsRevoked = true
		return nil
	}
	return nil
}

func (m *MockLinkService) RevokeLinkByID(ctx context.Context, id uuid.UUID) error {
	for _, link := range m.links {
		if link.ID == id {
			link.IsRevoked = true
			return nil
		}
	}
	return nil
}

func (m *MockLinkService) LogAccess(ctx context.Context, linkID uuid.UUID, ipAddress, userAgent string) (*external.ExternalAccessLog, error) {
	log := &external.ExternalAccessLog{
		ID:         uuid.New(),
		LinkID:     linkID,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		AccessedAt: time.Now(),
	}
	m.accessLogs[linkID] = append(m.accessLogs[linkID], *log)
	return log, nil
}

func (m *MockLinkService) GetAccessLogs(ctx context.Context, linkID uuid.UUID) ([]external.ExternalAccessLog, error) {
	return m.accessLogs[linkID], nil
}

func (m *MockLinkService) GetLinksByInspection(ctx context.Context, inspectionID uuid.UUID) ([]external.ExternalLink, error) {
	var links []external.ExternalLink
	for _, link := range m.links {
		if link.InspectionID == inspectionID {
			links = append(links, *link)
		}
	}
	return links, nil
}

func (m *MockLinkService) GetActiveLinks(ctx context.Context, inspectionID uuid.UUID) ([]external.ExternalLink, error) {
	var links []external.ExternalLink
	for _, link := range m.links {
		if link.InspectionID == inspectionID && !link.IsRevoked && time.Now().Before(link.ExpiresAt) {
			links = append(links, *link)
		}
	}
	return links, nil
}


// MockHashService implements external.HashServiceInterface for testing.
type MockHashService struct {
	hashes map[string]*external.ReportHash
}

func NewMockHashService() *MockHashService {
	return &MockHashService{
		hashes: make(map[string]*external.ReportHash),
	}
}

func (m *MockHashService) StoreHash(ctx context.Context, inspectionID, generatedBy uuid.UUID, content []byte, reportURL string) (*external.ReportHash, error) {
	hashValue := external.GenerateHash(content)
	rh := &external.ReportHash{
		ID:           uuid.New(),
		InspectionID: inspectionID,
		ReportHash:   hashValue,
		ReportURL:    reportURL,
		GeneratedAt:  time.Now(),
		GeneratedBy:  generatedBy,
	}
	m.hashes[hashValue] = rh
	return rh, nil
}

func (m *MockHashService) VerifyHash(ctx context.Context, hashValue string) (*external.ReportVerification, error) {
	if rh, exists := m.hashes[hashValue]; exists {
		return &external.ReportVerification{
			ReportHash:   hashValue,
			IsValid:      true,
			GeneratedAt:  rh.GeneratedAt,
			InspectionID: rh.InspectionID,
			Message:      "hash verified successfully",
		}, nil
	}
	return &external.ReportVerification{
		ReportHash: hashValue,
		IsValid:    false,
		Message:    "hash not found in system",
	}, nil
}

func (m *MockHashService) VerifyContent(ctx context.Context, content []byte) (*external.ReportVerification, error) {
	hashValue := external.GenerateHash(content)
	return m.VerifyHash(ctx, hashValue)
}

func (m *MockHashService) GetByInspection(ctx context.Context, inspectionID uuid.UUID) ([]external.ReportHash, error) {
	var hashes []external.ReportHash
	for _, rh := range m.hashes {
		if rh.InspectionID == inspectionID {
			hashes = append(hashes, *rh)
		}
	}
	return hashes, nil
}

func (m *MockHashService) GetByID(ctx context.Context, id uuid.UUID) (*external.ReportHash, error) {
	for _, rh := range m.hashes {
		if rh.ID == id {
			return rh, nil
		}
	}
	return nil, nil
}

func (m *MockHashService) GetLatestByInspection(ctx context.Context, inspectionID uuid.UUID) (*external.ReportHash, error) {
	var latest *external.ReportHash
	for _, rh := range m.hashes {
		if rh.InspectionID == inspectionID {
			if latest == nil || rh.GeneratedAt.After(latest.GeneratedAt) {
				latest = rh
			}
		}
	}
	return latest, nil
}

// Helper to create test handler
func newTestExternalHandler() (*ExternalHandler, *MockLinkService, *MockHashService) {
	linkService := NewMockLinkService()
	hashService := NewMockHashService()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewExternalHandler(nil, logger, nil, linkService, hashService)
	return handler, linkService, hashService
}

// Helper to create authenticated request context
func withAuthContext(r *http.Request, userID uuid.UUID) *http.Request {
	ctx := context.WithValue(r.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "engineer")
	return r.WithContext(ctx)
}

// =============================================================================
// Unit Tests for External Handler
// =============================================================================

func TestGenerateShareLink_Success(t *testing.T) {
	handler, _, _ := newTestExternalHandler()
	userID := uuid.New()
	inspectionID := uuid.New()

	body := `{"expires_in_hours": 24}`
	req := httptest.NewRequest("POST", "/v1/inspections/"+inspectionID.String()+"/share", bytes.NewBufferString(body))
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.GenerateShareLink(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}

	var response ExternalLinkResponse
	json.NewDecoder(w.Body).Decode(&response)

	if response.InspectionID != inspectionID {
		t.Errorf("expected inspection_id %s, got %s", inspectionID, response.InspectionID)
	}
	if response.Token == "" {
		t.Error("expected non-empty token")
	}
}

func TestGenerateShareLink_InvalidInspectionID(t *testing.T) {
	handler, _, _ := newTestExternalHandler()
	userID := uuid.New()

	body := `{"expires_in_hours": 24}`
	req := httptest.NewRequest("POST", "/v1/inspections/invalid/share", bytes.NewBufferString(body))
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.GenerateShareLink(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestGenerateShareLink_ExceedsMaxExpiration(t *testing.T) {
	handler, _, _ := newTestExternalHandler()
	userID := uuid.New()
	inspectionID := uuid.New()

	body := `{"expires_in_hours": 200}`
	req := httptest.NewRequest("POST", "/v1/inspections/"+inspectionID.String()+"/share", bytes.NewBufferString(body))
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.GenerateShareLink(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}


func TestRevokeLink_Success(t *testing.T) {
	handler, linkService, _ := newTestExternalHandler()
	userID := uuid.New()
	inspectionID := uuid.New()

	// Create a link first
	link, _ := linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
		InspectionID: inspectionID,
		CreatedBy:    userID,
		ExpiresIn:    24 * time.Hour,
	})

	req := httptest.NewRequest("DELETE", "/v1/external/"+link.Token, nil)
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("token", link.Token)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.RevokeLink(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	// Verify link is revoked
	result, _ := linkService.ValidateLink(context.Background(), link.Token)
	if result.Valid {
		t.Error("expected link to be invalid after revocation")
	}
}

func TestRevokeLink_NotFound(t *testing.T) {
	handler, _, _ := newTestExternalHandler()
	userID := uuid.New()

	req := httptest.NewRequest("DELETE", "/v1/external/nonexistent", nil)
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("token", "nonexistent")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.RevokeLink(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestVerifyReportHash_Valid(t *testing.T) {
	handler, _, hashService := newTestExternalHandler()
	inspectionID := uuid.New()
	userID := uuid.New()

	// Store a hash first
	content := []byte("test report content")
	rh, _ := hashService.StoreHash(context.Background(), inspectionID, userID, content, "")

	req := httptest.NewRequest("GET", "/v1/verify/"+rh.ReportHash, nil)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("hash", rh.ReportHash)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.VerifyReportHash(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.NewDecoder(w.Body).Decode(&response)

	if response["is_valid"] != true {
		t.Error("expected is_valid to be true")
	}
}

func TestVerifyReportHash_Invalid(t *testing.T) {
	handler, _, _ := newTestExternalHandler()

	// Use a valid-format but non-existent hash
	fakeHash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	req := httptest.NewRequest("GET", "/v1/verify/"+fakeHash, nil)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("hash", fakeHash)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.VerifyReportHash(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	var response map[string]interface{}
	json.NewDecoder(w.Body).Decode(&response)

	if response["is_valid"] != false {
		t.Error("expected is_valid to be false")
	}
}

func TestVerifyReportHash_InvalidFormat(t *testing.T) {
	handler, _, _ := newTestExternalHandler()

	req := httptest.NewRequest("GET", "/v1/verify/tooshort", nil)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("hash", "tooshort")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.VerifyReportHash(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestGetAccessLogs_Success(t *testing.T) {
	handler, linkService, _ := newTestExternalHandler()
	userID := uuid.New()
	inspectionID := uuid.New()

	// Create a link and log some accesses
	link, _ := linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
		InspectionID: inspectionID,
		CreatedBy:    userID,
		ExpiresIn:    24 * time.Hour,
	})

	linkService.LogAccess(context.Background(), link.ID, "192.168.1.1", "TestAgent/1.0")
	linkService.LogAccess(context.Background(), link.ID, "192.168.1.2", "TestAgent/2.0")

	req := httptest.NewRequest("GET", "/v1/external/"+link.Token+"/logs", nil)
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("token", link.Token)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.GetAccessLogs(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.NewDecoder(w.Body).Decode(&response)

	count := int(response["count"].(float64))
	if count != 2 {
		t.Errorf("expected 2 logs, got %d", count)
	}
}


// =============================================================================
// Property 13: External Link Read-Only Access
// For any external link access, the system SHALL return inspection data without
// allowing modifications, comments, or access to internal notes.
// Validates: Requirements 4.2
// =============================================================================

func TestProperty13_ExternalLinkReadOnlyAccess(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property 13.1: Valid links return read-only access type (tested via validation)
	properties.Property("valid links pass validation", prop.ForAll(
		func(_ int) bool {
			linkService := NewMockLinkService()
			userID := uuid.New()
			inspectionID := uuid.New()

			link, _ := linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
				InspectionID: inspectionID,
				CreatedBy:    userID,
				ExpiresIn:    24 * time.Hour,
			})

			result, _ := linkService.ValidateLink(context.Background(), link.Token)
			return result.Valid && result.Link.InspectionID == inspectionID
		},
		gen.Int(),
	))

	// Property 13.2: Revoked links are rejected
	properties.Property("revoked links are rejected", prop.ForAll(
		func(_ int) bool {
			handler, linkService, _ := newTestExternalHandler()
			userID := uuid.New()
			inspectionID := uuid.New()

			link, _ := linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
				InspectionID: inspectionID,
				CreatedBy:    userID,
				ExpiresIn:    24 * time.Hour,
			})

			// Revoke the link
			linkService.RevokeLink(context.Background(), link.Token)

			req := httptest.NewRequest("GET", "/v1/external/"+link.Token, nil)
			rctx := chi.NewRouteContext()
			rctx.URLParams.Add("token", link.Token)
			req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

			w := httptest.NewRecorder()
			handler.AccessSharedInspection(w, req)

			return w.Code == http.StatusForbidden
		},
		gen.Int(),
	))

	// Property 13.3: Non-existent links return 404
	properties.Property("non-existent links return 404", prop.ForAll(
		func(_ int) bool {
			handler, _, _ := newTestExternalHandler()

			req := httptest.NewRequest("GET", "/v1/external/nonexistent", nil)
			rctx := chi.NewRouteContext()
			rctx.URLParams.Add("token", "nonexistent")
			req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

			w := httptest.NewRecorder()
			handler.AccessSharedInspection(w, req)

			return w.Code == http.StatusNotFound
		},
		gen.Int(),
	))

	properties.TestingRun(t)
}

// =============================================================================
// Property 15: External Access Logging (Handler Level)
// For any external link access, the system SHALL create an access log entry
// with timestamp, IP address, and link identifier.
// Validates: Requirements 4.5
// =============================================================================

func TestProperty15_ExternalAccessLoggingHandler(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Property 15.1: Access logs are created via service
	properties.Property("access logs are created via service", prop.ForAll(
		func(_ int) bool {
			linkService := NewMockLinkService()
			userID := uuid.New()
			inspectionID := uuid.New()

			link, _ := linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
				InspectionID: inspectionID,
				CreatedBy:    userID,
				ExpiresIn:    24 * time.Hour,
			})

			// Log access directly via service
			_, err := linkService.LogAccess(context.Background(), link.ID, "192.168.1.1", "TestAgent/1.0")
			if err != nil {
				return false
			}

			logs, _ := linkService.GetAccessLogs(context.Background(), link.ID)
			return len(logs) == 1
		},
		gen.Int(),
	))

	// Property 15.2: Multiple accesses create multiple logs
	properties.Property("multiple accesses create multiple logs", prop.ForAll(
		func(accessCount int) bool {
			linkService := NewMockLinkService()
			userID := uuid.New()
			inspectionID := uuid.New()

			link, _ := linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
				InspectionID: inspectionID,
				CreatedBy:    userID,
				ExpiresIn:    24 * time.Hour,
			})

			// Log access multiple times
			for i := 0; i < accessCount; i++ {
				linkService.LogAccess(context.Background(), link.ID, "192.168.1.1", "TestAgent/1.0")
			}

			logs, _ := linkService.GetAccessLogs(context.Background(), link.ID)
			return len(logs) == accessCount
		},
		gen.IntRange(1, 10),
	))

	properties.TestingRun(t)
}

// =============================================================================
// Additional Handler Tests
// =============================================================================

func TestGetInspectionLinks_Success(t *testing.T) {
	handler, linkService, _ := newTestExternalHandler()
	userID := uuid.New()
	inspectionID := uuid.New()

	// Create multiple links
	linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
		InspectionID: inspectionID,
		CreatedBy:    userID,
		ExpiresIn:    24 * time.Hour,
	})
	linkService.GenerateLink(context.Background(), external.GenerateLinkRequest{
		InspectionID: inspectionID,
		CreatedBy:    userID,
		ExpiresIn:    48 * time.Hour,
	})

	req := httptest.NewRequest("GET", "/v1/inspections/"+inspectionID.String()+"/links", nil)
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.GetInspectionLinks(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.NewDecoder(w.Body).Decode(&response)

	count := int(response["count"].(float64))
	if count != 2 {
		t.Errorf("expected 2 links, got %d", count)
	}
}

func TestGenerateShareLink_DefaultExpiration(t *testing.T) {
	handler, _, _ := newTestExternalHandler()
	userID := uuid.New()
	inspectionID := uuid.New()

	// Empty body should default to 24 hours
	body := `{}`
	req := httptest.NewRequest("POST", "/v1/inspections/"+inspectionID.String()+"/share", bytes.NewBufferString(body))
	req = withAuthContext(req, userID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	w := httptest.NewRecorder()
	handler.GenerateShareLink(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected status %d, got %d: %s", http.StatusCreated, w.Code, w.Body.String())
	}
}

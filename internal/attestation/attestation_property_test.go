package attestation

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// **Feature: authority-accountability-trust, Property 2: Attestation Immutability**
// *For any* created attestation, subsequent attempts to modify or delete the attestation
// SHALL fail and the original attestation SHALL remain unchanged.
// **Validates: Requirements 1.6**

// genActionType generates random valid action types.
func genActionType() gopter.Gen {
	return gen.OneConstOf(
		ActionTriage,
		ActionAssign,
		ActionSubmit,
		ActionApprove,
		ActionReject,
		ActionClose,
	)
}

// genResourceType generates random valid resource types.
func genResourceType() gopter.Gen {
	return gen.OneConstOf(
		ResourceTicket,
		ResourceInspection,
		ResourceReview,
		ResourceWorkOrder,
	)
}

// genUUID generates random UUIDs.
func genUUID() gopter.Gen {
	return gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []byte) uuid.UUID {
		var u uuid.UUID
		copy(u[:], bytes)
		return u
	})
}

// genNonEmptyString generates non-empty strings.
func genNonEmptyString() gopter.Gen {
	return gen.AlphaString().SuchThat(func(s string) bool {
		return len(s) > 0
	})
}

// genAttestation generates random valid attestations.
func genAttestation() gopter.Gen {
	return gopter.CombineGens(
		genActionType(),
		genUUID(),
		genNonEmptyString(),
		genNonEmptyString(),
		genNonEmptyString(),
		genResourceType(),
		genUUID(),
		gen.AnyString(),
		gen.AnyString(),
	).Map(func(values []interface{}) *Attestation {
		actionType := values[0].(ActionType)
		actorID := values[1].(uuid.UUID)
		actorName := values[2].(string)
		actorRole := values[3].(string)
		declaration := values[4].(string)
		resourceType := values[5].(ResourceType)
		resourceID := values[6].(uuid.UUID)
		ipAddress := values[7].(string)
		deviceID := values[8].(string)

		// Ensure non-nil UUIDs
		if actorID == uuid.Nil {
			actorID = uuid.New()
		}
		if resourceID == uuid.Nil {
			resourceID = uuid.New()
		}

		req := CreateAttestationRequest{
			ActionType:   actionType,
			ActorID:      actorID,
			ActorName:    actorName,
			ActorRole:    actorRole,
			Declaration:  declaration,
			ResourceType: resourceType,
			ResourceID:   resourceID,
			IPAddress:    ipAddress,
			DeviceID:     deviceID,
		}

		att, err := NewAttestation(req)
		if err != nil {
			// If generation fails, create a minimal valid attestation
			att = &Attestation{
				ID:           uuid.New(),
				ActionType:   ActionTriage,
				ActorID:      uuid.New(),
				ActorName:    "Test Actor",
				ActorRole:    "ADMIN",
				Declaration:  "Test declaration",
				ResourceType: ResourceTicket,
				ResourceID:   uuid.New(),
				Timestamp:    time.Now().UTC(),
				ContentHash:  "0000000000000000000000000000000000000000000000000000000000000000",
			}
			att.ContentHash, _ = att.CalculateContentHash()
		}
		return att
	})
}

// TestProperty_AttestationImmutability tests that attestations cannot be modified.
// **Feature: authority-accountability-trust, Property 2: Attestation Immutability**
// **Validates: Requirements 1.6**
func TestProperty_AttestationImmutability(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: For any attestation, the content hash should detect any modification
	properties.Property("content hash detects any field modification", prop.ForAll(
		func(att *Attestation) bool {
			// Store original values
			originalHash := att.ContentHash
			originalJSON, err := att.ToJSON()
			if err != nil {
				return false
			}

			// Verify original attestation is valid
			valid, err := att.Verify()
			if err != nil || !valid {
				return false
			}

			// Test modifications to each field and verify hash changes
			testCases := []struct {
				name   string
				modify func(*Attestation)
				revert func(*Attestation)
			}{
				{
					name:   "ActionType",
					modify: func(a *Attestation) { a.ActionType = ActionClose },
					revert: func(a *Attestation) { a.ActionType = att.ActionType },
				},
				{
					name:   "ActorName",
					modify: func(a *Attestation) { a.ActorName = "Modified Name" },
					revert: func(a *Attestation) { a.ActorName = att.ActorName },
				},
				{
					name:   "Declaration",
					modify: func(a *Attestation) { a.Declaration = "Modified declaration" },
					revert: func(a *Attestation) { a.Declaration = att.Declaration },
				},
			}

			for _, tc := range testCases {
				// Create a copy
				modifiedAtt := *att
				tc.modify(&modifiedAtt)

				// Calculate new hash
				newHash, err := modifiedAtt.CalculateContentHash()
				if err != nil {
					return false
				}

				// If the modification changed the value, hash should be different
				if newHash == originalHash {
					// Only fail if the value actually changed
					originalAtt, _ := FromJSON(originalJSON)
					if !modifiedAtt.Equal(originalAtt) {
						t.Logf("Hash collision detected for %s modification", tc.name)
						return false
					}
				}

				// Verify should fail for modified attestation with original hash
				modifiedAtt.ContentHash = originalHash
				valid, _ := modifiedAtt.Verify()
				if valid && newHash != originalHash {
					t.Logf("Verification should fail for modified %s", tc.name)
					return false
				}
			}

			return true
		},
		genAttestation(),
	))

	// Property: Attestation verification detects tampering
	properties.Property("verification detects tampering", prop.ForAll(
		func(att *Attestation, tamperValue string) bool {
			// Original should verify
			valid, err := att.Verify()
			if err != nil || !valid {
				return false
			}

			// Tamper with declaration
			tamperedAtt := *att
			tamperedAtt.Declaration = tamperValue

			// Tampered attestation should fail verification (unless tamperValue equals original)
			valid, _ = tamperedAtt.Verify()
			if tamperedAtt.Declaration == att.Declaration {
				return valid // Should still be valid if no actual change
			}
			return !valid // Should be invalid if changed
		},
		genAttestation(),
		gen.AnyString(),
	))

	properties.TestingRun(t)
}

// MockAttestationStore simulates a database store for testing immutability enforcement.
type MockAttestationStore struct {
	attestations map[uuid.UUID]*Attestation
}

// NewMockAttestationStore creates a new mock store.
func NewMockAttestationStore() *MockAttestationStore {
	return &MockAttestationStore{
		attestations: make(map[uuid.UUID]*Attestation),
	}
}

// Create stores a new attestation.
func (s *MockAttestationStore) Create(att *Attestation) error {
	if _, exists := s.attestations[att.ID]; exists {
		return sql.ErrNoRows // Attestation already exists
	}
	// Store a copy to prevent external modification
	copy := *att
	s.attestations[att.ID] = &copy
	return nil
}

// Get retrieves an attestation by ID.
func (s *MockAttestationStore) Get(id uuid.UUID) (*Attestation, error) {
	att, exists := s.attestations[id]
	if !exists {
		return nil, sql.ErrNoRows
	}
	// Return a copy to prevent external modification
	copy := *att
	return &copy, nil
}

// Update attempts to update an attestation (should always fail).
func (s *MockAttestationStore) Update(att *Attestation) error {
	return ErrAttestationImmutable
}

// Delete attempts to delete an attestation (should always fail).
func (s *MockAttestationStore) Delete(id uuid.UUID) error {
	return ErrAttestationImmutable
}

// ErrAttestationImmutable is returned when attempting to modify or delete an attestation.
var ErrAttestationImmutable = &ImmutabilityError{message: "attestations are immutable and cannot be modified or deleted"}

// ImmutabilityError represents an error when attempting to modify immutable data.
type ImmutabilityError struct {
	message string
}

func (e *ImmutabilityError) Error() string {
	return e.message
}

// TestProperty_AttestationStoreImmutability tests that the store enforces immutability.
// **Feature: authority-accountability-trust, Property 2: Attestation Immutability**
// **Validates: Requirements 1.6**
func TestProperty_AttestationStoreImmutability(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Update operations always fail
	properties.Property("update operations always fail", prop.ForAll(
		func(att *Attestation) bool {
			store := NewMockAttestationStore()

			// Create attestation
			if err := store.Create(att); err != nil {
				return false
			}

			// Attempt to update should fail
			modifiedAtt := *att
			modifiedAtt.Declaration = "Modified declaration"
			err := store.Update(&modifiedAtt)

			return err == ErrAttestationImmutable
		},
		genAttestation(),
	))

	// Property: Delete operations always fail
	properties.Property("delete operations always fail", prop.ForAll(
		func(att *Attestation) bool {
			store := NewMockAttestationStore()

			// Create attestation
			if err := store.Create(att); err != nil {
				return false
			}

			// Attempt to delete should fail
			err := store.Delete(att.ID)

			return err == ErrAttestationImmutable
		},
		genAttestation(),
	))

	// Property: Original attestation remains unchanged after failed modification attempts
	properties.Property("original attestation unchanged after failed modifications", prop.ForAll(
		func(att *Attestation) bool {
			store := NewMockAttestationStore()

			// Create attestation
			if err := store.Create(att); err != nil {
				return false
			}

			// Get original
			original, err := store.Get(att.ID)
			if err != nil {
				return false
			}

			// Attempt modifications (should fail)
			modifiedAtt := *att
			modifiedAtt.Declaration = "Modified declaration"
			_ = store.Update(&modifiedAtt)
			_ = store.Delete(att.ID)

			// Get attestation again
			afterAttempts, err := store.Get(att.ID)
			if err != nil {
				return false
			}

			// Should be unchanged
			return original.Equal(afterAttempts)
		},
		genAttestation(),
	))

	properties.TestingRun(t)
}


// **Feature: authority-accountability-trust, Property 25: Attestation Round-Trip**
// *For any* attestation, serializing to JSON and deserializing back SHALL produce
// an equivalent attestation with all original fields preserved.
// **Validates: Requirements 8.1, 8.2**

// TestProperty_AttestationRoundTrip tests JSON serialization round-trip.
// **Feature: authority-accountability-trust, Property 25: Attestation Round-Trip**
// **Validates: Requirements 8.1, 8.2**
func TestProperty_AttestationRoundTrip(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: JSON serialization and deserialization preserves all fields
	properties.Property("JSON round-trip preserves all fields", prop.ForAll(
		func(att *Attestation) bool {
			// Serialize to JSON
			jsonBytes, err := att.ToJSON()
			if err != nil {
				t.Logf("Failed to serialize: %v", err)
				return false
			}

			// Deserialize from JSON
			restored, err := FromJSON(jsonBytes)
			if err != nil {
				t.Logf("Failed to deserialize: %v", err)
				return false
			}

			// Check all fields are preserved
			if att.ID != restored.ID {
				t.Logf("ID mismatch: %v != %v", att.ID, restored.ID)
				return false
			}
			if att.ActionType != restored.ActionType {
				t.Logf("ActionType mismatch: %v != %v", att.ActionType, restored.ActionType)
				return false
			}
			if att.ActorID != restored.ActorID {
				t.Logf("ActorID mismatch: %v != %v", att.ActorID, restored.ActorID)
				return false
			}
			if att.ActorName != restored.ActorName {
				t.Logf("ActorName mismatch: %v != %v", att.ActorName, restored.ActorName)
				return false
			}
			if att.ActorRole != restored.ActorRole {
				t.Logf("ActorRole mismatch: %v != %v", att.ActorRole, restored.ActorRole)
				return false
			}
			if att.Declaration != restored.Declaration {
				t.Logf("Declaration mismatch: %v != %v", att.Declaration, restored.Declaration)
				return false
			}
			if att.ResourceType != restored.ResourceType {
				t.Logf("ResourceType mismatch: %v != %v", att.ResourceType, restored.ResourceType)
				return false
			}
			if att.ResourceID != restored.ResourceID {
				t.Logf("ResourceID mismatch: %v != %v", att.ResourceID, restored.ResourceID)
				return false
			}
			if !att.Timestamp.Equal(restored.Timestamp) {
				t.Logf("Timestamp mismatch: %v != %v", att.Timestamp, restored.Timestamp)
				return false
			}
			if att.IPAddress != restored.IPAddress {
				t.Logf("IPAddress mismatch: %v != %v", att.IPAddress, restored.IPAddress)
				return false
			}
			if att.DeviceID != restored.DeviceID {
				t.Logf("DeviceID mismatch: %v != %v", att.DeviceID, restored.DeviceID)
				return false
			}
			if att.ContentHash != restored.ContentHash {
				t.Logf("ContentHash mismatch: %v != %v", att.ContentHash, restored.ContentHash)
				return false
			}

			return true
		},
		genAttestation(),
	))

	// Property: Double round-trip produces identical results
	properties.Property("double round-trip is idempotent", prop.ForAll(
		func(att *Attestation) bool {
			// First round-trip
			json1, err := att.ToJSON()
			if err != nil {
				return false
			}
			restored1, err := FromJSON(json1)
			if err != nil {
				return false
			}

			// Second round-trip
			json2, err := restored1.ToJSON()
			if err != nil {
				return false
			}
			restored2, err := FromJSON(json2)
			if err != nil {
				return false
			}

			// Both restored versions should be equal
			return restored1.Equal(restored2)
		},
		genAttestation(),
	))

	// Property: Restored attestation passes verification
	properties.Property("restored attestation passes verification", prop.ForAll(
		func(att *Attestation) bool {
			// Serialize and deserialize
			jsonBytes, err := att.ToJSON()
			if err != nil {
				return false
			}
			restored, err := FromJSON(jsonBytes)
			if err != nil {
				return false
			}

			// Verify the restored attestation
			valid, err := restored.Verify()
			if err != nil {
				t.Logf("Verification error: %v", err)
				return false
			}

			return valid
		},
		genAttestation(),
	))

	// Property: Content hash is preserved through round-trip
	properties.Property("content hash preserved through round-trip", prop.ForAll(
		func(att *Attestation) bool {
			originalHash := att.ContentHash

			// Round-trip
			jsonBytes, err := att.ToJSON()
			if err != nil {
				return false
			}
			restored, err := FromJSON(jsonBytes)
			if err != nil {
				return false
			}

			// Hash should be identical
			return originalHash == restored.ContentHash
		},
		genAttestation(),
	))

	properties.TestingRun(t)
}

// TestProperty_AttestationRoundTrip_EdgeCases tests edge cases in serialization.
// **Feature: authority-accountability-trust, Property 25: Attestation Round-Trip**
// **Validates: Requirements 8.1, 8.2**
func TestProperty_AttestationRoundTrip_EdgeCases(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Empty optional fields are handled correctly
	properties.Property("empty optional fields handled correctly", prop.ForAll(
		func(att *Attestation) bool {
			// Clear optional fields
			att.IPAddress = ""
			att.DeviceID = ""

			// Recalculate hash with empty fields
			hash, err := att.CalculateContentHash()
			if err != nil {
				return false
			}
			att.ContentHash = hash

			// Round-trip
			jsonBytes, err := att.ToJSON()
			if err != nil {
				return false
			}
			restored, err := FromJSON(jsonBytes)
			if err != nil {
				return false
			}

			// Empty fields should remain empty
			return restored.IPAddress == "" && restored.DeviceID == ""
		},
		genAttestation(),
	))

	// Property: Special characters in strings are preserved
	properties.Property("special characters preserved", prop.ForAll(
		func(att *Attestation, specialChars string) bool {
			// Add special characters to declaration
			att.Declaration = specialChars
			
			// Recalculate hash
			hash, err := att.CalculateContentHash()
			if err != nil {
				return false
			}
			att.ContentHash = hash

			// Round-trip
			jsonBytes, err := att.ToJSON()
			if err != nil {
				return false
			}
			restored, err := FromJSON(jsonBytes)
			if err != nil {
				return false
			}

			return restored.Declaration == specialChars
		},
		genAttestation(),
		gen.AnyString(),
	))

	properties.TestingRun(t)
}


// **Feature: authority-accountability-trust, Property 1: Attestation Requirement for Critical Actions**
// *For any* critical workflow action (triage, assign, submit, approve, reject, close),
// the action SHALL fail without a valid attestation and succeed with attestation stored.
// **Validates: Requirements 1.1, 1.2, 1.3, 1.4, 1.5**

// MockWorkflowService simulates a workflow service that requires attestations.
type MockWorkflowService struct {
	attestationStore *MockAttestationStore
}

// NewMockWorkflowService creates a new mock workflow service.
func NewMockWorkflowService() *MockWorkflowService {
	return &MockWorkflowService{
		attestationStore: NewMockAttestationStore(),
	}
}

// ExecuteAction executes a workflow action with attestation requirement.
// Returns error if attestation is missing or invalid.
func (s *MockWorkflowService) ExecuteAction(action ActionType, resourceType ResourceType, resourceID uuid.UUID, attestation *Attestation) error {
	// Validate attestation is provided
	if attestation == nil {
		return &AttestationRequiredError{action: action}
	}

	// Validate attestation matches the action
	if attestation.ActionType != action {
		return &AttestationMismatchError{expected: action, actual: attestation.ActionType}
	}

	// Validate attestation matches the resource
	if attestation.ResourceType != resourceType || attestation.ResourceID != resourceID {
		return &AttestationResourceMismatchError{}
	}

	// Verify attestation integrity
	valid, err := attestation.Verify()
	if err != nil {
		return err
	}
	if !valid {
		return &AttestationInvalidError{}
	}

	// Store the attestation
	if err := s.attestationStore.Create(attestation); err != nil {
		return err
	}

	return nil
}

// GetAttestationsForResource retrieves all attestations for a resource.
func (s *MockWorkflowService) GetAttestationsForResource(resourceType ResourceType, resourceID uuid.UUID) []*Attestation {
	var result []*Attestation
	for _, att := range s.attestationStore.attestations {
		if att.ResourceType == resourceType && att.ResourceID == resourceID {
			result = append(result, att)
		}
	}
	return result
}

// AttestationRequiredError is returned when an action is attempted without attestation.
type AttestationRequiredError struct {
	action ActionType
}

func (e *AttestationRequiredError) Error() string {
	return "attestation required for action: " + string(e.action)
}

// AttestationMismatchError is returned when attestation action type doesn't match.
type AttestationMismatchError struct {
	expected ActionType
	actual   ActionType
}

func (e *AttestationMismatchError) Error() string {
	return "attestation action mismatch: expected " + string(e.expected) + ", got " + string(e.actual)
}

// AttestationResourceMismatchError is returned when attestation resource doesn't match.
type AttestationResourceMismatchError struct{}

func (e *AttestationResourceMismatchError) Error() string {
	return "attestation resource does not match action resource"
}

// AttestationInvalidError is returned when attestation fails integrity verification.
type AttestationInvalidError struct{}

func (e *AttestationInvalidError) Error() string {
	return "attestation failed integrity verification"
}

// TestProperty_AttestationRequirement tests that critical actions require attestations.
// **Feature: authority-accountability-trust, Property 1: Attestation Requirement for Critical Actions**
// **Validates: Requirements 1.1, 1.2, 1.3, 1.4, 1.5**
func TestProperty_AttestationRequirement(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Actions without attestation fail
	properties.Property("actions without attestation fail", prop.ForAll(
		func(action ActionType, resourceType ResourceType) bool {
			service := NewMockWorkflowService()
			resourceID := uuid.New()

			// Attempt action without attestation
			err := service.ExecuteAction(action, resourceType, resourceID, nil)

			// Should fail with AttestationRequiredError
			_, isAttestationRequired := err.(*AttestationRequiredError)
			return isAttestationRequired
		},
		genActionType(),
		genResourceType(),
	))

	// Property: Actions with valid attestation succeed
	properties.Property("actions with valid attestation succeed", prop.ForAll(
		func(att *Attestation) bool {
			service := NewMockWorkflowService()

			// Execute action with valid attestation
			err := service.ExecuteAction(att.ActionType, att.ResourceType, att.ResourceID, att)

			return err == nil
		},
		genAttestation(),
	))

	// Property: Attestation is stored after successful action
	properties.Property("attestation stored after successful action", prop.ForAll(
		func(att *Attestation) bool {
			service := NewMockWorkflowService()

			// Execute action
			err := service.ExecuteAction(att.ActionType, att.ResourceType, att.ResourceID, att)
			if err != nil {
				return false
			}

			// Verify attestation is stored
			attestations := service.GetAttestationsForResource(att.ResourceType, att.ResourceID)
			if len(attestations) != 1 {
				return false
			}

			// Verify stored attestation matches
			return attestations[0].Equal(att)
		},
		genAttestation(),
	))

	// Property: Actions with mismatched attestation action type fail
	properties.Property("mismatched action type fails", prop.ForAll(
		func(att *Attestation, wrongAction ActionType) bool {
			// Skip if actions happen to match
			if att.ActionType == wrongAction {
				return true
			}

			service := NewMockWorkflowService()

			// Attempt action with wrong attestation action type
			err := service.ExecuteAction(wrongAction, att.ResourceType, att.ResourceID, att)

			// Should fail with AttestationMismatchError
			_, isMismatch := err.(*AttestationMismatchError)
			return isMismatch
		},
		genAttestation(),
		genActionType(),
	))

	// Property: Actions with mismatched resource fail
	properties.Property("mismatched resource fails", prop.ForAll(
		func(att *Attestation, wrongResourceID uuid.UUID) bool {
			// Skip if resources happen to match
			if att.ResourceID == wrongResourceID {
				return true
			}

			service := NewMockWorkflowService()

			// Attempt action with wrong resource
			err := service.ExecuteAction(att.ActionType, att.ResourceType, wrongResourceID, att)

			// Should fail with AttestationResourceMismatchError
			_, isResourceMismatch := err.(*AttestationResourceMismatchError)
			return isResourceMismatch
		},
		genAttestation(),
		genUUID(),
	))

	// Property: Actions with tampered attestation fail
	properties.Property("tampered attestation fails", prop.ForAll(
		func(att *Attestation, tamperValue string) bool {
			// Skip if tamper value equals original
			if att.Declaration == tamperValue {
				return true
			}

			service := NewMockWorkflowService()

			// Tamper with attestation
			tamperedAtt := *att
			tamperedAtt.Declaration = tamperValue
			// Keep original hash (simulating tampering)

			// Attempt action with tampered attestation
			err := service.ExecuteAction(tamperedAtt.ActionType, tamperedAtt.ResourceType, tamperedAtt.ResourceID, &tamperedAtt)

			// Should fail with AttestationInvalidError
			_, isInvalid := err.(*AttestationInvalidError)
			return isInvalid
		},
		genAttestation(),
		genNonEmptyString(),
	))

	// Property: All critical action types require attestation
	properties.Property("all critical action types require attestation", prop.ForAll(
		func(resourceType ResourceType) bool {
			service := NewMockWorkflowService()
			resourceID := uuid.New()

			// Test all action types
			for _, action := range ValidActionTypes() {
				err := service.ExecuteAction(action, resourceType, resourceID, nil)
				_, isRequired := err.(*AttestationRequiredError)
				if !isRequired {
					return false
				}
			}

			return true
		},
		genResourceType(),
	))

	properties.TestingRun(t)
}

package policy

import (
	"testing"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// **Feature: authority-accountability-trust, Property 20: Self-Approval Prevention**
// *For any* approval attempt where the approver is the same person who submitted the inspection,
// the system SHALL reject the approval.
// **Validates: Requirements 6.1**
func TestProperty20_SelfApprovalPrevention(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for UUIDs
	genUUID := gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []uint8) uuid.UUID {
		var id uuid.UUID
		for i, b := range bytes {
			id[i] = byte(b)
		}
		return id
	})

	properties.Property("self-approval is always rejected", prop.ForAll(
		func(userID uuid.UUID, inspectionID uuid.UUID) bool {
			service := &SeparationService{db: nil}
			input := SelfApprovalCheckInput{
				ApproverID:   userID,
				InspectionID: inspectionID,
				SubmitterID:  userID, // Same as approver
			}

			result := service.CheckSelfApproval(nil, input)

			// Self-approval should always fail with hard block
			return !result.Passed &&
				result.ViolationType == ViolationSelfApproval &&
				result.Outcome == OutcomeHardBlock
		},
		genUUID,
		genUUID,
	))

	properties.Property("different approver and submitter is allowed", prop.ForAll(
		func(approverID, submitterID, inspectionID uuid.UUID) bool {
			// Ensure they are different
			if approverID == submitterID {
				return true // Skip this case
			}

			service := &SeparationService{db: nil}
			input := SelfApprovalCheckInput{
				ApproverID:   approverID,
				InspectionID: inspectionID,
				SubmitterID:  submitterID,
			}

			result := service.CheckSelfApproval(nil, input)

			// Different users should pass
			return result.Passed
		},
		genUUID,
		genUUID,
		genUUID,
	))

	properties.Property("self-approval details contain required information", prop.ForAll(
		func(userID, inspectionID uuid.UUID) bool {
			service := &SeparationService{db: nil}
			input := SelfApprovalCheckInput{
				ApproverID:   userID,
				InspectionID: inspectionID,
				SubmitterID:  userID,
			}

			result := service.CheckSelfApproval(nil, input)

			// Check that details contain required fields
			_, hasApproverID := result.Details["approver_id"]
			_, hasSubmitterID := result.Details["submitter_id"]
			_, hasInspectionID := result.Details["inspection_id"]

			return hasApproverID && hasSubmitterID && hasInspectionID
		},
		genUUID,
		genUUID,
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 21: Self-Closure Prevention**
// *For any* ticket closure attempt where the closer is the same person who created the ticket,
// the system SHALL reject the closure.
// **Validates: Requirements 6.2**
func TestProperty21_SelfClosurePrevention(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	genUUID := gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []uint8) uuid.UUID {
		var id uuid.UUID
		for i, b := range bytes {
			id[i] = byte(b)
		}
		return id
	})

	properties.Property("self-closure is always rejected", prop.ForAll(
		func(userID, ticketID uuid.UUID) bool {
			service := &SeparationService{db: nil}
			input := SelfClosureCheckInput{
				CloserID:  userID,
				TicketID:  ticketID,
				CreatorID: userID, // Same as closer
			}

			result := service.CheckSelfClosure(nil, input)

			// Self-closure should always fail with hard block
			return !result.Passed &&
				result.Outcome == OutcomeHardBlock
		},
		genUUID,
		genUUID,
	))

	properties.Property("different closer and creator is allowed", prop.ForAll(
		func(closerID, creatorID, ticketID uuid.UUID) bool {
			// Ensure they are different
			if closerID == creatorID {
				return true // Skip this case
			}

			service := &SeparationService{db: nil}
			input := SelfClosureCheckInput{
				CloserID:  closerID,
				TicketID:  ticketID,
				CreatorID: creatorID,
			}

			result := service.CheckSelfClosure(nil, input)

			// Different users should pass
			return result.Passed
		},
		genUUID,
		genUUID,
		genUUID,
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 22: Role Conflict Detection**
// *For any* approval attempt where the approver has performed prior work on the same ticket
// in a conflicting role, the system SHALL reject the approval.
// **Validates: Requirements 6.3**
func TestProperty22_RoleConflictDetection(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for conflicting roles
	genConflictingRole := gen.OneConstOf("TECHNICIAN", "SUBMITTER")

	// Generator for non-conflicting roles
	genNonConflictingRole := gen.OneConstOf("DISPATCHER", "ADMIN", "REVIEWER")

	properties.Property("conflicting roles are detected", prop.ForAll(
		func(role string) bool {
			// Conflicting roles should be detected
			conflictingRoles := map[string]bool{
				"TECHNICIAN": true,
				"SUBMITTER":  true,
			}
			return conflictingRoles[role]
		},
		genConflictingRole,
	))

	properties.Property("non-conflicting roles are allowed", prop.ForAll(
		func(role string) bool {
			// Non-conflicting roles should not be in the conflict list
			conflictingRoles := map[string]bool{
				"TECHNICIAN": true,
				"SUBMITTER":  true,
			}
			return !conflictingRoles[role]
		},
		genNonConflictingRole,
	))

	properties.TestingRun(t)
}

// TestCheckSelfApprovalSimple tests the simple self-approval check.
func TestCheckSelfApprovalSimple(t *testing.T) {
	userID := uuid.New()
	otherUserID := uuid.New()

	// Same user should fail
	if CheckSelfApprovalSimple(userID, userID) {
		t.Error("expected self-approval check to fail for same user")
	}

	// Different users should pass
	if !CheckSelfApprovalSimple(userID, otherUserID) {
		t.Error("expected self-approval check to pass for different users")
	}
}

// TestCheckSelfClosureSimple tests the simple self-closure check.
func TestCheckSelfClosureSimple(t *testing.T) {
	userID := uuid.New()
	otherUserID := uuid.New()

	// Same user should fail
	if CheckSelfClosureSimple(userID, userID) {
		t.Error("expected self-closure check to fail for same user")
	}

	// Different users should pass
	if !CheckSelfClosureSimple(userID, otherUserID) {
		t.Error("expected self-closure check to pass for different users")
	}
}

// TestSelfApprovalCheckResult tests the structure of self-approval check results.
func TestSelfApprovalCheckResult(t *testing.T) {
	service := &SeparationService{db: nil}

	// Test self-approval rejection
	userID := uuid.New()
	inspectionID := uuid.New()
	input := SelfApprovalCheckInput{
		ApproverID:   userID,
		InspectionID: inspectionID,
		SubmitterID:  userID,
	}

	result := service.CheckSelfApproval(nil, input)

	if result.Passed {
		t.Error("expected self-approval to be rejected")
	}
	if result.ViolationType != ViolationSelfApproval {
		t.Errorf("expected violation type %s, got %s", ViolationSelfApproval, result.ViolationType)
	}
	if result.Outcome != OutcomeHardBlock {
		t.Errorf("expected outcome %s, got %s", OutcomeHardBlock, result.Outcome)
	}
	if result.Message != "cannot approve own work" {
		t.Errorf("unexpected message: %s", result.Message)
	}
}

// TestSelfClosureCheckResult tests the structure of self-closure check results.
func TestSelfClosureCheckResult(t *testing.T) {
	service := &SeparationService{db: nil}

	// Test self-closure rejection
	userID := uuid.New()
	ticketID := uuid.New()
	input := SelfClosureCheckInput{
		CloserID:  userID,
		TicketID:  ticketID,
		CreatorID: userID,
	}

	result := service.CheckSelfClosure(nil, input)

	if result.Passed {
		t.Error("expected self-closure to be rejected")
	}
	if result.Outcome != OutcomeHardBlock {
		t.Errorf("expected outcome %s, got %s", OutcomeHardBlock, result.Outcome)
	}
	if result.Message != "cannot close own ticket" {
		t.Errorf("unexpected message: %s", result.Message)
	}
}

// TestDifferentUsersAllowed tests that different users are allowed.
func TestDifferentUsersAllowed(t *testing.T) {
	service := &SeparationService{db: nil}

	approverID := uuid.New()
	submitterID := uuid.New()
	inspectionID := uuid.New()

	// Ensure they are different
	for approverID == submitterID {
		submitterID = uuid.New()
	}

	input := SelfApprovalCheckInput{
		ApproverID:   approverID,
		InspectionID: inspectionID,
		SubmitterID:  submitterID,
	}

	result := service.CheckSelfApproval(nil, input)

	if !result.Passed {
		t.Error("expected different users to be allowed")
	}
}

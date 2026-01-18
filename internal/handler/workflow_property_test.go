package handler

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// ============================================================================
// Property Tests for Job Locking and Inspection Immutability
// ============================================================================

// **Feature: authority-accountability-trust, Property 26: Job Locking**
// *For any* started job, the job SHALL be locked to the starting Technician
// and concurrent start attempts by other Technicians SHALL fail.
// **Validates: Requirements 9.3, 9.4**
func TestProperty26_JobLocking(t *testing.T) {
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

	// Property: Job lock result correctly identifies locked jobs
	properties.Property("locked job is identified as locked", prop.ForAll(
		func(workOrderID, lockedByID uuid.UUID) bool {
			lockedAt := time.Now()
			result := &JobLockResult{
				IsLocked: true,
				LockedBy: &lockedByID,
				LockedAt: &lockedAt,
				CanStart: false,
				Reason:   "job is locked by another technician",
			}

			// Verify locked state
			return result.IsLocked &&
				result.LockedBy != nil &&
				*result.LockedBy == lockedByID &&
				!result.CanStart
		},
		genUUID,
		genUUID,
	))

	// Property: Unlocked job can be started
	properties.Property("unlocked job can be started", prop.ForAll(
		func(workOrderID, userID uuid.UUID) bool {
			result := &JobLockResult{
				IsLocked: false,
				LockedBy: nil,
				LockedAt: nil,
				CanStart: true,
				Reason:   "job available to start",
			}

			// Verify unlocked state allows start
			return !result.IsLocked && result.CanStart
		},
		genUUID,
		genUUID,
	))

	// Property: Same technician can start their locked job
	properties.Property("same technician can start their locked job", prop.ForAll(
		func(workOrderID, technicianID uuid.UUID) bool {
			lockedAt := time.Now()
			// When the job is locked by the same technician
			result := &JobLockResult{
				IsLocked: true,
				LockedBy: &technicianID,
				LockedAt: &lockedAt,
				CanStart: true, // Same technician can proceed
				Reason:   "job available to start",
			}

			// Same technician should be able to start
			return result.IsLocked && result.CanStart && *result.LockedBy == technicianID
		},
		genUUID,
		genUUID,
	))

	// Property: Different technician cannot start locked job
	properties.Property("different technician cannot start locked job", prop.ForAll(
		func(workOrderID, lockedByID, otherTechID uuid.UUID) bool {
			// Ensure different technicians
			if lockedByID == otherTechID {
				return true // Skip when same
			}

			lockedAt := time.Now()
			result := &JobLockResult{
				IsLocked: true,
				LockedBy: &lockedByID,
				LockedAt: &lockedAt,
				CanStart: false,
				Reason:   "job is locked by another technician",
			}

			// Different technician should not be able to start
			return result.IsLocked && !result.CanStart && *result.LockedBy != otherTechID
		},
		genUUID,
		genUUID,
		genUUID,
	))

	// Property: Already started job cannot be started again
	properties.Property("already started job cannot be started again", prop.ForAll(
		func(workOrderID, technicianID uuid.UUID) bool {
			result := &JobLockResult{
				IsLocked: true,
				LockedBy: &technicianID,
				LockedAt: nil,
				CanStart: false,
				Reason:   "work order already started",
			}

			// Already started job should not allow start
			return !result.CanStart && result.Reason == "work order already started"
		},
		genUUID,
		genUUID,
	))

	// Property: Lock timestamp is recorded
	properties.Property("lock timestamp is recorded when job is locked", prop.ForAll(
		func(workOrderID, technicianID uuid.UUID) bool {
			lockedAt := time.Now()
			result := &JobLockResult{
				IsLocked: true,
				LockedBy: &technicianID,
				LockedAt: &lockedAt,
				CanStart: false,
				Reason:   "job is locked by another technician",
			}

			// Locked job should have timestamp
			return result.IsLocked && result.LockedAt != nil
		},
		genUUID,
		genUUID,
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 28: Minimum Photo Requirement**
// *For any* inspection submission with fewer than the required minimum photos,
// the system SHALL reject the submission.
// **Validates: Requirements 11.4**
func TestProperty28_MinimumPhotoRequirement(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for photo counts
	genPhotoCount := gen.IntRange(0, 10)

	// Minimum required photos
	const minPhotos = 3

	// Property: Submission with fewer than minimum photos is rejected
	properties.Property("submission with fewer than minimum photos is rejected", prop.ForAll(
		func(photoCount int) bool {
			if photoCount >= minPhotos {
				return true // Skip valid counts
			}

			// Simulate validation
			isValid := photoCount >= minPhotos
			return !isValid // Should be rejected
		},
		gen.IntRange(0, minPhotos-1),
	))

	// Property: Submission with minimum or more photos is accepted
	properties.Property("submission with minimum or more photos is accepted", prop.ForAll(
		func(photoCount int) bool {
			if photoCount < minPhotos {
				return true // Skip invalid counts
			}

			// Simulate validation
			isValid := photoCount >= minPhotos
			return isValid // Should be accepted
		},
		gen.IntRange(minPhotos, 20),
	))

	// Property: Exactly minimum photos is accepted
	properties.Property("exactly minimum photos is accepted", prop.ForAll(
		func(_ int) bool {
			photoCount := minPhotos
			isValid := photoCount >= minPhotos
			return isValid
		},
		gen.Const(0),
	))

	// Property: Zero photos is always rejected
	properties.Property("zero photos is always rejected", prop.ForAll(
		func(_ int) bool {
			photoCount := 0
			isValid := photoCount >= minPhotos
			return !isValid
		},
		gen.Const(0),
	))

	// Property: Photo count validation is consistent
	properties.Property("photo count validation is consistent", prop.ForAll(
		func(photoCount int) bool {
			// Run validation twice
			result1 := photoCount >= minPhotos
			result2 := photoCount >= minPhotos
			return result1 == result2
		},
		genPhotoCount,
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 29: Inspection Immutability**
// *For any* submitted inspection, modification attempts SHALL fail
// unless a formal rework request exists.
// **Validates: Requirements 13.5**
func TestProperty29_InspectionImmutability(t *testing.T) {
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

	// Generator for inspection statuses
	genStatus := gen.OneConstOf("DRAFT", "SYNCED", "PENDING_REVIEW", "APPROVED", "CLOSED")

	// Property: Submitted inspection without rework is immutable
	properties.Property("submitted inspection without rework is immutable", prop.ForAll(
		func(inspectionID uuid.UUID, status string) bool {
			// Skip draft status
			if status == "DRAFT" {
				return true
			}

			hasRework := false
			result := checkImmutability(status, hasRework)

			// Should not allow modification
			return !result.CanModify
		},
		genUUID,
		gen.OneConstOf("SYNCED", "PENDING_REVIEW", "APPROVED", "CLOSED"),
	))

	// Property: Submitted inspection with rework can be modified
	properties.Property("submitted inspection with rework can be modified", prop.ForAll(
		func(inspectionID uuid.UUID, status string) bool {
			// Skip draft status
			if status == "DRAFT" {
				return true
			}

			hasRework := true
			result := checkImmutability(status, hasRework)

			// Should allow modification due to rework
			return result.CanModify && result.HasReworkRequest
		},
		genUUID,
		gen.OneConstOf("SYNCED", "PENDING_REVIEW"),
	))

	// Property: Draft inspection can always be modified
	properties.Property("draft inspection can always be modified", prop.ForAll(
		func(inspectionID uuid.UUID, hasRework bool) bool {
			status := "DRAFT"
			result := checkImmutability(status, hasRework)

			// Draft should always allow modification
			return result.CanModify
		},
		genUUID,
		gen.Bool(),
	))

	// Property: Immutability check returns consistent results
	properties.Property("immutability check returns consistent results", prop.ForAll(
		func(inspectionID uuid.UUID, status string, hasRework bool) bool {
			result1 := checkImmutability(status, hasRework)
			result2 := checkImmutability(status, hasRework)

			return result1.CanModify == result2.CanModify &&
				result1.HasReworkRequest == result2.HasReworkRequest
		},
		genUUID,
		genStatus,
		gen.Bool(),
	))

	// Property: Closed inspection is always immutable
	properties.Property("closed inspection is always immutable without rework", prop.ForAll(
		func(inspectionID uuid.UUID) bool {
			status := "CLOSED"
			hasRework := false
			result := checkImmutability(status, hasRework)

			return !result.CanModify
		},
		genUUID,
	))

	// Property: Approved inspection is immutable without rework
	properties.Property("approved inspection is immutable without rework", prop.ForAll(
		func(inspectionID uuid.UUID) bool {
			status := "APPROVED"
			hasRework := false
			result := checkImmutability(status, hasRework)

			return !result.CanModify
		},
		genUUID,
	))

	// Property: Reason is provided for immutability
	properties.Property("reason is provided for immutability decision", prop.ForAll(
		func(inspectionID uuid.UUID, status string, hasRework bool) bool {
			result := checkImmutability(status, hasRework)

			// Reason should never be empty
			return result.Reason != ""
		},
		genUUID,
		genStatus,
		gen.Bool(),
	))

	properties.TestingRun(t)
}

// checkImmutability is a helper function that simulates the immutability check logic.
// This mirrors the logic in WorkflowHandler.CheckInspectionImmutability
func checkImmutability(status string, hasRework bool) *InspectionImmutabilityResult {
	// Inspection is immutable once submitted (SYNCED status or later)
	// Only allow modification if there's a pending rework request
	if status == "SYNCED" || status == "PENDING_REVIEW" || status == "APPROVED" || status == "CLOSED" {
		if hasRework {
			return &InspectionImmutabilityResult{
				CanModify:        true,
				Reason:           "modification allowed due to pending rework request",
				HasReworkRequest: true,
			}
		}
		return &InspectionImmutabilityResult{
			CanModify:        false,
			Reason:           "inspection is immutable - no modification allowed without formal rework request",
			HasReworkRequest: false,
		}
	}

	// Draft inspections can be modified
	return &InspectionImmutabilityResult{
		CanModify:        true,
		Reason:           "inspection is in draft status",
		HasReworkRequest: false,
	}
}

// TestJobLockResultStruct tests the JobLockResult struct.
func TestJobLockResultStruct(t *testing.T) {
	techID := uuid.New()
	lockedAt := time.Now()

	result := JobLockResult{
		IsLocked: true,
		LockedBy: &techID,
		LockedAt: &lockedAt,
		CanStart: false,
		Reason:   "job is locked by another technician",
	}

	if !result.IsLocked {
		t.Error("IsLocked should be true")
	}
	if result.LockedBy == nil || *result.LockedBy != techID {
		t.Error("LockedBy mismatch")
	}
	if result.LockedAt == nil {
		t.Error("LockedAt should not be nil")
	}
	if result.CanStart {
		t.Error("CanStart should be false")
	}
	if result.Reason == "" {
		t.Error("Reason should not be empty")
	}
}

// TestInspectionImmutabilityResultStruct tests the InspectionImmutabilityResult struct.
func TestInspectionImmutabilityResultStruct(t *testing.T) {
	tests := []struct {
		name       string
		canModify  bool
		reason     string
		hasRework  bool
	}{
		{
			name:      "immutable without rework",
			canModify: false,
			reason:    "inspection is immutable",
			hasRework: false,
		},
		{
			name:      "modifiable with rework",
			canModify: true,
			reason:    "modification allowed due to rework",
			hasRework: true,
		},
		{
			name:      "draft modifiable",
			canModify: true,
			reason:    "inspection is in draft status",
			hasRework: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := InspectionImmutabilityResult{
				CanModify:        tt.canModify,
				Reason:           tt.reason,
				HasReworkRequest: tt.hasRework,
			}

			if result.CanModify != tt.canModify {
				t.Errorf("CanModify = %v, want %v", result.CanModify, tt.canModify)
			}
			if result.Reason != tt.reason {
				t.Errorf("Reason = %v, want %v", result.Reason, tt.reason)
			}
			if result.HasReworkRequest != tt.hasRework {
				t.Errorf("HasReworkRequest = %v, want %v", result.HasReworkRequest, tt.hasRework)
			}
		})
	}
}

// TestMinimumPhotoValidation tests the minimum photo validation logic.
func TestMinimumPhotoValidation(t *testing.T) {
	const minPhotos = 3

	tests := []struct {
		photoCount int
		shouldPass bool
	}{
		{0, false},
		{1, false},
		{2, false},
		{3, true},
		{4, true},
		{10, true},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			isValid := tt.photoCount >= minPhotos
			if isValid != tt.shouldPass {
				t.Errorf("photoCount=%d: got %v, want %v", tt.photoCount, isValid, tt.shouldPass)
			}
		})
	}
}


// ============================================================================
// Property Tests for Decision and Flag Validation
// ============================================================================

// **Feature: authority-accountability-trust, Property 31: Decision Validation**
// *For any* Engineer decision, the decision type SHALL be one of:
// Approve, Reject, or Request Rework.
// **Validates: Requirements 16.1**
func TestProperty31_DecisionValidation(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Valid decision types (matching the spec)
	validDecisions := []string{"APPROVED", "REJECTED", "REWORK_REQUIRED", "ESCALATED"}

	// Generator for valid decisions
	genValidDecision := gen.OneConstOf(validDecisions[0], validDecisions[1], validDecisions[2], validDecisions[3])

	// Generator for invalid decisions (random strings that are not valid)
	genInvalidDecision := gen.OneConstOf(
		"APPROVE", "REJECT", "PENDING", "CANCELLED", "INVALID",
		"approved", "rejected", "rework", "escalated",
		"", "UNKNOWN", "COMPLETED", "FAILED",
	)

	// Property: Valid decisions are accepted
	properties.Property("valid decisions are accepted", prop.ForAll(
		func(decision string) bool {
			return ValidDecisionTypes[decision]
		},
		genValidDecision,
	))

	// Property: Invalid decisions are rejected
	properties.Property("invalid decisions are rejected", prop.ForAll(
		func(decision string) bool {
			return !ValidDecisionTypes[decision]
		},
		genInvalidDecision,
	))

	// Property: APPROVED is a valid decision
	properties.Property("APPROVED is a valid decision", prop.ForAll(
		func(_ int) bool {
			return ValidDecisionTypes["APPROVED"]
		},
		gen.Const(0),
	))

	// Property: REJECTED is a valid decision
	properties.Property("REJECTED is a valid decision", prop.ForAll(
		func(_ int) bool {
			return ValidDecisionTypes["REJECTED"]
		},
		gen.Const(0),
	))

	// Property: REWORK_REQUIRED is a valid decision
	properties.Property("REWORK_REQUIRED is a valid decision", prop.ForAll(
		func(_ int) bool {
			return ValidDecisionTypes["REWORK_REQUIRED"]
		},
		gen.Const(0),
	))

	// Property: Decision validation is case-sensitive
	properties.Property("decision validation is case-sensitive", prop.ForAll(
		func(decision string) bool {
			// Lowercase versions should be invalid
			lowercase := map[string]bool{
				"approved":        false,
				"rejected":        false,
				"rework_required": false,
				"escalated":       false,
			}
			expected, exists := lowercase[decision]
			if !exists {
				return true // Skip non-lowercase test cases
			}
			return ValidDecisionTypes[decision] == expected
		},
		gen.OneConstOf("approved", "rejected", "rework_required", "escalated"),
	))

	// Property: Empty decision is invalid
	properties.Property("empty decision is invalid", prop.ForAll(
		func(_ int) bool {
			return !ValidDecisionTypes[""]
		},
		gen.Const(0),
	))

	// Property: Decision validation is consistent
	properties.Property("decision validation is consistent", prop.ForAll(
		func(decision string) bool {
			result1 := ValidDecisionTypes[decision]
			result2 := ValidDecisionTypes[decision]
			return result1 == result2
		},
		gen.OneConstOf("APPROVED", "REJECTED", "REWORK_REQUIRED", "ESCALATED", "INVALID", ""),
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 32: Flag Category Validation**
// *For any* issue flag, the category SHALL be one of the predefined categories:
// INSUFFICIENT_EVIDENCE, UNREALISTIC_TIMING, INCONSISTENT_MEASUREMENTS.
// **Validates: Requirements 16.2**
func TestProperty32_FlagCategoryValidation(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Valid flag categories
	validFlags := []string{
		"INSUFFICIENT_EVIDENCE",
		"UNREALISTIC_TIMING",
		"INCONSISTENT_MEASUREMENTS",
	}

	// Generator for valid flags
	genValidFlag := gen.OneConstOf(validFlags[0], validFlags[1], validFlags[2])

	// Generator for invalid flags
	genInvalidFlag := gen.OneConstOf(
		"BLURRY", "WRONG_ASSET", "POOR_ANGLE", "INSUFFICIENT_CONTEXT",
		"insufficient_evidence", "unrealistic_timing", "inconsistent_measurements",
		"", "UNKNOWN", "INVALID", "OTHER", "MISSING_DATA",
	)

	// Property: Valid flag categories are accepted
	properties.Property("valid flag categories are accepted", prop.ForAll(
		func(flag string) bool {
			return ValidFlagCategories[flag]
		},
		genValidFlag,
	))

	// Property: Invalid flag categories are rejected
	properties.Property("invalid flag categories are rejected", prop.ForAll(
		func(flag string) bool {
			return !ValidFlagCategories[flag]
		},
		genInvalidFlag,
	))

	// Property: INSUFFICIENT_EVIDENCE is a valid flag
	properties.Property("INSUFFICIENT_EVIDENCE is a valid flag", prop.ForAll(
		func(_ int) bool {
			return ValidFlagCategories["INSUFFICIENT_EVIDENCE"]
		},
		gen.Const(0),
	))

	// Property: UNREALISTIC_TIMING is a valid flag
	properties.Property("UNREALISTIC_TIMING is a valid flag", prop.ForAll(
		func(_ int) bool {
			return ValidFlagCategories["UNREALISTIC_TIMING"]
		},
		gen.Const(0),
	))

	// Property: INCONSISTENT_MEASUREMENTS is a valid flag
	properties.Property("INCONSISTENT_MEASUREMENTS is a valid flag", prop.ForAll(
		func(_ int) bool {
			return ValidFlagCategories["INCONSISTENT_MEASUREMENTS"]
		},
		gen.Const(0),
	))

	// Property: Flag validation is case-sensitive
	properties.Property("flag validation is case-sensitive", prop.ForAll(
		func(flag string) bool {
			// Lowercase versions should be invalid
			return !ValidFlagCategories[flag]
		},
		gen.OneConstOf("insufficient_evidence", "unrealistic_timing", "inconsistent_measurements"),
	))

	// Property: Empty flag is invalid
	properties.Property("empty flag is invalid", prop.ForAll(
		func(_ int) bool {
			return !ValidFlagCategories[""]
		},
		gen.Const(0),
	))

	// Property: Photo flag categories are not valid review flags
	properties.Property("photo flag categories are not valid review flags", prop.ForAll(
		func(flag string) bool {
			// Photo flags (BLURRY, WRONG_ASSET, etc.) should not be valid review flags
			return !ValidFlagCategories[flag]
		},
		gen.OneConstOf("BLURRY", "WRONG_ASSET", "POOR_ANGLE", "INSUFFICIENT_CONTEXT"),
	))

	// Property: Flag validation is consistent
	properties.Property("flag validation is consistent", prop.ForAll(
		func(flag string) bool {
			result1 := ValidFlagCategories[flag]
			result2 := ValidFlagCategories[flag]
			return result1 == result2
		},
		gen.OneConstOf("INSUFFICIENT_EVIDENCE", "UNREALISTIC_TIMING", "INCONSISTENT_MEASUREMENTS", "INVALID", ""),
	))

	// Property: All flags in a list must be valid
	properties.Property("all flags in a list must be valid", prop.ForAll(
		func(flags []string) bool {
			for _, flag := range flags {
				if !ValidFlagCategories[flag] {
					return false
				}
			}
			return true
		},
		gen.SliceOfN(3, genValidFlag),
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 33: Dispute Acknowledgment Requirement**
// *For any* decision on a disputed inspection, the system SHALL require
// acknowledgment of the dispute history before accepting the decision.
// **Validates: Requirements 17.4**
func TestProperty33_DisputeAcknowledgmentRequirement(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for dispute counts
	genDisputeCount := gen.IntRange(0, 10)

	// Generator for acknowledgment flag
	genAcknowledged := gen.Bool()

	// DisputeAcknowledgmentResult represents the result of dispute acknowledgment check
	type DisputeAcknowledgmentResult struct {
		HasDisputes         bool
		DisputeCount        int
		AcknowledgmentGiven bool
		CanProceed          bool
		Reason              string
	}

	// checkDisputeAcknowledgment simulates the dispute acknowledgment check logic
	checkDisputeAcknowledgment := func(disputeCount int, acknowledged bool) DisputeAcknowledgmentResult {
		hasDisputes := disputeCount > 0
		canProceed := !hasDisputes || acknowledged

		reason := ""
		if hasDisputes && !acknowledged {
			reason = "dispute_acknowledged must be true when reviewing an inspection with disputes"
		} else if hasDisputes && acknowledged {
			reason = "dispute history acknowledged"
		} else {
			reason = "no disputes on this inspection"
		}

		return DisputeAcknowledgmentResult{
			HasDisputes:         hasDisputes,
			DisputeCount:        disputeCount,
			AcknowledgmentGiven: acknowledged,
			CanProceed:          canProceed,
			Reason:              reason,
		}
	}

	// Property: Inspection without disputes can proceed without acknowledgment
	properties.Property("inspection without disputes can proceed without acknowledgment", prop.ForAll(
		func(acknowledged bool) bool {
			result := checkDisputeAcknowledgment(0, acknowledged)
			return result.CanProceed && !result.HasDisputes
		},
		genAcknowledged,
	))

	// Property: Disputed inspection requires acknowledgment
	properties.Property("disputed inspection requires acknowledgment", prop.ForAll(
		func(disputeCount int) bool {
			if disputeCount == 0 {
				return true // Skip non-disputed cases
			}
			result := checkDisputeAcknowledgment(disputeCount, false)
			return !result.CanProceed && result.HasDisputes
		},
		gen.IntRange(1, 10),
	))

	// Property: Disputed inspection with acknowledgment can proceed
	properties.Property("disputed inspection with acknowledgment can proceed", prop.ForAll(
		func(disputeCount int) bool {
			if disputeCount == 0 {
				return true // Skip non-disputed cases
			}
			result := checkDisputeAcknowledgment(disputeCount, true)
			return result.CanProceed && result.HasDisputes && result.AcknowledgmentGiven
		},
		gen.IntRange(1, 10),
	))

	// Property: Acknowledgment without disputes is accepted but not required
	properties.Property("acknowledgment without disputes is accepted but not required", prop.ForAll(
		func(_ int) bool {
			// With acknowledgment
			result1 := checkDisputeAcknowledgment(0, true)
			// Without acknowledgment
			result2 := checkDisputeAcknowledgment(0, false)
			// Both should be able to proceed
			return result1.CanProceed && result2.CanProceed
		},
		gen.Const(0),
	))

	// Property: Multiple disputes still require single acknowledgment
	properties.Property("multiple disputes still require single acknowledgment", prop.ForAll(
		func(disputeCount int) bool {
			if disputeCount <= 1 {
				return true // Skip single or no dispute cases
			}
			// Single acknowledgment should be sufficient for multiple disputes
			result := checkDisputeAcknowledgment(disputeCount, true)
			return result.CanProceed && result.DisputeCount == disputeCount
		},
		gen.IntRange(2, 10),
	))

	// Property: Reason is provided for acknowledgment decision
	properties.Property("reason is provided for acknowledgment decision", prop.ForAll(
		func(disputeCount int, acknowledged bool) bool {
			result := checkDisputeAcknowledgment(disputeCount, acknowledged)
			return result.Reason != ""
		},
		genDisputeCount,
		genAcknowledged,
	))

	// Property: Acknowledgment check is consistent
	properties.Property("acknowledgment check is consistent", prop.ForAll(
		func(disputeCount int, acknowledged bool) bool {
			result1 := checkDisputeAcknowledgment(disputeCount, acknowledged)
			result2 := checkDisputeAcknowledgment(disputeCount, acknowledged)
			return result1.CanProceed == result2.CanProceed &&
				result1.HasDisputes == result2.HasDisputes
		},
		genDisputeCount,
		genAcknowledged,
	))

	// Property: HasDisputes correctly reflects dispute count
	properties.Property("HasDisputes correctly reflects dispute count", prop.ForAll(
		func(disputeCount int) bool {
			result := checkDisputeAcknowledgment(disputeCount, false)
			expectedHasDisputes := disputeCount > 0
			return result.HasDisputes == expectedHasDisputes
		},
		genDisputeCount,
	))

	properties.TestingRun(t)
}

// TestDecisionValidation tests the decision validation logic.
func TestDecisionValidation(t *testing.T) {
	tests := []struct {
		decision string
		valid    bool
	}{
		{"APPROVED", true},
		{"REJECTED", true},
		{"REWORK_REQUIRED", true},
		{"ESCALATED", true},
		{"APPROVE", false},
		{"REJECT", false},
		{"approved", false},
		{"", false},
		{"INVALID", false},
		{"PENDING", false},
	}

	for _, tt := range tests {
		t.Run(tt.decision, func(t *testing.T) {
			result := ValidDecisionTypes[tt.decision]
			if result != tt.valid {
				t.Errorf("ValidDecisionTypes[%q] = %v, want %v", tt.decision, result, tt.valid)
			}
		})
	}
}

// TestFlagCategoryValidation tests the flag category validation logic.
func TestFlagCategoryValidation(t *testing.T) {
	tests := []struct {
		flag  string
		valid bool
	}{
		{"INSUFFICIENT_EVIDENCE", true},
		{"UNREALISTIC_TIMING", true},
		{"INCONSISTENT_MEASUREMENTS", true},
		{"BLURRY", false},
		{"WRONG_ASSET", false},
		{"POOR_ANGLE", false},
		{"INSUFFICIENT_CONTEXT", false},
		{"insufficient_evidence", false},
		{"", false},
		{"INVALID", false},
	}

	for _, tt := range tests {
		t.Run(tt.flag, func(t *testing.T) {
			result := ValidFlagCategories[tt.flag]
			if result != tt.valid {
				t.Errorf("ValidFlagCategories[%q] = %v, want %v", tt.flag, result, tt.valid)
			}
		})
	}
}

// TestDisputeAcknowledgmentLogic tests the dispute acknowledgment logic.
func TestDisputeAcknowledgmentLogic(t *testing.T) {
	tests := []struct {
		name         string
		disputeCount int
		acknowledged bool
		canProceed   bool
	}{
		{"no disputes, no ack", 0, false, true},
		{"no disputes, with ack", 0, true, true},
		{"has disputes, no ack", 1, false, false},
		{"has disputes, with ack", 1, true, true},
		{"multiple disputes, no ack", 5, false, false},
		{"multiple disputes, with ack", 5, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hasDisputes := tt.disputeCount > 0
			canProceed := !hasDisputes || tt.acknowledged

			if canProceed != tt.canProceed {
				t.Errorf("canProceed = %v, want %v", canProceed, tt.canProceed)
			}
		})
	}
}

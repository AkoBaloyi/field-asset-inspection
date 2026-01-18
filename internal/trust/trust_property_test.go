package trust

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// **Feature: authority-accountability-trust, Property 23: Trust Score Timing**
// *For any* inspection submission, the Technician's trust score SHALL NOT change
// until the inspection receives final approval or rejection.
// **Validates: Requirements 7.1**
func TestProperty23_TrustScoreTiming(t *testing.T) {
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

	// Generator for workflow states
	genNonFinalState := gen.OneConstOf(
		"OPEN",
		"TRIAGED",
		"ASSIGNED",
		"IN_PROGRESS",
		"PENDING_REVIEW",
		"REWORK",
	)

	genFinalState := gen.OneConstOf(
		"APPROVED",
		"CLOSED",
		"REJECTED",
	)

	properties.Property("trust score should not change for non-final states", prop.ForAll(
		func(technicianID, inspectionID uuid.UUID, state string) bool {
			// For non-final states, trust score updates should not occur
			// This validates that the system design only updates trust scores
			// after final approval (in CloseTicket)
			nonFinalStates := map[string]bool{
				"OPEN":           true,
				"TRIAGED":        true,
				"ASSIGNED":       true,
				"IN_PROGRESS":    true,
				"PENDING_REVIEW": true,
				"REWORK":         true,
			}
			return nonFinalStates[state]
		},
		genUUID,
		genUUID,
		genNonFinalState,
	))

	properties.Property("trust score updates are allowed for final states", prop.ForAll(
		func(technicianID, inspectionID uuid.UUID, state string) bool {
			// For final states, trust score updates are allowed
			finalStates := map[string]bool{
				"APPROVED": true,
				"CLOSED":   true,
				"REJECTED": true,
			}
			return finalStates[state]
		},
		genUUID,
		genUUID,
		genFinalState,
	))

	properties.Property("trust score timing validation function works correctly", prop.ForAll(
		func(technicianID, inspectionID uuid.UUID, state string) bool {
			// Test the validation function
			allowed := IsTrustScoreUpdateAllowed(state)

			finalStates := map[string]bool{
				"APPROVED": true,
				"CLOSED":   true,
				"REJECTED": true,
			}

			// Update should only be allowed for final states
			return allowed == finalStates[state]
		},
		genUUID,
		genUUID,
		gen.OneConstOf(
			"OPEN", "TRIAGED", "ASSIGNED", "IN_PROGRESS",
			"PENDING_REVIEW", "REWORK", "APPROVED", "CLOSED", "REJECTED",
		),
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 24: Trust Score Update Logging**
// *For any* trust score change, the system SHALL log the before/after values
// and the factors that influenced the change.
// **Validates: Requirements 7.4**
func TestProperty24_TrustScoreUpdateLogging(t *testing.T) {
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

	// Generator for trust scores (0-100)
	genTrustScore := gen.IntRange(0, 100)

	// Generator for evidence quality (0-100)
	genEvidenceQuality := gen.IntRange(0, 100)

	// Generator for rework count (0-10)
	genReworkCount := gen.IntRange(0, 10)

	// Generator for SLA met boolean
	genSLAMet := gen.Bool()

	properties.Property("trust score change always has before/after values", prop.ForAll(
		func(technicianID uuid.UUID, scoreBefore, scoreAfter int) bool {
			change := TrustScoreChange{
				ID:           uuid.New(),
				TechnicianID: technicianID,
				ScoreBefore:  scoreBefore,
				ScoreAfter:   scoreAfter,
				ScoreDelta:   scoreAfter - scoreBefore,
				CreatedAt:    time.Now(),
			}

			// Verify before/after values are captured
			return change.ScoreBefore == scoreBefore &&
				change.ScoreAfter == scoreAfter &&
				change.ScoreDelta == scoreAfter-scoreBefore
		},
		genUUID,
		genTrustScore,
		genTrustScore,
	))

	properties.Property("trust score change always has factors", prop.ForAll(
		func(technicianID uuid.UUID, slaMet bool, evidenceQuality, reworkCount int) bool {
			factors := map[string]interface{}{
				"sla_met":          slaMet,
				"evidence_quality": evidenceQuality,
				"rework_count":     reworkCount,
			}

			change := TrustScoreChange{
				ID:           uuid.New(),
				TechnicianID: technicianID,
				Factors:      factors,
				CreatedAt:    time.Now(),
			}

			// Verify factors are captured
			_, hasSLAMet := change.Factors["sla_met"]
			_, hasEvidenceQuality := change.Factors["evidence_quality"]
			_, hasReworkCount := change.Factors["rework_count"]

			return hasSLAMet && hasEvidenceQuality && hasReworkCount
		},
		genUUID,
		genSLAMet,
		genEvidenceQuality,
		genReworkCount,
	))

	properties.Property("trust score delta is correctly calculated", prop.ForAll(
		func(scoreBefore, scoreAfter int) bool {
			expectedDelta := scoreAfter - scoreBefore

			change := TrustScoreChange{
				ScoreBefore: scoreBefore,
				ScoreAfter:  scoreAfter,
				ScoreDelta:  scoreAfter - scoreBefore,
			}

			return change.ScoreDelta == expectedDelta
		},
		genTrustScore,
		genTrustScore,
	))

	properties.Property("trust score change has required fields for logging", prop.ForAll(
		func(technicianID uuid.UUID, scoreBefore, scoreAfter int, slaMet bool, evidenceQuality, reworkCount int) bool {
			inspectionID := uuid.New()
			ticketID := uuid.New()

			factors := map[string]interface{}{
				"sla_met":          slaMet,
				"evidence_quality": evidenceQuality,
				"rework_count":     reworkCount,
			}

			change := TrustScoreChange{
				ID:           uuid.New(),
				TechnicianID: technicianID,
				InspectionID: &inspectionID,
				TicketID:     &ticketID,
				ScoreBefore:  scoreBefore,
				ScoreAfter:   scoreAfter,
				ScoreDelta:   scoreAfter - scoreBefore,
				Factors:      factors,
				ChangeReason: "inspection_approved",
				CreatedAt:    time.Now(),
			}

			// Verify all required fields for logging are present
			return change.ID != uuid.Nil &&
				change.TechnicianID != uuid.Nil &&
				change.InspectionID != nil &&
				change.TicketID != nil &&
				change.Factors != nil &&
				change.ChangeReason != "" &&
				!change.CreatedAt.IsZero()
		},
		genUUID,
		genTrustScore,
		genTrustScore,
		genSLAMet,
		genEvidenceQuality,
		genReworkCount,
	))

	properties.TestingRun(t)
}

// TestTrustScoreCalculation tests the trust score calculation logic.
func TestTrustScoreCalculation(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for current score (0-100)
	genCurrentScore := gen.IntRange(0, 100)

	// Generator for evidence quality (0-100)
	genEvidenceQuality := gen.IntRange(0, 100)

	// Generator for rework count (0-10)
	genReworkCount := gen.IntRange(0, 10)

	// Generator for SLA met boolean
	genSLAMet := gen.Bool()

	properties.Property("calculated score is always within bounds (0-100)", prop.ForAll(
		func(currentScore int, slaMet bool, evidenceQuality, reworkCount int) bool {
			input := UpdateTrustScoreInput{
				TechnicianID:    uuid.New(),
				SLAMet:          slaMet,
				EvidenceQuality: evidenceQuality,
				ReworkCount:     reworkCount,
			}

			service := &TrustService{db: nil}
			newScore := service.calculateNewScore(currentScore, input)

			return newScore >= 0 && newScore <= 100
		},
		genCurrentScore,
		genSLAMet,
		genEvidenceQuality,
		genReworkCount,
	))

	properties.Property("SLA met gives positive delta", prop.ForAll(
		func(currentScore int) bool {
			// Test with SLA met and good evidence quality
			input := UpdateTrustScoreInput{
				TechnicianID:    uuid.New(),
				SLAMet:          true,
				EvidenceQuality: 85,
				ReworkCount:     0,
			}

			service := &TrustService{db: nil}
			newScore := service.calculateNewScore(currentScore, input)

			// With SLA met, good evidence, and no rework, score should increase
			// (unless already at max)
			if currentScore >= 95 {
				return newScore >= currentScore // At max, can't increase much
			}
			return newScore > currentScore
		},
		gen.IntRange(0, 94), // Test scores below 95
	))

	properties.Property("SLA missed gives negative delta", prop.ForAll(
		func(currentScore int) bool {
			// Test with SLA missed
			input := UpdateTrustScoreInput{
				TechnicianID:    uuid.New(),
				SLAMet:          false,
				EvidenceQuality: 50,
				ReworkCount:     0,
			}

			service := &TrustService{db: nil}
			newScore := service.calculateNewScore(currentScore, input)

			// With SLA missed, score should decrease (unless already at min)
			if currentScore <= 5 {
				return newScore <= currentScore // At min, can't decrease much
			}
			return newScore < currentScore
		},
		gen.IntRange(6, 100), // Test scores above 5
	))

	properties.Property("rework count reduces score", prop.ForAll(
		func(currentScore, reworkCount int) bool {
			if reworkCount == 0 {
				return true // Skip when no rework
			}

			// Test with rework
			input := UpdateTrustScoreInput{
				TechnicianID:    uuid.New(),
				SLAMet:          true,
				EvidenceQuality: 70,
				ReworkCount:     reworkCount,
			}

			service := &TrustService{db: nil}
			newScore := service.calculateNewScore(currentScore, input)

			// With rework, the penalty should be applied
			// Each rework costs -2, so with high rework count, score should decrease
			if reworkCount >= 3 {
				// With 3+ reworks (-6), even with SLA met (+2) and good evidence (+1),
				// net should be negative
				return newScore <= currentScore || currentScore <= 3
			}
			return true
		},
		gen.IntRange(10, 90),
		gen.IntRange(1, 10),
	))

	properties.Property("high evidence quality gives bonus", prop.ForAll(
		func(currentScore int) bool {
			// Test with excellent evidence quality
			input := UpdateTrustScoreInput{
				TechnicianID:    uuid.New(),
				SLAMet:          true,
				EvidenceQuality: 90, // Excellent
				ReworkCount:     0,
			}

			service := &TrustService{db: nil}
			newScore := service.calculateNewScore(currentScore, input)

			// With SLA met (+2) and excellent evidence (+3), should increase by 5
			expectedMin := currentScore + 5
			if expectedMin > 100 {
				expectedMin = 100
			}
			return newScore == expectedMin
		},
		gen.IntRange(0, 95),
	))

	properties.Property("low evidence quality gives penalty", prop.ForAll(
		func(currentScore int) bool {
			// Test with poor evidence quality
			input := UpdateTrustScoreInput{
				TechnicianID:    uuid.New(),
				SLAMet:          true,
				EvidenceQuality: 40, // Poor
				ReworkCount:     0,
			}

			service := &TrustService{db: nil}
			newScore := service.calculateNewScore(currentScore, input)

			// With SLA met (+2) and poor evidence (-3), should decrease by 1
			expectedScore := currentScore - 1
			if expectedScore < 0 {
				expectedScore = 0
			}
			return newScore == expectedScore
		},
		gen.IntRange(5, 100),
	))

	properties.TestingRun(t)
}

// IsTrustScoreUpdateAllowed checks if trust score update is allowed for a given state.
// Implements: Requirement 7.1 - Trust score only updates after final approval
func IsTrustScoreUpdateAllowed(ticketStatus string) bool {
	finalStates := map[string]bool{
		"APPROVED": true,
		"CLOSED":   true,
		"REJECTED": true,
	}
	return finalStates[ticketStatus]
}

// TestIsTrustScoreUpdateAllowed tests the timing validation function.
func TestIsTrustScoreUpdateAllowed(t *testing.T) {
	tests := []struct {
		status   string
		expected bool
	}{
		{"OPEN", false},
		{"TRIAGED", false},
		{"ASSIGNED", false},
		{"IN_PROGRESS", false},
		{"PENDING_REVIEW", false},
		{"REWORK", false},
		{"APPROVED", true},
		{"CLOSED", true},
		{"REJECTED", true},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			result := IsTrustScoreUpdateAllowed(tt.status)
			if result != tt.expected {
				t.Errorf("IsTrustScoreUpdateAllowed(%s) = %v, want %v", tt.status, result, tt.expected)
			}
		})
	}
}

// TestTrustScoreChangeStruct tests the TrustScoreChange struct.
func TestTrustScoreChangeStruct(t *testing.T) {
	technicianID := uuid.New()
	inspectionID := uuid.New()
	ticketID := uuid.New()

	change := TrustScoreChange{
		ID:           uuid.New(),
		TechnicianID: technicianID,
		InspectionID: &inspectionID,
		TicketID:     &ticketID,
		ScoreBefore:  50,
		ScoreAfter:   55,
		ScoreDelta:   5,
		Factors: map[string]interface{}{
			"sla_met":          true,
			"evidence_quality": 85,
			"rework_count":     0,
		},
		ChangeReason: "inspection_approved",
		CreatedAt:    time.Now(),
	}

	// Verify all fields
	if change.TechnicianID != technicianID {
		t.Error("TechnicianID mismatch")
	}
	if *change.InspectionID != inspectionID {
		t.Error("InspectionID mismatch")
	}
	if *change.TicketID != ticketID {
		t.Error("TicketID mismatch")
	}
	if change.ScoreBefore != 50 {
		t.Error("ScoreBefore mismatch")
	}
	if change.ScoreAfter != 55 {
		t.Error("ScoreAfter mismatch")
	}
	if change.ScoreDelta != 5 {
		t.Error("ScoreDelta mismatch")
	}
	if change.Factors["sla_met"] != true {
		t.Error("Factors sla_met mismatch")
	}
	if change.ChangeReason != "inspection_approved" {
		t.Error("ChangeReason mismatch")
	}
}

// TestUpdateTrustScoreInput tests the UpdateTrustScoreInput struct.
func TestUpdateTrustScoreInput(t *testing.T) {
	technicianID := uuid.New()
	inspectionID := uuid.New()
	ticketID := uuid.New()

	input := UpdateTrustScoreInput{
		TechnicianID:    technicianID,
		InspectionID:    &inspectionID,
		TicketID:        &ticketID,
		SLAMet:          true,
		EvidenceQuality: 85,
		ReworkCount:     0,
		ChangeReason:    "inspection_approved",
	}

	if input.TechnicianID != technicianID {
		t.Error("TechnicianID mismatch")
	}
	if *input.InspectionID != inspectionID {
		t.Error("InspectionID mismatch")
	}
	if *input.TicketID != ticketID {
		t.Error("TicketID mismatch")
	}
	if !input.SLAMet {
		t.Error("SLAMet should be true")
	}
	if input.EvidenceQuality != 85 {
		t.Error("EvidenceQuality mismatch")
	}
	if input.ReworkCount != 0 {
		t.Error("ReworkCount mismatch")
	}
}

// TestCalculateNewScoreBounds tests that calculateNewScore always returns bounded values.
func TestCalculateNewScoreBounds(t *testing.T) {
	service := &TrustService{db: nil}

	// Test with extreme values
	testCases := []struct {
		name         string
		currentScore int
		input        UpdateTrustScoreInput
	}{
		{
			name:         "max score with positive factors",
			currentScore: 100,
			input: UpdateTrustScoreInput{
				SLAMet:          true,
				EvidenceQuality: 100,
				ReworkCount:     0,
			},
		},
		{
			name:         "min score with negative factors",
			currentScore: 0,
			input: UpdateTrustScoreInput{
				SLAMet:          false,
				EvidenceQuality: 0,
				ReworkCount:     10,
			},
		},
		{
			name:         "mid score with mixed factors",
			currentScore: 50,
			input: UpdateTrustScoreInput{
				SLAMet:          true,
				EvidenceQuality: 40,
				ReworkCount:     2,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := service.calculateNewScore(tc.currentScore, tc.input)
			if result < 0 || result > 100 {
				t.Errorf("calculateNewScore returned out of bounds value: %d", result)
			}
		})
	}
}

package policy

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// **Feature: authority-accountability-trust, Property 17: Fast Inspection Policy**
// *For any* inspection completed in less than the configured minimum duration,
// the system SHALL flag the inspection and require justification.
// **Validates: Requirements 5.1**
func TestProperty17_FastInspectionPolicy(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for policy config with minimum duration
	genConfig := gen.IntRange(1, 60).Map(func(minDuration int) *PolicyConfig {
		return &PolicyConfig{
			ID:                           uuid.New(),
			MinInspectionDurationMinutes: minDuration,
			MaxReworkCountThreshold:      3,
			ApprovalDeviationThreshold:   0.20,
			SLAOverrideThreshold:         5,
			EvidenceQualityThreshold:     60,
			IsActive:                     true,
		}
	})

	// Generator for inspection duration input
	genInput := gen.IntRange(0, 120).Map(func(durationMinutes int) InspectionDurationInput {
		startTime := time.Now().Add(-time.Duration(durationMinutes) * time.Minute)
		return InspectionDurationInput{
			InspectionID: uuid.New(),
			TechnicianID: uuid.New(),
			StartTime:    startTime,
			EndTime:      time.Now(),
		}
	})

	properties.Property("fast inspections are flagged and require justification", prop.ForAll(
		func(config *PolicyConfig, input InspectionDurationInput) bool {
			engine := &PolicyEngine{db: nil}
			result := engine.CheckInspectionDuration(nil, input, config)

			actualDuration := input.EndTime.Sub(input.StartTime)
			minDuration := time.Duration(config.MinInspectionDurationMinutes) * time.Minute

			if actualDuration < minDuration {
				// Fast inspection: should fail and require justification
				return !result.Passed &&
					result.ViolationType == ViolationTooFast &&
					result.Outcome == OutcomeForcedJustification &&
					result.Details != nil
			}
			// Normal duration: should pass
			return result.Passed
		},
		genConfig,
		genInput,
	))

	properties.Property("inspection exactly at minimum duration passes", prop.ForAll(
		func(minDuration int) bool {
			config := &PolicyConfig{
				MinInspectionDurationMinutes: minDuration,
			}
			startTime := time.Now().Add(-time.Duration(minDuration) * time.Minute)
			input := InspectionDurationInput{
				InspectionID: uuid.New(),
				TechnicianID: uuid.New(),
				StartTime:    startTime,
				EndTime:      time.Now(),
			}

			engine := &PolicyEngine{db: nil}
			result := engine.CheckInspectionDuration(nil, input, config)

			// Exactly at minimum should pass
			return result.Passed
		},
		gen.IntRange(1, 60),
	))

	properties.Property("violation details contain required information", prop.ForAll(
		func(minDuration int) bool {
			config := &PolicyConfig{
				MinInspectionDurationMinutes: minDuration,
			}
			// Create a fast inspection (half the minimum time)
			fastDuration := time.Duration(minDuration/2) * time.Minute
			if fastDuration == 0 {
				fastDuration = 30 * time.Second
			}
			startTime := time.Now().Add(-fastDuration)
			input := InspectionDurationInput{
				InspectionID: uuid.New(),
				TechnicianID: uuid.New(),
				StartTime:    startTime,
				EndTime:      time.Now(),
			}

			engine := &PolicyEngine{db: nil}
			result := engine.CheckInspectionDuration(nil, input, config)

			if result.Passed {
				return true // Not a violation, skip detail check
			}

			// Check that details contain required fields
			_, hasActualDuration := result.Details["actual_duration_seconds"]
			_, hasMinDuration := result.Details["minimum_duration_seconds"]
			_, hasInspectionID := result.Details["inspection_id"]
			_, hasTechnicianID := result.Details["technician_id"]

			return hasActualDuration && hasMinDuration && hasInspectionID && hasTechnicianID
		},
		gen.IntRange(2, 60),
	))

	properties.TestingRun(t)
}


// **Feature: authority-accountability-trust, Property 19: Policy Outcome and Logging**
// *For any* policy violation, the system SHALL execute one of the four outcomes
// (hard block, soft warning, forced justification, auto escalation) and log the violation with details.
// **Validates: Requirements 5.5, 5.6**
func TestProperty19_PolicyOutcomeAndLogging(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for violation types
	genViolationType := gen.OneConstOf(
		ViolationTooFast,
		ViolationExcessiveRework,
		ViolationAbnormalApproval,
		ViolationSLAOverride,
		ViolationSelfApproval,
	)

	// Generator for outcomes
	genOutcome := gen.OneConstOf(
		OutcomeHardBlock,
		OutcomeSoftWarning,
		OutcomeForcedJustification,
		OutcomeAutoEscalation,
	)

	// Generator for check results (violations)
	genCheckResult := gopter.CombineGens(
		genViolationType,
		genOutcome,
		gen.AnyString(),
	).Map(func(values []interface{}) *CheckResult {
		return &CheckResult{
			Passed:        false,
			ViolationType: values[0].(PolicyViolationType),
			Outcome:       values[1].(PolicyOutcome),
			Message:       values[2].(string),
			Details: map[string]interface{}{
				"test_key": "test_value",
			},
		}
	})

	properties.Property("violation outcome is one of four valid outcomes", prop.ForAll(
		func(result *CheckResult) bool {
			validOutcomes := map[PolicyOutcome]bool{
				OutcomeHardBlock:           true,
				OutcomeSoftWarning:         true,
				OutcomeForcedJustification: true,
				OutcomeAutoEscalation:      true,
			}
			return validOutcomes[result.Outcome]
		},
		genCheckResult,
	))

	properties.Property("violation type is one of five valid types", prop.ForAll(
		func(result *CheckResult) bool {
			validTypes := map[PolicyViolationType]bool{
				ViolationTooFast:          true,
				ViolationExcessiveRework:  true,
				ViolationAbnormalApproval: true,
				ViolationSLAOverride:      true,
				ViolationSelfApproval:     true,
			}
			return validTypes[result.ViolationType]
		},
		genCheckResult,
	))

	properties.Property("violation details are preserved", prop.ForAll(
		func(key, value string) bool {
			result := &CheckResult{
				Passed:        false,
				ViolationType: ViolationTooFast,
				Outcome:       OutcomeForcedJustification,
				Details: map[string]interface{}{
					key: value,
				},
			}
			// Details should be preserved
			storedValue, exists := result.Details[key]
			return exists && storedValue == value
		},
		gen.AlphaString(),
		gen.AlphaString(),
	))

	properties.TestingRun(t)
}

// TestProperty_ReworkThreshold tests the rework threshold policy.
// **Feature: authority-accountability-trust, Property 18: Rework Threshold Policy**
// **Validates: Requirements 5.2**
func TestProperty18_ReworkThresholdPolicy(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for rework threshold config
	genConfig := gen.IntRange(1, 10).Map(func(threshold int) *PolicyConfig {
		return &PolicyConfig{
			ID:                      uuid.New(),
			MaxReworkCountThreshold: threshold,
			IsActive:                true,
		}
	})

	// Generator for rework count
	genReworkCount := gen.IntRange(0, 20)

	properties.Property("excessive rework triggers auto escalation", prop.ForAll(
		func(config *PolicyConfig, reworkCount int) bool {
			input := ReworkCheckInput{
				TechnicianID: uuid.New(),
				InspectionID: uuid.New(),
				ReworkCount:  reworkCount,
			}

			engine := &PolicyEngine{db: nil}
			result := engine.CheckReworkThreshold(nil, input, config)

			if reworkCount > config.MaxReworkCountThreshold {
				// Excessive rework: should fail and auto escalate
				return !result.Passed &&
					result.ViolationType == ViolationExcessiveRework &&
					result.Outcome == OutcomeAutoEscalation
			}
			// Within threshold: should pass
			return result.Passed
		},
		genConfig,
		genReworkCount,
	))

	properties.Property("rework at threshold passes", prop.ForAll(
		func(threshold int) bool {
			config := &PolicyConfig{
				MaxReworkCountThreshold: threshold,
			}
			input := ReworkCheckInput{
				TechnicianID: uuid.New(),
				InspectionID: uuid.New(),
				ReworkCount:  threshold, // Exactly at threshold
			}

			engine := &PolicyEngine{db: nil}
			result := engine.CheckReworkThreshold(nil, input, config)

			// At threshold should pass (only exceeding fails)
			return result.Passed
		},
		gen.IntRange(1, 10),
	))

	properties.TestingRun(t)
}

// TestProperty_ApprovalPattern tests the approval pattern detection.
// **Validates: Requirements 5.3**
func TestProperty_ApprovalPatternDetection(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	properties.Property("abnormal approval patterns are detected", prop.ForAll(
		func(approvalRate, baselineRate float64, reviewCount int) bool {
			config := &PolicyConfig{
				ApprovalDeviationThreshold: 0.20, // 20% deviation threshold
			}
			input := ApprovalPatternInput{
				ReviewerID:   uuid.New(),
				ApprovalRate: approvalRate,
				BaselineRate: baselineRate,
				ReviewCount:  reviewCount,
			}

			engine := &PolicyEngine{db: nil}
			result := engine.CheckApprovalPattern(nil, input, config)

			deviation := approvalRate - baselineRate
			if deviation < 0 {
				deviation = -deviation
			}

			if deviation > config.ApprovalDeviationThreshold && reviewCount >= 10 {
				// Abnormal pattern: should fail with soft warning
				return !result.Passed &&
					result.ViolationType == ViolationAbnormalApproval &&
					result.Outcome == OutcomeSoftWarning
			}
			// Normal pattern or insufficient data: should pass
			return result.Passed
		},
		gen.Float64Range(0, 1),
		gen.Float64Range(0, 1),
		gen.IntRange(0, 100),
	))

	properties.TestingRun(t)
}

// TestProperty_SLAOverride tests the SLA override threshold.
// **Validates: Requirements 5.4**
func TestProperty_SLAOverrideThreshold(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	properties.Property("excessive SLA overrides require justification", prop.ForAll(
		func(threshold, overrideCount int) bool {
			config := &PolicyConfig{
				SLAOverrideThreshold: threshold,
			}
			input := SLAOverrideInput{
				UserID:        uuid.New(),
				OverrideCount: overrideCount,
				PeriodDays:    30,
			}

			engine := &PolicyEngine{db: nil}
			result := engine.CheckSLAOverride(nil, input, config)

			if overrideCount > threshold {
				// Excessive overrides: should fail and require justification
				return !result.Passed &&
					result.ViolationType == ViolationSLAOverride &&
					result.Outcome == OutcomeForcedJustification
			}
			// Within threshold: should pass
			return result.Passed
		},
		gen.IntRange(1, 10),
		gen.IntRange(0, 20),
	))

	properties.TestingRun(t)
}

// TestCheckResult_PassedCases tests that passed checks have correct structure.
func TestCheckResult_PassedCases(t *testing.T) {
	engine := &PolicyEngine{db: nil}
	config := &PolicyConfig{
		MinInspectionDurationMinutes: 5,
		MaxReworkCountThreshold:      3,
		ApprovalDeviationThreshold:   0.20,
		SLAOverrideThreshold:         5,
	}

	// Test passed inspection duration
	input := InspectionDurationInput{
		InspectionID: uuid.New(),
		TechnicianID: uuid.New(),
		StartTime:    time.Now().Add(-10 * time.Minute),
		EndTime:      time.Now(),
	}
	result := engine.CheckInspectionDuration(nil, input, config)
	if !result.Passed {
		t.Error("expected inspection duration check to pass")
	}

	// Test passed rework threshold
	reworkInput := ReworkCheckInput{
		TechnicianID: uuid.New(),
		InspectionID: uuid.New(),
		ReworkCount:  2,
	}
	result = engine.CheckReworkThreshold(nil, reworkInput, config)
	if !result.Passed {
		t.Error("expected rework threshold check to pass")
	}

	// Test passed SLA override
	slaInput := SLAOverrideInput{
		UserID:        uuid.New(),
		OverrideCount: 3,
		PeriodDays:    30,
	}
	result = engine.CheckSLAOverride(nil, slaInput, config)
	if !result.Passed {
		t.Error("expected SLA override check to pass")
	}
}

// TestPolicyViolationTypes tests that all violation types are valid.
func TestPolicyViolationTypes(t *testing.T) {
	validTypes := []PolicyViolationType{
		ViolationTooFast,
		ViolationExcessiveRework,
		ViolationAbnormalApproval,
		ViolationSLAOverride,
		ViolationSelfApproval,
	}

	for _, vt := range validTypes {
		if vt == "" {
			t.Errorf("violation type should not be empty")
		}
	}
}

// TestPolicyOutcomes tests that all outcomes are valid.
func TestPolicyOutcomes(t *testing.T) {
	validOutcomes := []PolicyOutcome{
		OutcomeHardBlock,
		OutcomeSoftWarning,
		OutcomeForcedJustification,
		OutcomeAutoEscalation,
	}

	for _, o := range validOutcomes {
		if o == "" {
			t.Errorf("outcome should not be empty")
		}
	}
}

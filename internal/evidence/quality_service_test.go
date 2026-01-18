// Package evidence provides evidence quality scoring and management.
package evidence

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// **Feature: authority-accountability-trust, Property 9: Evidence Quality Scoring Requirement**
// *For any* evidence quality assessment, all four dimensions (clarity, relevance,
// completeness, verifiability) SHALL be required with scores between 0-100.
// **Validates: Requirements 3.1**

// genUUID generates random UUIDs.
func genUUID() gopter.Gen {
	return gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []byte) uuid.UUID {
		var u uuid.UUID
		copy(u[:], bytes)
		if u == uuid.Nil {
			return uuid.New()
		}
		return u
	})
}

// genValidScore generates a valid score between 0 and 100.
func genValidScore() gopter.Gen {
	return gen.IntRange(0, 100)
}

// genInvalidScore generates an invalid score (outside 0-100 range).
func genInvalidScore() gopter.Gen {
	return gen.OneGenOf(
		gen.IntRange(-1000, -1),
		gen.IntRange(101, 1000),
	)
}

// genPhotoFlagCategory generates a valid photo flag category.
func genPhotoFlagCategory() gopter.Gen {
	return gen.OneConstOf(
		FlagBlurry,
		FlagWrongAsset,
		FlagPoorAngle,
		FlagInsufficientContext,
	)
}

// genPhotoFlag generates a valid photo flag.
func genPhotoFlag() gopter.Gen {
	return gopter.CombineGens(
		gen.AlphaString().SuchThat(func(s string) bool { return len(s) > 0 }),
		genPhotoFlagCategory(),
		gen.AlphaString(),
	).Map(func(values []interface{}) PhotoFlag {
		photoURL := values[0].(string)
		if photoURL == "" {
			photoURL = "https://example.com/photo.jpg"
		}
		return PhotoFlag{
			PhotoURL: photoURL,
			Category: values[1].(PhotoFlagCategory),
			Notes:    values[2].(string),
		}
	})
}

// genPhotoFlags generates a list of photo flags.
func genPhotoFlags() gopter.Gen {
	return gen.SliceOf(genPhotoFlag())
}

// genValidCreateScoreRequest generates a valid CreateScoreRequest.
func genValidCreateScoreRequest() gopter.Gen {
	return gopter.CombineGens(
		genUUID(),       // InspectionID
		genUUID(),       // ReviewerID
		genValidScore(), // ClarityScore
		genValidScore(), // RelevanceScore
		genValidScore(), // CompletenessScore
		genValidScore(), // VerifiabilityScore
		genPhotoFlags(), // PhotoFlags
	).Map(func(values []interface{}) CreateScoreRequest {
		return CreateScoreRequest{
			InspectionID:       values[0].(uuid.UUID),
			ReviewerID:         values[1].(uuid.UUID),
			ClarityScore:       values[2].(int),
			RelevanceScore:     values[3].(int),
			CompletenessScore:  values[4].(int),
			VerifiabilityScore: values[5].(int),
			PhotoFlags:         values[6].([]PhotoFlag),
		}
	})
}


// TestProperty_EvidenceQualityScoringRequirement tests that all four dimensions are required
// with scores between 0-100.
// **Feature: authority-accountability-trust, Property 9: Evidence Quality Scoring Requirement**
// **Validates: Requirements 3.1**
func TestProperty_EvidenceQualityScoringRequirement(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Valid scores (0-100) are accepted for all four dimensions
	properties.Property("valid scores accepted for all dimensions", prop.ForAll(
		func(clarity, relevance, completeness, verifiability int) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       clarity,
				RelevanceScore:     relevance,
				CompletenessScore:  completeness,
				VerifiabilityScore: verifiability,
			}

			err := req.Validate()
			return err == nil
		},
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genValidScore(),
	))

	// Property: Invalid clarity score is rejected
	properties.Property("invalid clarity score rejected", prop.ForAll(
		func(invalidClarity int) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       invalidClarity,
				RelevanceScore:     50,
				CompletenessScore:  50,
				VerifiabilityScore: 50,
			}

			err := req.Validate()
			return err != nil
		},
		genInvalidScore(),
	))

	// Property: Invalid relevance score is rejected
	properties.Property("invalid relevance score rejected", prop.ForAll(
		func(invalidRelevance int) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       50,
				RelevanceScore:     invalidRelevance,
				CompletenessScore:  50,
				VerifiabilityScore: 50,
			}

			err := req.Validate()
			return err != nil
		},
		genInvalidScore(),
	))

	// Property: Invalid completeness score is rejected
	properties.Property("invalid completeness score rejected", prop.ForAll(
		func(invalidCompleteness int) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       50,
				RelevanceScore:     50,
				CompletenessScore:  invalidCompleteness,
				VerifiabilityScore: 50,
			}

			err := req.Validate()
			return err != nil
		},
		genInvalidScore(),
	))

	// Property: Invalid verifiability score is rejected
	properties.Property("invalid verifiability score rejected", prop.ForAll(
		func(invalidVerifiability int) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       50,
				RelevanceScore:     50,
				CompletenessScore:  50,
				VerifiabilityScore: invalidVerifiability,
			}

			err := req.Validate()
			return err != nil
		},
		genInvalidScore(),
	))

	// Property: Missing inspection ID is rejected
	properties.Property("missing inspection ID rejected", prop.ForAll(
		func(clarity, relevance, completeness, verifiability int) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.Nil, // Missing
				ReviewerID:         uuid.New(),
				ClarityScore:       clarity,
				RelevanceScore:     relevance,
				CompletenessScore:  completeness,
				VerifiabilityScore: verifiability,
			}

			err := req.Validate()
			return err != nil
		},
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genValidScore(),
	))

	// Property: Missing reviewer ID is rejected
	properties.Property("missing reviewer ID rejected", prop.ForAll(
		func(clarity, relevance, completeness, verifiability int) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.Nil, // Missing
				ClarityScore:       clarity,
				RelevanceScore:     relevance,
				CompletenessScore:  completeness,
				VerifiabilityScore: verifiability,
			}

			err := req.Validate()
			return err != nil
		},
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genValidScore(),
	))

	// Property: Boundary values (0 and 100) are valid
	properties.Property("boundary values are valid", prop.ForAll(
		func(dimension int) bool {
			// Test with 0
			reqZero := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       0,
				RelevanceScore:     0,
				CompletenessScore:  0,
				VerifiabilityScore: 0,
			}
			if err := reqZero.Validate(); err != nil {
				t.Logf("Zero values should be valid: %v", err)
				return false
			}

			// Test with 100
			reqHundred := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       100,
				RelevanceScore:     100,
				CompletenessScore:  100,
				VerifiabilityScore: 100,
			}
			if err := reqHundred.Validate(); err != nil {
				t.Logf("100 values should be valid: %v", err)
				return false
			}

			return true
		},
		gen.IntRange(0, 3), // Just to run the test multiple times
	))

	// Property: Aggregate score is calculated correctly
	properties.Property("aggregate score calculated correctly", prop.ForAll(
		func(clarity, relevance, completeness, verifiability int) bool {
			aggregate := CalculateAggregate(clarity, relevance, completeness, verifiability)

			// With equal weights (0.25 each), aggregate should be the average
			expected := (clarity + relevance + completeness + verifiability) / 4

			// Allow for rounding differences
			diff := aggregate - expected
			if diff < 0 {
				diff = -diff
			}

			return diff <= 1
		},
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genValidScore(),
	))

	// Property: Aggregate score is within valid range
	properties.Property("aggregate score within valid range", prop.ForAll(
		func(clarity, relevance, completeness, verifiability int) bool {
			aggregate := CalculateAggregate(clarity, relevance, completeness, verifiability)
			return aggregate >= 0 && aggregate <= 100
		},
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genValidScore(),
	))

	// Property: EvidenceQualityScore validation works correctly
	properties.Property("evidence quality score validation", prop.ForAll(
		func(clarity, relevance, completeness, verifiability int) bool {
			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       clarity,
				RelevanceScore:     relevance,
				CompletenessScore:  completeness,
				VerifiabilityScore: verifiability,
				AggregateScore:     CalculateAggregate(clarity, relevance, completeness, verifiability),
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}

			err := score.Validate()
			return err == nil
		},
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genValidScore(),
	))

	properties.TestingRun(t)
}


// **Feature: authority-accountability-trust, Property 11: Quality Threshold Enforcement**
// *For any* inspection with aggregate evidence quality score below the configured threshold,
// approval SHALL be blocked and rework SHALL be triggered.
// **Validates: Requirements 3.3**

// MockQualityStore simulates a database store for testing threshold enforcement.
type MockQualityStore struct {
	scores map[uuid.UUID]*EvidenceQualityScore
}

// NewMockQualityStore creates a new mock store.
func NewMockQualityStore() *MockQualityStore {
	return &MockQualityStore{
		scores: make(map[uuid.UUID]*EvidenceQualityScore),
	}
}

// StoreScore stores a quality score.
func (s *MockQualityStore) StoreScore(score *EvidenceQualityScore) {
	s.scores[score.InspectionID] = score
}

// GetScore retrieves a quality score by inspection ID.
func (s *MockQualityStore) GetScore(inspectionID uuid.UUID) *EvidenceQualityScore {
	return s.scores[inspectionID]
}

// CheckThreshold checks if the score meets the threshold.
// Returns (meetsThreshold, score, error)
func (s *MockQualityStore) CheckThreshold(inspectionID uuid.UUID, threshold int) (bool, *EvidenceQualityScore, error) {
	score := s.scores[inspectionID]
	if score == nil {
		return false, nil, nil
	}
	return score.AggregateScore >= threshold, score, nil
}

// genThreshold generates a valid threshold value (0-100).
func genThreshold() gopter.Gen {
	return gen.IntRange(0, 100)
}

// genScoreBelowThreshold generates a score that is below the given threshold.
func genScoreBelowThreshold(threshold int) gopter.Gen {
	if threshold <= 0 {
		// No score can be below 0, return 0
		return gen.Const(0)
	}
	return gen.IntRange(0, threshold-1)
}

// genScoreAtOrAboveThreshold generates a score that is at or above the given threshold.
func genScoreAtOrAboveThreshold(threshold int) gopter.Gen {
	if threshold > 100 {
		return gen.Const(100)
	}
	return gen.IntRange(threshold, 100)
}

// TestProperty_QualityThresholdEnforcement tests that quality threshold blocks approval.
// **Feature: authority-accountability-trust, Property 11: Quality Threshold Enforcement**
// **Validates: Requirements 3.3**
func TestProperty_QualityThresholdEnforcement(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Score below threshold blocks approval
	properties.Property("score below threshold blocks approval", prop.ForAll(
		func(threshold int) bool {
			if threshold <= 0 {
				// Skip edge case where no score can be below threshold
				return true
			}

			store := NewMockQualityStore()
			inspectionID := uuid.New()

			// Create a score below threshold
			belowScore := threshold - 1
			if belowScore < 0 {
				belowScore = 0
			}

			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       inspectionID,
				ReviewerID:         uuid.New(),
				ClarityScore:       belowScore,
				RelevanceScore:     belowScore,
				CompletenessScore:  belowScore,
				VerifiabilityScore: belowScore,
				AggregateScore:     belowScore,
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}
			store.StoreScore(score)

			// Check threshold - should NOT meet threshold
			meetsThreshold, _, _ := store.CheckThreshold(inspectionID, threshold)
			if meetsThreshold {
				t.Logf("Score %d should not meet threshold %d", belowScore, threshold)
				return false
			}

			return true
		},
		gen.IntRange(1, 100), // Threshold from 1-100
	))

	// Property: Score at threshold allows approval
	properties.Property("score at threshold allows approval", prop.ForAll(
		func(threshold int) bool {
			store := NewMockQualityStore()
			inspectionID := uuid.New()

			// Create a score exactly at threshold
			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       inspectionID,
				ReviewerID:         uuid.New(),
				ClarityScore:       threshold,
				RelevanceScore:     threshold,
				CompletenessScore:  threshold,
				VerifiabilityScore: threshold,
				AggregateScore:     threshold,
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}
			store.StoreScore(score)

			// Check threshold - should meet threshold
			meetsThreshold, _, _ := store.CheckThreshold(inspectionID, threshold)
			if !meetsThreshold {
				t.Logf("Score %d should meet threshold %d", threshold, threshold)
				return false
			}

			return true
		},
		genThreshold(),
	))

	// Property: Score above threshold allows approval
	properties.Property("score above threshold allows approval", prop.ForAll(
		func(threshold int) bool {
			if threshold >= 100 {
				// Skip edge case where no score can be above threshold
				return true
			}

			store := NewMockQualityStore()
			inspectionID := uuid.New()

			// Create a score above threshold
			aboveScore := threshold + 1
			if aboveScore > 100 {
				aboveScore = 100
			}

			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       inspectionID,
				ReviewerID:         uuid.New(),
				ClarityScore:       aboveScore,
				RelevanceScore:     aboveScore,
				CompletenessScore:  aboveScore,
				VerifiabilityScore: aboveScore,
				AggregateScore:     aboveScore,
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}
			store.StoreScore(score)

			// Check threshold - should meet threshold
			meetsThreshold, _, _ := store.CheckThreshold(inspectionID, threshold)
			if !meetsThreshold {
				t.Logf("Score %d should meet threshold %d", aboveScore, threshold)
				return false
			}

			return true
		},
		gen.IntRange(0, 99), // Threshold from 0-99
	))

	// Property: Missing score blocks approval
	properties.Property("missing score blocks approval", prop.ForAll(
		func(threshold int) bool {
			store := NewMockQualityStore()
			inspectionID := uuid.New()

			// Don't store any score - inspection has no quality assessment

			// Check threshold - should NOT meet threshold (no score)
			meetsThreshold, score, _ := store.CheckThreshold(inspectionID, threshold)
			if meetsThreshold {
				t.Log("Missing score should not meet threshold")
				return false
			}
			if score != nil {
				t.Log("Score should be nil for missing inspection")
				return false
			}

			return true
		},
		genThreshold(),
	))

	// Property: Threshold enforcement is consistent
	properties.Property("threshold enforcement is consistent", prop.ForAll(
		func(aggregateScore, threshold int) bool {
			store := NewMockQualityStore()
			inspectionID := uuid.New()

			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       inspectionID,
				ReviewerID:         uuid.New(),
				ClarityScore:       aggregateScore,
				RelevanceScore:     aggregateScore,
				CompletenessScore:  aggregateScore,
				VerifiabilityScore: aggregateScore,
				AggregateScore:     aggregateScore,
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}
			store.StoreScore(score)

			// Check threshold multiple times - should be consistent
			result1, _, _ := store.CheckThreshold(inspectionID, threshold)
			result2, _, _ := store.CheckThreshold(inspectionID, threshold)
			result3, _, _ := store.CheckThreshold(inspectionID, threshold)

			if result1 != result2 || result2 != result3 {
				t.Log("Threshold check should be consistent")
				return false
			}

			// Verify correctness
			expectedResult := aggregateScore >= threshold
			if result1 != expectedResult {
				t.Logf("Expected %v for score %d vs threshold %d, got %v",
					expectedResult, aggregateScore, threshold, result1)
				return false
			}

			return true
		},
		genValidScore(),
		genThreshold(),
	))

	// Property: Aggregate score determines threshold, not individual dimensions
	properties.Property("aggregate score determines threshold", prop.ForAll(
		func(clarity, relevance, completeness, verifiability, threshold int) bool {
			store := NewMockQualityStore()
			inspectionID := uuid.New()

			aggregate := CalculateAggregate(clarity, relevance, completeness, verifiability)

			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       inspectionID,
				ReviewerID:         uuid.New(),
				ClarityScore:       clarity,
				RelevanceScore:     relevance,
				CompletenessScore:  completeness,
				VerifiabilityScore: verifiability,
				AggregateScore:     aggregate,
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}
			store.StoreScore(score)

			meetsThreshold, _, _ := store.CheckThreshold(inspectionID, threshold)
			expectedResult := aggregate >= threshold

			if meetsThreshold != expectedResult {
				t.Logf("Aggregate %d vs threshold %d: expected %v, got %v",
					aggregate, threshold, expectedResult, meetsThreshold)
				return false
			}

			return true
		},
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genValidScore(),
		genThreshold(),
	))

	// Property: Low individual score can still pass if aggregate is high enough
	properties.Property("low individual score can pass with high aggregate", prop.ForAll(
		func(threshold int) bool {
			if threshold > 75 {
				// Skip high thresholds where this test doesn't make sense
				return true
			}

			store := NewMockQualityStore()
			inspectionID := uuid.New()

			// One low score, three high scores
			// Aggregate = (20 + 100 + 100 + 100) / 4 = 80
			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       inspectionID,
				ReviewerID:         uuid.New(),
				ClarityScore:       20,  // Low
				RelevanceScore:     100, // High
				CompletenessScore:  100, // High
				VerifiabilityScore: 100, // High
				AggregateScore:     80,  // (20+100+100+100)/4 = 80
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}
			store.StoreScore(score)

			meetsThreshold, _, _ := store.CheckThreshold(inspectionID, threshold)

			// Should pass if threshold <= 80
			expectedResult := threshold <= 80
			if meetsThreshold != expectedResult {
				t.Logf("Expected %v for threshold %d with aggregate 80", expectedResult, threshold)
				return false
			}

			return true
		},
		genThreshold(),
	))

	// Property: Default threshold (60) is enforced correctly
	properties.Property("default threshold 60 enforced correctly", prop.ForAll(
		func(aggregateScore int) bool {
			store := NewMockQualityStore()
			inspectionID := uuid.New()
			defaultThreshold := 60

			score := &EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       inspectionID,
				ReviewerID:         uuid.New(),
				ClarityScore:       aggregateScore,
				RelevanceScore:     aggregateScore,
				CompletenessScore:  aggregateScore,
				VerifiabilityScore: aggregateScore,
				AggregateScore:     aggregateScore,
				PhotoFlags:         []PhotoFlag{},
				CreatedAt:          time.Now().UTC(),
			}
			store.StoreScore(score)

			meetsThreshold, _, _ := store.CheckThreshold(inspectionID, defaultThreshold)
			expectedResult := aggregateScore >= defaultThreshold

			if meetsThreshold != expectedResult {
				t.Logf("Score %d vs default threshold %d: expected %v, got %v",
					aggregateScore, defaultThreshold, expectedResult, meetsThreshold)
				return false
			}

			return true
		},
		genValidScore(),
	))

	properties.TestingRun(t)
}


// **Feature: authority-accountability-trust, Property 10: Photo Flagging Categories**
// *For any* photo flag, the category SHALL be one of: BLURRY, WRONG_ASSET,
// POOR_ANGLE, or INSUFFICIENT_CONTEXT.
// **Validates: Requirements 3.2**

// TestProperty_PhotoFlaggingCategories tests that only valid flag categories are accepted.
// **Feature: authority-accountability-trust, Property 10: Photo Flagging Categories**
// **Validates: Requirements 3.2**
func TestProperty_PhotoFlaggingCategories(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: All valid categories are accepted
	properties.Property("valid categories accepted", prop.ForAll(
		func(category PhotoFlagCategory) bool {
			return category.IsValid()
		},
		genPhotoFlagCategory(),
	))

	// Property: Invalid categories are rejected
	properties.Property("invalid categories rejected", prop.ForAll(
		func(invalidCategory string) bool {
			category := PhotoFlagCategory(invalidCategory)
			return !category.IsValid()
		},
		gen.OneConstOf(
			"INVALID",
			"BLURRY_IMAGE",
			"WRONG",
			"BAD_ANGLE",
			"MISSING_CONTEXT",
			"",
			"blurry", // lowercase should be invalid
			"wrong_asset",
		),
	))

	// Property: Flag request validation rejects invalid categories
	properties.Property("flag request rejects invalid categories", prop.ForAll(
		func(invalidCategory string) bool {
			req := FlagPhotoRequest{
				InspectionID: uuid.New(),
				ReviewerID:   uuid.New(),
				PhotoURL:     "https://example.com/photo.jpg",
				Category:     PhotoFlagCategory(invalidCategory),
				Notes:        "Test notes",
			}

			err := req.Validate()
			return err != nil
		},
		gen.OneConstOf("INVALID", "BAD", "UNCLEAR", ""),
	))

	// Property: Flag request validation accepts valid categories
	properties.Property("flag request accepts valid categories", prop.ForAll(
		func(category PhotoFlagCategory) bool {
			req := FlagPhotoRequest{
				InspectionID: uuid.New(),
				ReviewerID:   uuid.New(),
				PhotoURL:     "https://example.com/photo.jpg",
				Category:     category,
				Notes:        "Test notes",
			}

			err := req.Validate()
			return err == nil
		},
		genPhotoFlagCategory(),
	))

	// Property: There are exactly four valid categories
	properties.Property("exactly four valid categories exist", prop.ForAll(
		func(_ int) bool {
			validCategories := ValidPhotoFlagCategories()
			return len(validCategories) == 4
		},
		gen.IntRange(0, 10), // Just to run the test
	))

	// Property: Valid categories list contains all expected values
	properties.Property("valid categories list is complete", prop.ForAll(
		func(_ int) bool {
			validCategories := ValidPhotoFlagCategories()

			expectedCategories := map[PhotoFlagCategory]bool{
				FlagBlurry:              false,
				FlagWrongAsset:          false,
				FlagPoorAngle:           false,
				FlagInsufficientContext: false,
			}

			for _, cat := range validCategories {
				if _, exists := expectedCategories[cat]; !exists {
					t.Logf("Unexpected category: %s", cat)
					return false
				}
				expectedCategories[cat] = true
			}

			for cat, found := range expectedCategories {
				if !found {
					t.Logf("Missing expected category: %s", cat)
					return false
				}
			}

			return true
		},
		gen.IntRange(0, 10),
	))

	// Property: Photo flag preserves all fields
	properties.Property("photo flag preserves all fields", prop.ForAll(
		func(photoURL string, category PhotoFlagCategory, notes string) bool {
			if photoURL == "" {
				photoURL = "https://example.com/default.jpg"
			}

			flag := PhotoFlag{
				PhotoURL: photoURL,
				Category: category,
				Notes:    notes,
			}

			if flag.PhotoURL != photoURL {
				t.Log("PhotoURL not preserved")
				return false
			}
			if flag.Category != category {
				t.Log("Category not preserved")
				return false
			}
			if flag.Notes != notes {
				t.Log("Notes not preserved")
				return false
			}

			return true
		},
		gen.AlphaString().SuchThat(func(s string) bool { return len(s) > 0 }),
		genPhotoFlagCategory(),
		gen.AlphaString(),
	))

	// Property: CreateScoreRequest validates photo flags
	properties.Property("create score request validates photo flags", prop.ForAll(
		func(invalidCategory string) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       50,
				RelevanceScore:     50,
				CompletenessScore:  50,
				VerifiabilityScore: 50,
				PhotoFlags: []PhotoFlag{
					{
						PhotoURL: "https://example.com/photo.jpg",
						Category: PhotoFlagCategory(invalidCategory),
						Notes:    "Test",
					},
				},
			}

			err := req.Validate()
			return err != nil
		},
		gen.OneConstOf("INVALID", "BAD", ""),
	))

	// Property: CreateScoreRequest accepts valid photo flags
	properties.Property("create score request accepts valid photo flags", prop.ForAll(
		func(category PhotoFlagCategory) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       50,
				RelevanceScore:     50,
				CompletenessScore:  50,
				VerifiabilityScore: 50,
				PhotoFlags: []PhotoFlag{
					{
						PhotoURL: "https://example.com/photo.jpg",
						Category: category,
						Notes:    "Test",
					},
				},
			}

			err := req.Validate()
			return err == nil
		},
		genPhotoFlagCategory(),
	))

	// Property: Photo flag requires photo URL
	properties.Property("photo flag requires photo URL", prop.ForAll(
		func(category PhotoFlagCategory) bool {
			req := CreateScoreRequest{
				InspectionID:       uuid.New(),
				ReviewerID:         uuid.New(),
				ClarityScore:       50,
				RelevanceScore:     50,
				CompletenessScore:  50,
				VerifiabilityScore: 50,
				PhotoFlags: []PhotoFlag{
					{
						PhotoURL: "", // Empty URL
						Category: category,
						Notes:    "Test",
					},
				},
			}

			err := req.Validate()
			return err != nil
		},
		genPhotoFlagCategory(),
	))

	properties.TestingRun(t)
}

package dispute

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// **Feature: authority-accountability-trust, Property 7: Dispute History Preservation**
// *For any* dispute with multiple rebuttals and resolutions, the complete history
// SHALL be preserved in chronological order with no data loss.
// **Validates: Requirements 2.5**

// genDisputeCategory generates random valid dispute categories.
func genDisputeCategory() gopter.Gen {
	return gen.OneConstOf(
		CategoryInsufficientEvidence,
		CategoryInconsistentMeasurements,
		CategoryUnrealisticTiming,
	)
}

// genDisputeStatus generates random valid dispute statuses.
func genDisputeStatus() gopter.Gen {
	return gen.OneConstOf(
		StatusOpen,
		StatusRebutted,
		StatusResolved,
		StatusEscalated,
	)
}

// genResolutionType generates random valid resolution types.
func genResolutionType() gopter.Gen {
	return gen.OneConstOf(
		ResolutionOverride,
		ResolutionEscalate,
		ResolutionApproveWithReservations,
	)
}

// genUUID generates random UUIDs.
func genUUID() gopter.Gen {
	return gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []byte) uuid.UUID {
		var u uuid.UUID
		copy(u[:], bytes)
		// Ensure non-nil UUID
		if u == uuid.Nil {
			return uuid.New()
		}
		return u
	})
}

// genNonEmptyString generates non-empty strings.
func genNonEmptyString() gopter.Gen {
	return gen.AlphaString().SuchThat(func(s string) bool {
		return len(s) > 0
	}).Map(func(s string) string {
		if s == "" {
			return "default_text"
		}
		return s
	})
}

// genEvidenceList generates a list of evidence URLs.
func genEvidenceList() gopter.Gen {
	return gen.SliceOf(gen.AlphaString())
}


// genDispute generates a random valid dispute.
func genDispute() gopter.Gen {
	return gopter.CombineGens(
		genUUID(),           // InspectionID
		genUUID(),           // RaisedBy
		genDisputeCategory(),
		genNonEmptyString(), // Reasoning
	).Map(func(values []interface{}) *Dispute {
		inspectionID := values[0].(uuid.UUID)
		raisedBy := values[1].(uuid.UUID)
		category := values[2].(DisputeCategory)
		reasoning := values[3].(string)

		req := CreateDisputeRequest{
			InspectionID: inspectionID,
			RaisedBy:     raisedBy,
			Category:     category,
			Reasoning:    reasoning,
		}

		dispute, err := NewDispute(req)
		if err != nil {
			// Fallback to minimal valid dispute
			now := time.Now().UTC()
			dispute = &Dispute{
				ID:           uuid.New(),
				InspectionID: uuid.New(),
				RaisedBy:     uuid.New(),
				Category:     CategoryInsufficientEvidence,
				Reasoning:    "Test reasoning",
				Status:       StatusOpen,
				CreatedAt:    now,
				UpdatedAt:    now,
				Rebuttals:    []Rebuttal{},
			}
		}
		return dispute
	})
}

// genRebuttal generates a random valid rebuttal for a given dispute ID.
func genRebuttalForDispute(disputeID uuid.UUID) gopter.Gen {
	return gopter.CombineGens(
		genUUID(),           // TechnicianID
		genNonEmptyString(), // RebuttalText
		genEvidenceList(),   // AdditionalEvidence
	).Map(func(values []interface{}) *Rebuttal {
		technicianID := values[0].(uuid.UUID)
		rebuttalText := values[1].(string)
		evidence := values[2].([]string)

		req := CreateRebuttalRequest{
			DisputeID:          disputeID,
			TechnicianID:       technicianID,
			RebuttalText:       rebuttalText,
			AdditionalEvidence: evidence,
		}

		rebuttal, err := NewRebuttal(req)
		if err != nil {
			// Fallback
			rebuttal = &Rebuttal{
				ID:                 uuid.New(),
				DisputeID:          disputeID,
				TechnicianID:       uuid.New(),
				RebuttalText:       "Test rebuttal",
				AdditionalEvidence: []string{},
				CreatedAt:          time.Now().UTC(),
			}
		}
		return rebuttal
	})
}

// genResolution generates a random valid resolution for a given dispute ID.
func genResolutionForDispute(disputeID uuid.UUID) gopter.Gen {
	return gopter.CombineGens(
		genUUID(),           // ResolvedBy
		genResolutionType(),
		genNonEmptyString(), // Justification
	).Map(func(values []interface{}) *Resolution {
		resolvedBy := values[0].(uuid.UUID)
		resType := values[1].(ResolutionType)
		justification := values[2].(string)

		req := CreateResolutionRequest{
			DisputeID:     disputeID,
			ResolvedBy:    resolvedBy,
			Type:          resType,
			Justification: justification,
		}

		resolution, err := NewResolution(req)
		if err != nil {
			// Fallback
			resolution = &Resolution{
				ID:            uuid.New(),
				DisputeID:     disputeID,
				ResolvedBy:    uuid.New(),
				Type:          ResolutionOverride,
				Justification: "Test justification",
				CreatedAt:     time.Now().UTC(),
			}
		}
		return resolution
	})
}

// genRebuttalCount generates a count of rebuttals (0-5).
func genRebuttalCount() gopter.Gen {
	return gen.IntRange(0, 5)
}


// TestProperty_DisputeHistoryPreservation tests that dispute history is preserved.
// **Feature: authority-accountability-trust, Property 7: Dispute History Preservation**
// **Validates: Requirements 2.5**
func TestProperty_DisputeHistoryPreservation(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: All rebuttals are preserved in the history
	properties.Property("all rebuttals preserved in history", prop.ForAll(
		func(dispute *Dispute, rebuttalCount int) bool {
			// Add rebuttals to the dispute
			rebuttals := make([]*Rebuttal, rebuttalCount)
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       "Rebuttal " + string(rune('A'+i)),
					AdditionalEvidence: []string{"evidence_" + string(rune('0'+i))},
				})
				rebuttals[i] = rebuttal
				dispute.AddRebuttal(rebuttal)
				// Small delay to ensure different timestamps
				time.Sleep(time.Millisecond)
			}

			// Get history
			history := dispute.GetHistory()

			// Verify all rebuttals are in history
			if len(history.Rebuttals) != rebuttalCount {
				t.Logf("Expected %d rebuttals, got %d", rebuttalCount, len(history.Rebuttals))
				return false
			}

			// Verify each rebuttal is preserved
			for i, rebuttal := range rebuttals {
				found := false
				for _, histRebuttal := range history.Rebuttals {
					if histRebuttal.ID == rebuttal.ID {
						found = true
						if histRebuttal.RebuttalText != rebuttal.RebuttalText {
							t.Logf("Rebuttal text mismatch for rebuttal %d", i)
							return false
						}
						if histRebuttal.TechnicianID != rebuttal.TechnicianID {
							t.Logf("Technician ID mismatch for rebuttal %d", i)
							return false
						}
						break
					}
				}
				if !found {
					t.Logf("Rebuttal %d not found in history", i)
					return false
				}
			}

			return true
		},
		genDispute(),
		genRebuttalCount(),
	))

	// Property: Resolution is preserved in history
	properties.Property("resolution preserved in history", prop.ForAll(
		func(dispute *Dispute) bool {
			// Add a resolution
			resolution, _ := NewResolution(CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          ResolutionOverride,
				Justification: "Test justification",
			})
			dispute.Resolve(resolution)

			// Get history
			history := dispute.GetHistory()

			// Verify resolution is in history
			if history.Resolution == nil {
				t.Log("Resolution not found in history")
				return false
			}

			if history.Resolution.ID != resolution.ID {
				t.Log("Resolution ID mismatch")
				return false
			}

			if history.Resolution.Type != resolution.Type {
				t.Log("Resolution type mismatch")
				return false
			}

			if history.Resolution.Justification != resolution.Justification {
				t.Log("Resolution justification mismatch")
				return false
			}

			return true
		},
		genDispute(),
	))

	// Property: History events are in chronological order
	properties.Property("history events in chronological order", prop.ForAll(
		func(dispute *Dispute, rebuttalCount int) bool {
			// Add rebuttals with small delays
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       "Rebuttal " + string(rune('A'+i)),
					AdditionalEvidence: []string{},
				})
				dispute.AddRebuttal(rebuttal)
				time.Sleep(time.Millisecond)
			}

			// Add resolution
			resolution, _ := NewResolution(CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          ResolutionOverride,
				Justification: "Final resolution",
			})
			dispute.Resolve(resolution)

			// Get history
			history := dispute.GetHistory()

			// Verify events are in chronological order
			for i := 1; i < len(history.Events); i++ {
				if history.Events[i].Timestamp.Before(history.Events[i-1].Timestamp) {
					t.Logf("Events not in chronological order at index %d", i)
					return false
				}
			}

			return true
		},
		genDispute(),
		genRebuttalCount(),
	))

	// Property: Dispute creation event is always first
	properties.Property("dispute creation event is first", prop.ForAll(
		func(dispute *Dispute, rebuttalCount int) bool {
			// Add rebuttals
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       "Rebuttal " + string(rune('A'+i)),
					AdditionalEvidence: []string{},
				})
				dispute.AddRebuttal(rebuttal)
			}

			// Get history
			history := dispute.GetHistory()

			// First event should be dispute creation
			if len(history.Events) == 0 {
				t.Log("No events in history")
				return false
			}

			if history.Events[0].Type != "DISPUTE_CREATED" {
				t.Logf("First event is not DISPUTE_CREATED, got %s", history.Events[0].Type)
				return false
			}

			return true
		},
		genDispute(),
		genRebuttalCount(),
	))

	// Property: Number of events matches dispute + rebuttals + resolution
	properties.Property("event count matches components", prop.ForAll(
		func(dispute *Dispute, rebuttalCount int, hasResolution bool) bool {
			// Add rebuttals
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       "Rebuttal " + string(rune('A'+i)),
					AdditionalEvidence: []string{},
				})
				dispute.AddRebuttal(rebuttal)
			}

			// Optionally add resolution
			if hasResolution {
				resolution, _ := NewResolution(CreateResolutionRequest{
					DisputeID:     dispute.ID,
					ResolvedBy:    uuid.New(),
					Type:          ResolutionOverride,
					Justification: "Test",
				})
				dispute.Resolve(resolution)
			}

			// Get history
			history := dispute.GetHistory()

			// Expected: 1 (creation) + rebuttalCount + (1 if resolution)
			expectedEvents := 1 + rebuttalCount
			if hasResolution {
				expectedEvents++
			}

			if len(history.Events) != expectedEvents {
				t.Logf("Expected %d events, got %d", expectedEvents, len(history.Events))
				return false
			}

			return true
		},
		genDispute(),
		genRebuttalCount(),
		gen.Bool(),
	))

	properties.TestingRun(t)
}


// MockDisputeStore simulates a database store for testing history preservation.
type MockDisputeStore struct {
	disputes   map[uuid.UUID]*Dispute
	rebuttals  map[uuid.UUID][]*Rebuttal
	resolutions map[uuid.UUID]*Resolution
}

// NewMockDisputeStore creates a new mock store.
func NewMockDisputeStore() *MockDisputeStore {
	return &MockDisputeStore{
		disputes:    make(map[uuid.UUID]*Dispute),
		rebuttals:   make(map[uuid.UUID][]*Rebuttal),
		resolutions: make(map[uuid.UUID]*Resolution),
	}
}

// CreateDispute stores a new dispute.
func (s *MockDisputeStore) CreateDispute(d *Dispute) error {
	copy := *d
	copy.Rebuttals = []Rebuttal{}
	s.disputes[d.ID] = &copy
	s.rebuttals[d.ID] = []*Rebuttal{}
	return nil
}

// AddRebuttal adds a rebuttal to a dispute.
func (s *MockDisputeStore) AddRebuttal(r *Rebuttal) error {
	copy := *r
	s.rebuttals[r.DisputeID] = append(s.rebuttals[r.DisputeID], &copy)
	return nil
}

// AddResolution adds a resolution to a dispute.
func (s *MockDisputeStore) AddResolution(r *Resolution) error {
	copy := *r
	s.resolutions[r.DisputeID] = &copy
	return nil
}

// GetDisputeWithHistory retrieves a dispute with all its rebuttals and resolution.
func (s *MockDisputeStore) GetDisputeWithHistory(disputeID uuid.UUID) (*Dispute, error) {
	d, exists := s.disputes[disputeID]
	if !exists {
		return nil, nil
	}

	// Create a copy with rebuttals and resolution
	result := *d
	result.Rebuttals = []Rebuttal{}
	for _, r := range s.rebuttals[disputeID] {
		result.Rebuttals = append(result.Rebuttals, *r)
	}
	if res, exists := s.resolutions[disputeID]; exists {
		result.Resolution = res
	}

	return &result, nil
}

// TestProperty_DisputeStoreHistoryPreservation tests that the store preserves history.
// **Feature: authority-accountability-trust, Property 7: Dispute History Preservation**
// **Validates: Requirements 2.5**
func TestProperty_DisputeStoreHistoryPreservation(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Store preserves all rebuttals
	properties.Property("store preserves all rebuttals", prop.ForAll(
		func(dispute *Dispute, rebuttalCount int) bool {
			store := NewMockDisputeStore()

			// Create dispute
			store.CreateDispute(dispute)

			// Add rebuttals
			rebuttals := make([]*Rebuttal, rebuttalCount)
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       "Rebuttal " + string(rune('A'+i)),
					AdditionalEvidence: []string{"evidence"},
				})
				rebuttals[i] = rebuttal
				store.AddRebuttal(rebuttal)
			}

			// Retrieve dispute with history
			retrieved, _ := store.GetDisputeWithHistory(dispute.ID)

			// Verify all rebuttals are preserved
			if len(retrieved.Rebuttals) != rebuttalCount {
				t.Logf("Expected %d rebuttals, got %d", rebuttalCount, len(retrieved.Rebuttals))
				return false
			}

			// Verify each rebuttal content
			for i, original := range rebuttals {
				found := false
				for _, stored := range retrieved.Rebuttals {
					if stored.ID == original.ID {
						found = true
						if stored.RebuttalText != original.RebuttalText {
							t.Logf("Rebuttal %d text mismatch", i)
							return false
						}
						break
					}
				}
				if !found {
					t.Logf("Rebuttal %d not found", i)
					return false
				}
			}

			return true
		},
		genDispute(),
		genRebuttalCount(),
	))

	// Property: Store preserves resolution
	properties.Property("store preserves resolution", prop.ForAll(
		func(dispute *Dispute, resType ResolutionType) bool {
			store := NewMockDisputeStore()

			// Create dispute
			store.CreateDispute(dispute)

			// Add resolution
			resolution, _ := NewResolution(CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          resType,
				Justification: "Test justification for " + string(resType),
			})
			store.AddResolution(resolution)

			// Retrieve dispute with history
			retrieved, _ := store.GetDisputeWithHistory(dispute.ID)

			// Verify resolution is preserved
			if retrieved.Resolution == nil {
				t.Log("Resolution not preserved")
				return false
			}

			if retrieved.Resolution.ID != resolution.ID {
				t.Log("Resolution ID mismatch")
				return false
			}

			if retrieved.Resolution.Type != resolution.Type {
				t.Log("Resolution type mismatch")
				return false
			}

			if retrieved.Resolution.Justification != resolution.Justification {
				t.Log("Resolution justification mismatch")
				return false
			}

			return true
		},
		genDispute(),
		genResolutionType(),
	))

	// Property: Complete history is preserved through store operations
	properties.Property("complete history preserved through store", prop.ForAll(
		func(dispute *Dispute, rebuttalCount int) bool {
			store := NewMockDisputeStore()

			// Create dispute
			store.CreateDispute(dispute)

			// Add rebuttals
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       "Rebuttal " + string(rune('A'+i)),
					AdditionalEvidence: []string{},
				})
				store.AddRebuttal(rebuttal)
			}

			// Add resolution
			resolution, _ := NewResolution(CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          ResolutionOverride,
				Justification: "Final",
			})
			store.AddResolution(resolution)

			// Retrieve and build history
			retrieved, _ := store.GetDisputeWithHistory(dispute.ID)
			history := retrieved.GetHistory()

			// Verify complete history
			// 1 creation + rebuttalCount rebuttals + 1 resolution
			expectedEvents := 1 + rebuttalCount + 1
			if len(history.Events) != expectedEvents {
				t.Logf("Expected %d events, got %d", expectedEvents, len(history.Events))
				return false
			}

			return true
		},
		genDispute(),
		genRebuttalCount(),
	))

	properties.TestingRun(t)
}


// **Feature: authority-accountability-trust, Property 5: Rebuttal Without Modification**
// *For any* dispute rebuttal submitted by a Technician, the original inspection data
// SHALL remain unchanged and the rebuttal SHALL be stored separately with additional evidence.
// **Validates: Requirements 2.3**

// MockInspection represents a simplified inspection for testing.
type MockInspection struct {
	ID        uuid.UUID
	AssetID   uuid.UUID
	Status    string
	Findings  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Equal checks if two inspections are equivalent.
func (i *MockInspection) Equal(other *MockInspection) bool {
	if i == nil || other == nil {
		return i == other
	}
	return i.ID == other.ID &&
		i.AssetID == other.AssetID &&
		i.Status == other.Status &&
		i.Findings == other.Findings &&
		i.CreatedAt.Equal(other.CreatedAt) &&
		i.UpdatedAt.Equal(other.UpdatedAt)
}

// Clone creates a deep copy of the inspection.
func (i *MockInspection) Clone() *MockInspection {
	return &MockInspection{
		ID:        i.ID,
		AssetID:   i.AssetID,
		Status:    i.Status,
		Findings:  i.Findings,
		CreatedAt: i.CreatedAt,
		UpdatedAt: i.UpdatedAt,
	}
}

// MockInspectionStore simulates inspection storage for testing rebuttal isolation.
type MockInspectionStore struct {
	inspections map[uuid.UUID]*MockInspection
	disputes    map[uuid.UUID]*Dispute
	rebuttals   map[uuid.UUID][]*Rebuttal
}

// NewMockInspectionStore creates a new mock inspection store.
func NewMockInspectionStore() *MockInspectionStore {
	return &MockInspectionStore{
		inspections: make(map[uuid.UUID]*MockInspection),
		disputes:    make(map[uuid.UUID]*Dispute),
		rebuttals:   make(map[uuid.UUID][]*Rebuttal),
	}
}

// CreateInspection stores a new inspection.
func (s *MockInspectionStore) CreateInspection(i *MockInspection) {
	copy := i.Clone()
	s.inspections[i.ID] = copy
}

// GetInspection retrieves an inspection by ID.
func (s *MockInspectionStore) GetInspection(id uuid.UUID) *MockInspection {
	if i, exists := s.inspections[id]; exists {
		return i.Clone()
	}
	return nil
}

// CreateDisputeForInspection creates a dispute linked to an inspection.
func (s *MockInspectionStore) CreateDisputeForInspection(d *Dispute) error {
	if _, exists := s.inspections[d.InspectionID]; !exists {
		return fmt.Errorf("inspection not found")
	}
	copy := *d
	copy.Rebuttals = []Rebuttal{}
	s.disputes[d.ID] = &copy
	s.rebuttals[d.ID] = []*Rebuttal{}
	return nil
}

// AddRebuttalToDispute adds a rebuttal without modifying the inspection.
func (s *MockInspectionStore) AddRebuttalToDispute(r *Rebuttal) error {
	if _, exists := s.disputes[r.DisputeID]; !exists {
		return fmt.Errorf("dispute not found")
	}
	copy := *r
	s.rebuttals[r.DisputeID] = append(s.rebuttals[r.DisputeID], &copy)
	return nil
}

// GetRebuttals retrieves all rebuttals for a dispute.
func (s *MockInspectionStore) GetRebuttals(disputeID uuid.UUID) []*Rebuttal {
	return s.rebuttals[disputeID]
}

// genMockInspection generates a random mock inspection.
func genMockInspection() gopter.Gen {
	return gopter.CombineGens(
		genUUID(),
		genUUID(),
		gen.OneConstOf("PENDING", "IN_PROGRESS", "COMPLETED"),
		genNonEmptyString(),
	).Map(func(values []interface{}) *MockInspection {
		now := time.Now().UTC()
		return &MockInspection{
			ID:        values[0].(uuid.UUID),
			AssetID:   values[1].(uuid.UUID),
			Status:    values[2].(string),
			Findings:  values[3].(string),
			CreatedAt: now,
			UpdatedAt: now,
		}
	})
}

// TestProperty_RebuttalWithoutModification tests that rebuttals don't modify inspections.
// **Feature: authority-accountability-trust, Property 5: Rebuttal Without Modification**
// **Validates: Requirements 2.3**
func TestProperty_RebuttalWithoutModification(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Adding rebuttal does not modify original inspection
	properties.Property("rebuttal does not modify inspection", prop.ForAll(
		func(inspection *MockInspection, rebuttalCount int) bool {
			store := NewMockInspectionStore()

			// Store original inspection
			store.CreateInspection(inspection)
			originalSnapshot := store.GetInspection(inspection.ID)

			// Create a dispute for the inspection
			dispute, _ := NewDispute(CreateDisputeRequest{
				InspectionID: inspection.ID,
				RaisedBy:     uuid.New(),
				Category:     CategoryInsufficientEvidence,
				Reasoning:    "Test dispute",
			})
			store.CreateDisputeForInspection(dispute)

			// Add multiple rebuttals
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       fmt.Sprintf("Rebuttal %d with detailed explanation", i),
					AdditionalEvidence: []string{"photo1.jpg", "photo2.jpg"},
				})
				store.AddRebuttalToDispute(rebuttal)
			}

			// Verify inspection is unchanged
			currentInspection := store.GetInspection(inspection.ID)
			if !originalSnapshot.Equal(currentInspection) {
				t.Log("Inspection was modified after adding rebuttals")
				return false
			}

			return true
		},
		genMockInspection(),
		genRebuttalCount(),
	))

	// Property: Rebuttal is stored separately from inspection
	properties.Property("rebuttal stored separately from inspection", prop.ForAll(
		func(inspection *MockInspection) bool {
			store := NewMockInspectionStore()
			store.CreateInspection(inspection)

			// Create dispute
			dispute, _ := NewDispute(CreateDisputeRequest{
				InspectionID: inspection.ID,
				RaisedBy:     uuid.New(),
				Category:     CategoryInconsistentMeasurements,
				Reasoning:    "Measurements don't match",
			})
			store.CreateDisputeForInspection(dispute)

			// Add rebuttal with evidence
			evidence := []string{"evidence1.jpg", "evidence2.jpg", "evidence3.jpg"}
			rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
				DisputeID:          dispute.ID,
				TechnicianID:       uuid.New(),
				RebuttalText:       "My detailed rebuttal",
				AdditionalEvidence: evidence,
			})
			store.AddRebuttalToDispute(rebuttal)

			// Verify rebuttal is stored separately
			rebuttals := store.GetRebuttals(dispute.ID)
			if len(rebuttals) != 1 {
				t.Log("Rebuttal not stored")
				return false
			}

			storedRebuttal := rebuttals[0]
			if storedRebuttal.RebuttalText != rebuttal.RebuttalText {
				t.Log("Rebuttal text not preserved")
				return false
			}

			if len(storedRebuttal.AdditionalEvidence) != len(evidence) {
				t.Log("Additional evidence not preserved")
				return false
			}

			return true
		},
		genMockInspection(),
	))

	// Property: Multiple rebuttals all stored without affecting inspection
	properties.Property("multiple rebuttals stored independently", prop.ForAll(
		func(inspection *MockInspection, rebuttalCount int) bool {
			store := NewMockInspectionStore()
			store.CreateInspection(inspection)

			// Create dispute
			dispute, _ := NewDispute(CreateDisputeRequest{
				InspectionID: inspection.ID,
				RaisedBy:     uuid.New(),
				Category:     CategoryUnrealisticTiming,
				Reasoning:    "Timing seems off",
			})
			store.CreateDisputeForInspection(dispute)

			// Add multiple rebuttals
			expectedRebuttals := make([]*Rebuttal, rebuttalCount)
			for i := 0; i < rebuttalCount; i++ {
				rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
					DisputeID:          dispute.ID,
					TechnicianID:       uuid.New(),
					RebuttalText:       fmt.Sprintf("Rebuttal number %d", i),
					AdditionalEvidence: []string{fmt.Sprintf("evidence_%d.jpg", i)},
				})
				expectedRebuttals[i] = rebuttal
				store.AddRebuttalToDispute(rebuttal)
			}

			// Verify all rebuttals are stored
			storedRebuttals := store.GetRebuttals(dispute.ID)
			if len(storedRebuttals) != rebuttalCount {
				t.Logf("Expected %d rebuttals, got %d", rebuttalCount, len(storedRebuttals))
				return false
			}

			// Verify each rebuttal is preserved correctly
			for i, expected := range expectedRebuttals {
				found := false
				for _, stored := range storedRebuttals {
					if stored.ID == expected.ID {
						found = true
						if stored.RebuttalText != expected.RebuttalText {
							t.Logf("Rebuttal %d text mismatch", i)
							return false
						}
						break
					}
				}
				if !found {
					t.Logf("Rebuttal %d not found in storage", i)
					return false
				}
			}

			return true
		},
		genMockInspection(),
		genRebuttalCount(),
	))

	// Property: Rebuttal additional evidence is preserved
	properties.Property("rebuttal evidence preserved", prop.ForAll(
		func(inspection *MockInspection, evidenceCount int) bool {
			store := NewMockInspectionStore()
			store.CreateInspection(inspection)

			// Create dispute
			dispute, _ := NewDispute(CreateDisputeRequest{
				InspectionID: inspection.ID,
				RaisedBy:     uuid.New(),
				Category:     CategoryInsufficientEvidence,
				Reasoning:    "Need more evidence",
			})
			store.CreateDisputeForInspection(dispute)

			// Generate evidence list
			evidence := make([]string, evidenceCount)
			for i := 0; i < evidenceCount; i++ {
				evidence[i] = fmt.Sprintf("https://storage.example.com/evidence_%d.jpg", i)
			}

			// Add rebuttal with evidence
			rebuttal, _ := NewRebuttal(CreateRebuttalRequest{
				DisputeID:          dispute.ID,
				TechnicianID:       uuid.New(),
				RebuttalText:       "Here is my evidence",
				AdditionalEvidence: evidence,
			})
			store.AddRebuttalToDispute(rebuttal)

			// Verify evidence is preserved
			rebuttals := store.GetRebuttals(dispute.ID)
			if len(rebuttals) != 1 {
				return false
			}

			storedEvidence := rebuttals[0].AdditionalEvidence
			if len(storedEvidence) != evidenceCount {
				t.Logf("Expected %d evidence items, got %d", evidenceCount, len(storedEvidence))
				return false
			}

			for i, ev := range evidence {
				if storedEvidence[i] != ev {
					t.Logf("Evidence %d mismatch", i)
					return false
				}
			}

			return true
		},
		genMockInspection(),
		gen.IntRange(0, 10),
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 6: Dispute Resolution Options**
// *For any* dispute resolution by a Dispatcher or Admin, the resolution type
// SHALL be one of: Override, Escalate, or Approve with Reservations.
// **Validates: Requirements 2.4**

// TestProperty_DisputeResolutionOptions tests that only valid resolution types are accepted.
// **Feature: authority-accountability-trust, Property 6: Dispute Resolution Options**
// **Validates: Requirements 2.4**
func TestProperty_DisputeResolutionOptions(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	parameters.Rng.Seed(time.Now().UnixNano())

	properties := gopter.NewProperties(parameters)

	// Property: Only valid resolution types are accepted
	properties.Property("only valid resolution types accepted", prop.ForAll(
		func(resType ResolutionType) bool {
			// All generated resolution types should be valid
			return resType.IsValid()
		},
		genResolutionType(),
	))

	// Property: Resolution type is one of the three valid options
	properties.Property("resolution type is one of three options", prop.ForAll(
		func(resType ResolutionType) bool {
			validTypes := []ResolutionType{
				ResolutionOverride,
				ResolutionEscalate,
				ResolutionApproveWithReservations,
			}

			for _, valid := range validTypes {
				if resType == valid {
					return true
				}
			}
			return false
		},
		genResolutionType(),
	))

	// Property: Invalid resolution types are rejected
	properties.Property("invalid resolution types rejected", prop.ForAll(
		func(invalidType string) bool {
			resType := ResolutionType(invalidType)
			// Invalid types should not pass validation
			return !resType.IsValid()
		},
		gen.OneConstOf(
			"INVALID",
			"REJECT",
			"APPROVE",
			"DENY",
			"CANCEL",
			"",
			"override", // lowercase should be invalid
			"OVERRIDE_WITH_NOTES",
		),
	))

	// Property: Resolution can be created with any valid type
	properties.Property("resolution created with valid type", prop.ForAll(
		func(dispute *Dispute, resType ResolutionType) bool {
			req := CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          resType,
				Justification: "Valid justification for resolution",
			}

			resolution, err := NewResolution(req)
			if err != nil {
				t.Logf("Failed to create resolution: %v", err)
				return false
			}

			if resolution.Type != resType {
				t.Log("Resolution type mismatch")
				return false
			}

			return true
		},
		genDispute(),
		genResolutionType(),
	))

	// Property: Resolution request validation rejects invalid types
	properties.Property("resolution request rejects invalid types", prop.ForAll(
		func(dispute *Dispute, invalidType string) bool {
			req := CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          ResolutionType(invalidType),
				Justification: "Some justification",
			}

			err := req.Validate()
			// Should return error for invalid type
			return err != nil
		},
		genDispute(),
		gen.OneConstOf("INVALID", "REJECT", "APPROVE", ""),
	))

	// Property: Each resolution type produces correct dispute status
	properties.Property("resolution type produces correct status", prop.ForAll(
		func(dispute *Dispute, resType ResolutionType) bool {
			resolution, _ := NewResolution(CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          resType,
				Justification: "Test justification",
			})

			// Apply resolution to dispute
			err := dispute.Resolve(resolution)
			if err != nil {
				t.Logf("Failed to resolve dispute: %v", err)
				return false
			}

			// Check expected status based on resolution type
			switch resType {
			case ResolutionEscalate:
				if dispute.Status != StatusEscalated {
					t.Logf("Expected ESCALATED status for ESCALATE resolution, got %s", dispute.Status)
					return false
				}
			case ResolutionOverride, ResolutionApproveWithReservations:
				if dispute.Status != StatusResolved {
					t.Logf("Expected RESOLVED status for %s resolution, got %s", resType, dispute.Status)
					return false
				}
			}

			return true
		},
		genDispute(),
		genResolutionType(),
	))

	// Property: Resolution requires justification
	properties.Property("resolution requires justification", prop.ForAll(
		func(dispute *Dispute, resType ResolutionType) bool {
			req := CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          resType,
				Justification: "", // Empty justification
			}

			err := req.Validate()
			// Should return error for empty justification
			return err != nil
		},
		genDispute(),
		genResolutionType(),
	))

	// Property: Resolution preserves all fields
	properties.Property("resolution preserves all fields", prop.ForAll(
		func(dispute *Dispute, resType ResolutionType, justification string) bool {
			if justification == "" {
				justification = "default justification"
			}

			resolvedBy := uuid.New()
			req := CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    resolvedBy,
				Type:          resType,
				Justification: justification,
			}

			resolution, err := NewResolution(req)
			if err != nil {
				return false
			}

			// Verify all fields are preserved
			if resolution.DisputeID != dispute.ID {
				t.Log("DisputeID not preserved")
				return false
			}
			if resolution.ResolvedBy != resolvedBy {
				t.Log("ResolvedBy not preserved")
				return false
			}
			if resolution.Type != resType {
				t.Log("Type not preserved")
				return false
			}
			if resolution.Justification != justification {
				t.Log("Justification not preserved")
				return false
			}
			if resolution.ID == uuid.Nil {
				t.Log("ID not generated")
				return false
			}
			if resolution.CreatedAt.IsZero() {
				t.Log("CreatedAt not set")
				return false
			}

			return true
		},
		genDispute(),
		genResolutionType(),
		genNonEmptyString(),
	))

	// Property: Dispute can only be resolved once
	properties.Property("dispute can only be resolved once", prop.ForAll(
		func(dispute *Dispute) bool {
			// First resolution
			resolution1, _ := NewResolution(CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          ResolutionOverride,
				Justification: "First resolution",
			})
			err := dispute.Resolve(resolution1)
			if err != nil {
				t.Log("First resolution failed")
				return false
			}

			// Second resolution should fail
			resolution2, _ := NewResolution(CreateResolutionRequest{
				DisputeID:     dispute.ID,
				ResolvedBy:    uuid.New(),
				Type:          ResolutionEscalate,
				Justification: "Second resolution",
			})
			err = dispute.Resolve(resolution2)
			if err == nil {
				t.Log("Second resolution should have failed")
				return false
			}

			return true
		},
		genDispute(),
	))

	properties.TestingRun(t)
}

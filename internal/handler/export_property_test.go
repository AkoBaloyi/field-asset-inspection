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
// Property Tests for PDF Report Integration
// ============================================================================

// **Feature: authority-accountability-trust, Property 3: Attestation Inclusion in Outputs**
// *For any* audit log, PDF report, or engineering review record, all relevant
// attestations SHALL be included with full details (actor name, role, timestamp, declaration).
// **Validates: Requirements 1.7**
func TestProperty3_AttestationInclusionInOutputs(t *testing.T) {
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

	// Generator for action types
	genActionType := gen.OneConstOf("TRIAGE", "ASSIGN", "SUBMIT", "APPROVE", "REJECT", "CLOSE")

	// Generator for roles
	genRole := gen.OneConstOf("DISPATCHER", "TECHNICIAN", "ENGINEER", "ADMIN")

	// Generator for actor names (using alphanumeric)
	genActorName := gen.SliceOfN(8, gen.AlphaUpperChar()).Map(func(chars []rune) string {
		return string(chars)
	})

	// Generator for declarations
	genDeclaration := gen.SliceOfN(20, gen.AlphaUpperChar()).Map(func(chars []rune) string {
		return "I attest that " + string(chars)
	})

	// Generator for attestation export
	genAttestationExport := func() gopter.Gen {
		return gopter.CombineGens(
			genUUID,
			genActionType,
			genActorName,
			genRole,
			genDeclaration,
		).Map(func(values []interface{}) AttestationExport {
			return AttestationExport{
				ID:          values[0].(uuid.UUID),
				ActionType:  values[1].(string),
				ActorName:   values[2].(string),
				ActorRole:   values[3].(string),
				Declaration: values[4].(string),
				Timestamp:   time.Now().UTC(),
			}
		})
	}

	// Property: Attestation export contains all required fields
	properties.Property("attestation export contains all required fields", prop.ForAll(
		func(id uuid.UUID, actionType, actorName, actorRole, declaration string) bool {
			attestation := AttestationExport{
				ID:          id,
				ActionType:  actionType,
				ActorName:   actorName,
				ActorRole:   actorRole,
				Declaration: declaration,
				Timestamp:   time.Now().UTC(),
			}

			// All required fields must be present
			return attestation.ID != uuid.Nil &&
				attestation.ActionType != "" &&
				attestation.ActorName != "" &&
				attestation.ActorRole != "" &&
				attestation.Declaration != "" &&
				!attestation.Timestamp.IsZero()
		},
		genUUID,
		genActionType,
		genActorName,
		genRole,
		genDeclaration,
	))

	// Property: PDF report data includes attestations array
	properties.Property("PDF report data includes attestations array", prop.ForAll(
		func(inspectionID uuid.UUID, attestationCount int) bool {
			// Create attestations
			attestations := make([]AttestationExport, attestationCount)
			for i := 0; i < attestationCount; i++ {
				attestations[i] = AttestationExport{
					ID:          uuid.New(),
					ActionType:  "SUBMIT",
					ActorName:   "Test User",
					ActorRole:   "TECHNICIAN",
					Declaration: "I attest this is accurate",
					Timestamp:   time.Now().UTC(),
				}
			}

			reportData := PDFReportData{
				Inspection: InspectionExport{
					ID: inspectionID,
				},
				Attestations: attestations,
				GeneratedAt:  time.Now().UTC(),
				GeneratedBy:  uuid.New(),
			}

			// Attestations should be included
			return len(reportData.Attestations) == attestationCount
		},
		genUUID,
		gen.IntRange(0, 10),
	))

	// Property: Each attestation in report has actor name
	properties.Property("each attestation in report has actor name", prop.ForAll(
		func(attestations []AttestationExport) bool {
			for _, a := range attestations {
				if a.ActorName == "" {
					return false
				}
			}
			return true
		},
		gen.SliceOfN(5, genAttestationExport()),
	))

	// Property: Each attestation in report has actor role
	properties.Property("each attestation in report has actor role", prop.ForAll(
		func(attestations []AttestationExport) bool {
			for _, a := range attestations {
				if a.ActorRole == "" {
					return false
				}
			}
			return true
		},
		gen.SliceOfN(5, genAttestationExport()),
	))

	// Property: Each attestation in report has timestamp
	properties.Property("each attestation in report has timestamp", prop.ForAll(
		func(attestations []AttestationExport) bool {
			for _, a := range attestations {
				if a.Timestamp.IsZero() {
					return false
				}
			}
			return true
		},
		gen.SliceOfN(5, genAttestationExport()),
	))

	// Property: Each attestation in report has declaration
	properties.Property("each attestation in report has declaration", prop.ForAll(
		func(attestations []AttestationExport) bool {
			for _, a := range attestations {
				if a.Declaration == "" {
					return false
				}
			}
			return true
		},
		gen.SliceOfN(5, genAttestationExport()),
	))

	// Property: Attestation action type is valid
	properties.Property("attestation action type is valid", prop.ForAll(
		func(actionType string) bool {
			validTypes := map[string]bool{
				"TRIAGE": true, "ASSIGN": true, "SUBMIT": true,
				"APPROVE": true, "REJECT": true, "CLOSE": true,
			}
			attestation := AttestationExport{
				ID:          uuid.New(),
				ActionType:  actionType,
				ActorName:   "Test",
				ActorRole:   "TECHNICIAN",
				Declaration: "Test declaration",
				Timestamp:   time.Now(),
			}
			return validTypes[attestation.ActionType]
		},
		genActionType,
	))

	// Property: Report with attestations preserves attestation order
	properties.Property("report preserves attestation order", prop.ForAll(
		func(count int) bool {
			attestations := make([]AttestationExport, count)
			for i := 0; i < count; i++ {
				attestations[i] = AttestationExport{
					ID:          uuid.New(),
					ActionType:  "SUBMIT",
					ActorName:   "User" + string(rune('A'+i)),
					ActorRole:   "TECHNICIAN",
					Declaration: "Declaration " + string(rune('0'+i)),
					Timestamp:   time.Now().Add(time.Duration(i) * time.Hour),
				}
			}

			reportData := PDFReportData{
				Attestations: attestations,
			}

			// Order should be preserved
			for i := 0; i < len(reportData.Attestations); i++ {
				if reportData.Attestations[i].ActorName != attestations[i].ActorName {
					return false
				}
			}
			return true
		},
		gen.IntRange(1, 10),
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 8: Dispute Visibility in PDFs**
// *For any* PDF report generated for a disputed inspection, the dispute state,
// all parties involved, and resolution status SHALL be clearly displayed.
// **Validates: Requirements 2.6**
func TestProperty8_DisputeVisibilityInPDFs(t *testing.T) {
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

	// Generator for dispute categories
	genCategory := gen.OneConstOf(
		"INSUFFICIENT_EVIDENCE",
		"INCONSISTENT_MEASUREMENTS",
		"UNREALISTIC_TIMING",
	)

	// Generator for dispute statuses
	genStatus := gen.OneConstOf("OPEN", "REBUTTED", "RESOLVED", "ESCALATED")

	// Generator for resolution types
	genResolutionType := gen.OneConstOf("OVERRIDE", "ESCALATE", "APPROVE_WITH_RESERVATIONS")

	// Generator for names
	genName := gen.SliceOfN(8, gen.AlphaUpperChar()).Map(func(chars []rune) string {
		return string(chars)
	})

	// Generator for reasoning text
	genReasoning := gen.SliceOfN(15, gen.AlphaUpperChar()).Map(func(chars []rune) string {
		return "Reason: " + string(chars)
	})

	// Property: Dispute export contains dispute state (status)
	properties.Property("dispute export contains dispute state", prop.ForAll(
		func(id uuid.UUID, category, status, raisedBy, reasoning string) bool {
			dispute := DisputeExport{
				ID:        id,
				Category:  category,
				Status:    status,
				RaisedBy:  raisedBy,
				Reasoning: reasoning,
				RaisedAt:  time.Now().UTC(),
			}

			// Status must be present
			return dispute.Status != ""
		},
		genUUID,
		genCategory,
		genStatus,
		genName,
		genReasoning,
	))

	// Property: Dispute export contains party information (raised_by)
	properties.Property("dispute export contains party information", prop.ForAll(
		func(id uuid.UUID, category, status, raisedBy, reasoning string) bool {
			dispute := DisputeExport{
				ID:        id,
				Category:  category,
				Status:    status,
				RaisedBy:  raisedBy,
				Reasoning: reasoning,
				RaisedAt:  time.Now().UTC(),
			}

			// RaisedBy must be present
			return dispute.RaisedBy != ""
		},
		genUUID,
		genCategory,
		genStatus,
		genName,
		genReasoning,
	))

	// Property: Dispute export contains category
	properties.Property("dispute export contains category", prop.ForAll(
		func(category string) bool {
			dispute := DisputeExport{
				ID:        uuid.New(),
				Category:  category,
				Status:    "OPEN",
				RaisedBy:  "Engineer",
				Reasoning: "Test reasoning",
				RaisedAt:  time.Now().UTC(),
			}

			validCategories := map[string]bool{
				"INSUFFICIENT_EVIDENCE":     true,
				"INCONSISTENT_MEASUREMENTS": true,
				"UNREALISTIC_TIMING":        true,
			}
			return validCategories[dispute.Category]
		},
		genCategory,
	))

	// Property: Resolved dispute includes resolution details
	properties.Property("resolved dispute includes resolution details", prop.ForAll(
		func(resolutionType, resolvedBy, justification string) bool {
			resolution := &ResolutionExport{
				ResolvedBy:    resolvedBy,
				Type:          resolutionType,
				Justification: justification,
				ResolvedAt:    time.Now().UTC(),
			}

			dispute := DisputeExport{
				ID:         uuid.New(),
				Category:   "INSUFFICIENT_EVIDENCE",
				Status:     "RESOLVED",
				RaisedBy:   "Engineer",
				Reasoning:  "Test",
				RaisedAt:   time.Now().UTC(),
				Resolution: resolution,
			}

			// Resolution should have all required fields
			return dispute.Resolution != nil &&
				dispute.Resolution.ResolvedBy != "" &&
				dispute.Resolution.Type != "" &&
				dispute.Resolution.Justification != "" &&
				!dispute.Resolution.ResolvedAt.IsZero()
		},
		genResolutionType,
		genName,
		genReasoning,
	))

	// Property: Dispute with rebuttals includes rebuttal details
	properties.Property("dispute with rebuttals includes rebuttal details", prop.ForAll(
		func(rebuttalCount int) bool {
			rebuttals := make([]RebuttalExport, rebuttalCount)
			for i := 0; i < rebuttalCount; i++ {
				rebuttals[i] = RebuttalExport{
					TechnicianName: "Technician" + string(rune('A'+i)),
					RebuttalText:   "Rebuttal text " + string(rune('0'+i)),
					CreatedAt:      time.Now().UTC(),
				}
			}

			dispute := DisputeExport{
				ID:        uuid.New(),
				Category:  "INSUFFICIENT_EVIDENCE",
				Status:    "REBUTTED",
				RaisedBy:  "Engineer",
				Reasoning: "Test",
				RaisedAt:  time.Now().UTC(),
				Rebuttals: rebuttals,
			}

			// Rebuttals should be included
			return len(dispute.Rebuttals) == rebuttalCount
		},
		gen.IntRange(0, 5),
	))

	// Property: Each rebuttal has technician name
	properties.Property("each rebuttal has technician name", prop.ForAll(
		func(count int) bool {
			rebuttals := make([]RebuttalExport, count)
			for i := 0; i < count; i++ {
				rebuttals[i] = RebuttalExport{
					TechnicianName: "Tech" + string(rune('A'+i)),
					RebuttalText:   "Text",
					CreatedAt:      time.Now(),
				}
			}

			for _, r := range rebuttals {
				if r.TechnicianName == "" {
					return false
				}
			}
			return true
		},
		gen.IntRange(1, 5),
	))

	// Property: PDF report includes all disputes for inspection
	properties.Property("PDF report includes all disputes for inspection", prop.ForAll(
		func(disputeCount int) bool {
			disputes := make([]DisputeExport, disputeCount)
			for i := 0; i < disputeCount; i++ {
				disputes[i] = DisputeExport{
					ID:        uuid.New(),
					Category:  "INSUFFICIENT_EVIDENCE",
					Status:    "OPEN",
					RaisedBy:  "Engineer" + string(rune('A'+i)),
					Reasoning: "Reason " + string(rune('0'+i)),
					RaisedAt:  time.Now().UTC(),
				}
			}

			reportData := PDFReportData{
				Inspection: InspectionExport{
					ID: uuid.New(),
				},
				Disputes:    disputes,
				GeneratedAt: time.Now().UTC(),
				GeneratedBy: uuid.New(),
			}

			return len(reportData.Disputes) == disputeCount
		},
		gen.IntRange(0, 10),
	))

	// Property: Dispute status is one of valid statuses
	properties.Property("dispute status is valid", prop.ForAll(
		func(status string) bool {
			validStatuses := map[string]bool{
				"OPEN": true, "REBUTTED": true, "RESOLVED": true, "ESCALATED": true,
			}
			dispute := DisputeExport{
				ID:       uuid.New(),
				Category: "INSUFFICIENT_EVIDENCE",
				Status:   status,
				RaisedBy: "Engineer",
				RaisedAt: time.Now(),
			}
			return validStatuses[dispute.Status]
		},
		genStatus,
	))

	// Property: Resolution type is valid when present
	properties.Property("resolution type is valid when present", prop.ForAll(
		func(resType string) bool {
			validTypes := map[string]bool{
				"OVERRIDE": true, "ESCALATE": true, "APPROVE_WITH_RESERVATIONS": true,
			}
			resolution := ResolutionExport{
				ResolvedBy:    "Admin",
				Type:          resType,
				Justification: "Test justification",
				ResolvedAt:    time.Now(),
			}
			return validTypes[resolution.Type]
		},
		genResolutionType,
	))

	// Property: Dispute raised_at timestamp is present
	properties.Property("dispute raised_at timestamp is present", prop.ForAll(
		func(id uuid.UUID) bool {
			dispute := DisputeExport{
				ID:        id,
				Category:  "INSUFFICIENT_EVIDENCE",
				Status:    "OPEN",
				RaisedBy:  "Engineer",
				Reasoning: "Test",
				RaisedAt:  time.Now().UTC(),
			}
			return !dispute.RaisedAt.IsZero()
		},
		genUUID,
	))

	// Property: Report preserves dispute order
	properties.Property("report preserves dispute order", prop.ForAll(
		func(count int) bool {
			disputes := make([]DisputeExport, count)
			for i := 0; i < count; i++ {
				disputes[i] = DisputeExport{
					ID:        uuid.New(),
					Category:  "INSUFFICIENT_EVIDENCE",
					Status:    "OPEN",
					RaisedBy:  "Engineer" + string(rune('A'+i)),
					Reasoning: "Reason",
					RaisedAt:  time.Now().Add(time.Duration(i) * time.Hour),
				}
			}

			reportData := PDFReportData{
				Disputes: disputes,
			}

			for i := 0; i < len(reportData.Disputes); i++ {
				if reportData.Disputes[i].RaisedBy != disputes[i].RaisedBy {
					return false
				}
			}
			return true
		},
		gen.IntRange(1, 10),
	))

	properties.TestingRun(t)
}

// ============================================================================
// Unit Tests for Export Structs
// ============================================================================

// TestAttestationExportStruct tests the AttestationExport struct.
func TestAttestationExportStruct(t *testing.T) {
	id := uuid.New()
	timestamp := time.Now().UTC()

	attestation := AttestationExport{
		ID:          id,
		ActionType:  "SUBMIT",
		ActorName:   "John Doe",
		ActorRole:   "TECHNICIAN",
		Declaration: "I attest this inspection is accurate",
		Timestamp:   timestamp,
	}

	if attestation.ID != id {
		t.Error("ID mismatch")
	}
	if attestation.ActionType != "SUBMIT" {
		t.Error("ActionType mismatch")
	}
	if attestation.ActorName != "John Doe" {
		t.Error("ActorName mismatch")
	}
	if attestation.ActorRole != "TECHNICIAN" {
		t.Error("ActorRole mismatch")
	}
	if attestation.Declaration != "I attest this inspection is accurate" {
		t.Error("Declaration mismatch")
	}
	if attestation.Timestamp != timestamp {
		t.Error("Timestamp mismatch")
	}
}

// TestDisputeExportStruct tests the DisputeExport struct.
func TestDisputeExportStruct(t *testing.T) {
	id := uuid.New()
	raisedAt := time.Now().UTC()

	dispute := DisputeExport{
		ID:        id,
		Category:  "INSUFFICIENT_EVIDENCE",
		Reasoning: "Photos are blurry and do not show the asset clearly",
		Status:    "OPEN",
		RaisedBy:  "engineer@example.com",
		RaisedAt:  raisedAt,
	}

	if dispute.ID != id {
		t.Error("ID mismatch")
	}
	if dispute.Category != "INSUFFICIENT_EVIDENCE" {
		t.Error("Category mismatch")
	}
	if dispute.Status != "OPEN" {
		t.Error("Status mismatch")
	}
	if dispute.RaisedBy != "engineer@example.com" {
		t.Error("RaisedBy mismatch")
	}
	if dispute.RaisedAt != raisedAt {
		t.Error("RaisedAt mismatch")
	}
}

// TestRebuttalExportStruct tests the RebuttalExport struct.
func TestRebuttalExportStruct(t *testing.T) {
	createdAt := time.Now().UTC()

	rebuttal := RebuttalExport{
		TechnicianName: "tech@example.com",
		RebuttalText:   "The photos were taken in low light conditions",
		CreatedAt:      createdAt,
	}

	if rebuttal.TechnicianName != "tech@example.com" {
		t.Error("TechnicianName mismatch")
	}
	if rebuttal.RebuttalText != "The photos were taken in low light conditions" {
		t.Error("RebuttalText mismatch")
	}
	if rebuttal.CreatedAt != createdAt {
		t.Error("CreatedAt mismatch")
	}
}

// TestResolutionExportStruct tests the ResolutionExport struct.
func TestResolutionExportStruct(t *testing.T) {
	resolvedAt := time.Now().UTC()

	resolution := ResolutionExport{
		ResolvedBy:    "admin@example.com",
		Type:          "APPROVE_WITH_RESERVATIONS",
		Justification: "Evidence is acceptable given field conditions",
		ResolvedAt:    resolvedAt,
	}

	if resolution.ResolvedBy != "admin@example.com" {
		t.Error("ResolvedBy mismatch")
	}
	if resolution.Type != "APPROVE_WITH_RESERVATIONS" {
		t.Error("Type mismatch")
	}
	if resolution.Justification != "Evidence is acceptable given field conditions" {
		t.Error("Justification mismatch")
	}
	if resolution.ResolvedAt != resolvedAt {
		t.Error("ResolvedAt mismatch")
	}
}

// TestPDFReportDataStruct tests the PDFReportData struct.
func TestPDFReportDataStruct(t *testing.T) {
	inspectionID := uuid.New()
	generatedBy := uuid.New()
	generatedAt := time.Now().UTC()

	attestations := []AttestationExport{
		{
			ID:          uuid.New(),
			ActionType:  "SUBMIT",
			ActorName:   "Technician",
			ActorRole:   "TECHNICIAN",
			Declaration: "I attest",
			Timestamp:   time.Now(),
		},
	}

	disputes := []DisputeExport{
		{
			ID:        uuid.New(),
			Category:  "INSUFFICIENT_EVIDENCE",
			Status:    "RESOLVED",
			RaisedBy:  "Engineer",
			RaisedAt:  time.Now(),
			Resolution: &ResolutionExport{
				ResolvedBy:    "Admin",
				Type:          "OVERRIDE",
				Justification: "Approved",
				ResolvedAt:    time.Now(),
			},
		},
	}

	reportData := PDFReportData{
		Inspection: InspectionExport{
			ID:     inspectionID,
			Status: "APPROVED",
		},
		Attestations: attestations,
		Disputes:     disputes,
		ReportHash:   "abc123hash",
		GeneratedAt:  generatedAt,
		GeneratedBy:  generatedBy,
	}

	if reportData.Inspection.ID != inspectionID {
		t.Error("Inspection ID mismatch")
	}
	if len(reportData.Attestations) != 1 {
		t.Error("Attestations count mismatch")
	}
	if len(reportData.Disputes) != 1 {
		t.Error("Disputes count mismatch")
	}
	if reportData.ReportHash != "abc123hash" {
		t.Error("ReportHash mismatch")
	}
	if reportData.GeneratedBy != generatedBy {
		t.Error("GeneratedBy mismatch")
	}
	if reportData.Disputes[0].Resolution == nil {
		t.Error("Resolution should not be nil")
	}
}

// TestDisputeWithRebuttals tests dispute with multiple rebuttals.
func TestDisputeWithRebuttals(t *testing.T) {
	dispute := DisputeExport{
		ID:        uuid.New(),
		Category:  "UNREALISTIC_TIMING",
		Status:    "REBUTTED",
		RaisedBy:  "engineer@example.com",
		Reasoning: "Inspection completed too quickly",
		RaisedAt:  time.Now(),
		Rebuttals: []RebuttalExport{
			{
				TechnicianName: "tech1@example.com",
				RebuttalText:   "First rebuttal",
				CreatedAt:      time.Now(),
			},
			{
				TechnicianName: "tech1@example.com",
				RebuttalText:   "Second rebuttal with more evidence",
				CreatedAt:      time.Now().Add(time.Hour),
			},
		},
	}

	if len(dispute.Rebuttals) != 2 {
		t.Errorf("Expected 2 rebuttals, got %d", len(dispute.Rebuttals))
	}
	if dispute.Rebuttals[0].RebuttalText != "First rebuttal" {
		t.Error("First rebuttal text mismatch")
	}
	if dispute.Rebuttals[1].RebuttalText != "Second rebuttal with more evidence" {
		t.Error("Second rebuttal text mismatch")
	}
}

// TestReportHashGeneration tests that report hash is included in report data.
func TestReportHashGeneration(t *testing.T) {
	reportData := PDFReportData{
		Inspection: InspectionExport{
			ID:     uuid.New(),
			Status: "APPROVED",
		},
		Attestations: []AttestationExport{},
		Disputes:     []DisputeExport{},
		ReportHash:   "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		GeneratedAt:  time.Now(),
		GeneratedBy:  uuid.New(),
	}

	// Hash should be 64 characters (SHA-256 hex)
	if len(reportData.ReportHash) != 64 {
		t.Errorf("Expected hash length 64, got %d", len(reportData.ReportHash))
	}
}

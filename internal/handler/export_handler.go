package handler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// EXPORT HANDLER
// Compliance reporting: CSV and PDF exports for inspections
// ============================================================================

type ExportHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
}

func NewExportHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger) *ExportHandler {
	return &ExportHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
	}
}

// InspectionExport represents an inspection record for export
type InspectionExport struct {
	ID             uuid.UUID  `json:"id"`
	AssetID        uuid.UUID  `json:"asset_id"`
	AssetName      string     `json:"asset_name"`
	AssetLocation  string     `json:"asset_location"`
	TechnicianID   uuid.UUID  `json:"technician_id"`
	TechnicianName string     `json:"technician_name"`
	TemplateID     *uuid.UUID `json:"template_id"`
	TemplateName   *string    `json:"template_name"`
	Status         string     `json:"status"`
	Notes          *string    `json:"notes"`
	Latitude       *float64   `json:"latitude"`
	Longitude      *float64   `json:"longitude"`
	StartedAt      time.Time  `json:"started_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	SyncedAt       *time.Time `json:"synced_at"`
	ItemCount      int        `json:"item_count"`
	PassedCount    int        `json:"passed_count"`
	FailedCount    int        `json:"failed_count"`
}

// PDFReportData represents the complete data for a PDF inspection report
// Implements: Requirements 1.7 (attestation inclusion), 2.6 (dispute visibility), 4.3 (report hash)
type PDFReportData struct {
	Inspection   InspectionExport       `json:"inspection"`
	Attestations []AttestationExport    `json:"attestations"`
	Disputes     []DisputeExport        `json:"disputes"`
	ReportHash   string                 `json:"report_hash"`
	GeneratedAt  time.Time              `json:"generated_at"`
	GeneratedBy  uuid.UUID              `json:"generated_by"`
}

// AttestationExport represents an attestation for PDF export (Requirement 1.7)
type AttestationExport struct {
	ID          uuid.UUID `json:"id"`
	ActionType  string    `json:"action_type"`
	ActorName   string    `json:"actor_name"`
	ActorRole   string    `json:"actor_role"`
	Declaration string    `json:"declaration"`
	Timestamp   time.Time `json:"timestamp"`
}

// DisputeExport represents a dispute for PDF export (Requirement 2.6)
type DisputeExport struct {
	ID           uuid.UUID         `json:"id"`
	Category     string            `json:"category"`
	Reasoning    string            `json:"reasoning"`
	Status       string            `json:"status"`
	RaisedBy     string            `json:"raised_by"`
	RaisedAt     time.Time         `json:"raised_at"`
	Rebuttals    []RebuttalExport  `json:"rebuttals,omitempty"`
	Resolution   *ResolutionExport `json:"resolution,omitempty"`
}

// RebuttalExport represents a rebuttal for PDF export
type RebuttalExport struct {
	TechnicianName string    `json:"technician_name"`
	RebuttalText   string    `json:"rebuttal_text"`
	CreatedAt      time.Time `json:"created_at"`
}

// ResolutionExport represents a resolution for PDF export
type ResolutionExport struct {
	ResolvedBy    string    `json:"resolved_by"`
	Type          string    `json:"type"`
	Justification string    `json:"justification"`
	ResolvedAt    time.Time `json:"resolved_at"`
}

// ExportFilters holds query parameters for filtering exports
type ExportFilters struct {
	StartDate    *time.Time
	EndDate      *time.Time
	AssetID      *uuid.UUID
	TechnicianID *uuid.UUID
	Status       string
}

// ============================================================================
// GET /v1/exports/inspections.csv - Export inspections as CSV
// ============================================================================

func (h *ExportHandler) ExportInspectionsCSV(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	filters := h.parseFilters(r)
	inspections, err := h.getInspectionsForExport(r.Context(), filters)
	if err != nil {
		h.logger.Error("failed to get inspections for export", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Audit the export
	userID, _ := auth.GetUserID(r.Context())
	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "EXPORT_INSPECTIONS_CSV",
		UserID:       &userID,
		ResourceType: "export",
		Metadata: map[string]interface{}{
			"count":      len(inspections),
			"start_date": filters.StartDate,
			"end_date":   filters.EndDate,
			"asset_id":   filters.AssetID,
		},
	})

	// Generate filename with timestamp
	filename := fmt.Sprintf("inspections_%s.csv", time.Now().Format("20060102_150405"))

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(w)
	defer writer.Flush()

	// Write header
	header := []string{
		"ID", "Asset ID", "Asset Name", "Asset Location",
		"Technician ID", "Technician Name", "Template Name",
		"Status", "Notes", "Latitude", "Longitude",
		"Started At", "Completed At", "Synced At",
		"Total Items", "Passed", "Failed",
	}
	writer.Write(header)

	// Write data rows
	for _, insp := range inspections {
		row := []string{
			insp.ID.String(),
			insp.AssetID.String(),
			insp.AssetName,
			insp.AssetLocation,
			insp.TechnicianID.String(),
			insp.TechnicianName,
			ptrString(insp.TemplateName),
			insp.Status,
			ptrString(insp.Notes),
			formatFloat(insp.Latitude),
			formatFloat(insp.Longitude),
			insp.StartedAt.Format(time.RFC3339),
			formatTime(insp.CompletedAt),
			formatTime(insp.SyncedAt),
			strconv.Itoa(insp.ItemCount),
			strconv.Itoa(insp.PassedCount),
			strconv.Itoa(insp.FailedCount),
		}
		writer.Write(row)
	}
}

// ============================================================================
// GET /v1/exports/inspections.json - Export inspections as JSON
// ============================================================================

func (h *ExportHandler) ExportInspectionsJSON(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	filters := h.parseFilters(r)
	inspections, err := h.getInspectionsForExport(r.Context(), filters)
	if err != nil {
		h.logger.Error("failed to get inspections for export", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Audit the export
	userID, _ := auth.GetUserID(r.Context())
	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "EXPORT_INSPECTIONS_JSON",
		UserID:       &userID,
		ResourceType: "export",
		Metadata: map[string]interface{}{
			"count":      len(inspections),
			"start_date": filters.StartDate,
			"end_date":   filters.EndDate,
		},
	})

	filename := fmt.Sprintf("inspections_%s.json", time.Now().Format("20060102_150405"))

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	response := map[string]interface{}{
		"exported_at": time.Now().UTC(),
		"count":       len(inspections),
		"filters": map[string]interface{}{
			"start_date":    filters.StartDate,
			"end_date":      filters.EndDate,
			"asset_id":      filters.AssetID,
			"technician_id": filters.TechnicianID,
			"status":        filters.Status,
		},
		"inspections": inspections,
	}

	json.NewEncoder(w).Encode(response)
}

// ============================================================================
// GET /v1/inspections/{id}/report - Generate PDF report with attestations and disputes
// Implements: Requirements 1.7 (attestation inclusion), 2.6 (dispute visibility), 4.3 (report hash)
// ============================================================================

func (h *ExportHandler) GenerateInspectionReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	role, ok := auth.GetUserRole(ctx)
	if !ok || (role != "ADMIN" && role != "ENGINEER" && role != "DISPATCHER") {
		h.respondError(w, http.StatusForbidden, "insufficient permissions")
		return
	}

	idStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	userID, _ := auth.GetUserID(ctx)

	// Get inspection data
	inspection, err := h.getInspectionForReport(ctx, inspectionID)
	if err != nil {
		if err == sql.ErrNoRows {
			h.respondError(w, http.StatusNotFound, "inspection not found")
			return
		}
		h.logger.Error("failed to get inspection", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Get attestations for this inspection (Requirement 1.7)
	attestations, err := h.getAttestationsForReport(ctx, inspectionID)
	if err != nil {
		h.logger.Warn("failed to get attestations", "error", err)
		attestations = []AttestationExport{} // Continue without attestations
	}

	// Get disputes for this inspection (Requirement 2.6)
	disputes, err := h.getDisputesForReport(ctx, inspectionID)
	if err != nil {
		h.logger.Warn("failed to get disputes", "error", err)
		disputes = []DisputeExport{} // Continue without disputes
	}

	// Build report data
	reportData := PDFReportData{
		Inspection:   *inspection,
		Attestations: attestations,
		Disputes:     disputes,
		GeneratedAt:  time.Now().UTC(),
		GeneratedBy:  userID,
	}

	// Generate report hash (Requirement 4.3)
	reportHash := h.generateReportHash(reportData)
	reportData.ReportHash = reportHash

	// Store report hash for verification
	if err := h.storeReportHash(ctx, inspectionID, reportHash, userID); err != nil {
		h.logger.Warn("failed to store report hash", "error", err)
		// Continue - hash storage is not critical
	}

	// Audit the export
	h.auditLogger.Log(ctx, audit.Entry{
		Action:       "GENERATE_INSPECTION_REPORT",
		UserID:       &userID,
		ResourceType: "inspection",
		ResourceID:   &inspectionID,
		Metadata: map[string]interface{}{
			"report_hash":       reportHash,
			"attestation_count": len(attestations),
			"dispute_count":     len(disputes),
		},
	})

	// Return JSON representation (actual PDF generation would use a PDF library)
	// For now, return structured data that can be rendered as PDF by client
	h.respondJSON(w, http.StatusOK, reportData)
}

// getInspectionForReport retrieves inspection data for PDF report
func (h *ExportHandler) getInspectionForReport(ctx context.Context, inspectionID uuid.UUID) (*InspectionExport, error) {
	var insp InspectionExport
	var templateID uuid.NullUUID
	var templateName sql.NullString
	var notes sql.NullString
	var lat, lng sql.NullFloat64

	err := h.db.QueryRowContext(ctx, `
		SELECT 
			i.id, i.asset_id, a.name, COALESCE(a.serial_number, ''),
			i.technician_id, u.email,
			i.template_id, t.name,
			i.status, '', i.submitted_location_lat, i.submitted_location_lng,
			i.started_at, i.completed_at, i.synced_at,
			(SELECT COUNT(*) FROM inspection_items WHERE inspection_id = i.id) as item_count,
			(SELECT COUNT(*) FROM inspection_items WHERE inspection_id = i.id AND is_pass = true) as passed_count,
			(SELECT COUNT(*) FROM inspection_items WHERE inspection_id = i.id AND is_pass = false) as failed_count
		FROM inspections i
		JOIN assets a ON a.id = i.asset_id
		JOIN users u ON u.id = i.technician_id
		LEFT JOIN inspection_templates t ON t.id = i.template_id
		WHERE i.id = $1
	`, inspectionID).Scan(
		&insp.ID, &insp.AssetID, &insp.AssetName, &insp.AssetLocation,
		&insp.TechnicianID, &insp.TechnicianName,
		&templateID, &templateName,
		&insp.Status, &notes, &lat, &lng,
		&insp.StartedAt, &insp.CompletedAt, &insp.SyncedAt,
		&insp.ItemCount, &insp.PassedCount, &insp.FailedCount,
	)

	if err != nil {
		return nil, err
	}

	if templateID.Valid {
		insp.TemplateID = &templateID.UUID
	}
	if templateName.Valid {
		insp.TemplateName = &templateName.String
	}
	if notes.Valid {
		insp.Notes = &notes.String
	}
	if lat.Valid {
		insp.Latitude = &lat.Float64
	}
	if lng.Valid {
		insp.Longitude = &lng.Float64
	}

	return &insp, nil
}

// getAttestationsForReport retrieves attestations for PDF report (Requirement 1.7)
func (h *ExportHandler) getAttestationsForReport(ctx context.Context, inspectionID uuid.UUID) ([]AttestationExport, error) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT id, action_type, actor_name, actor_role, declaration, timestamp
		FROM attestations
		WHERE resource_type = 'inspection' AND resource_id = $1
		   OR resource_type = 'review' AND resource_id = $1
		ORDER BY timestamp ASC
	`, inspectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var attestations []AttestationExport
	for rows.Next() {
		var a AttestationExport
		if err := rows.Scan(&a.ID, &a.ActionType, &a.ActorName, &a.ActorRole, &a.Declaration, &a.Timestamp); err != nil {
			continue
		}
		attestations = append(attestations, a)
	}

	return attestations, rows.Err()
}

// getDisputesForReport retrieves disputes for PDF report (Requirement 2.6)
func (h *ExportHandler) getDisputesForReport(ctx context.Context, inspectionID uuid.UUID) ([]DisputeExport, error) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT d.id, d.category, d.reasoning, d.status, u.email, d.created_at
		FROM disputes d
		JOIN users u ON u.id = d.raised_by
		WHERE d.inspection_id = $1
		ORDER BY d.created_at ASC
	`, inspectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var disputes []DisputeExport
	for rows.Next() {
		var d DisputeExport
		if err := rows.Scan(&d.ID, &d.Category, &d.Reasoning, &d.Status, &d.RaisedBy, &d.RaisedAt); err != nil {
			continue
		}

		// Get rebuttals for this dispute
		d.Rebuttals, _ = h.getRebuttalsForDispute(ctx, d.ID)

		// Get resolution for this dispute
		d.Resolution, _ = h.getResolutionForDispute(ctx, d.ID)

		disputes = append(disputes, d)
	}

	return disputes, rows.Err()
}

// getRebuttalsForDispute retrieves rebuttals for a dispute
func (h *ExportHandler) getRebuttalsForDispute(ctx context.Context, disputeID uuid.UUID) ([]RebuttalExport, error) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT u.email, r.rebuttal_text, r.created_at
		FROM dispute_rebuttals r
		JOIN users u ON u.id = r.technician_id
		WHERE r.dispute_id = $1
		ORDER BY r.created_at ASC
	`, disputeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rebuttals []RebuttalExport
	for rows.Next() {
		var r RebuttalExport
		if err := rows.Scan(&r.TechnicianName, &r.RebuttalText, &r.CreatedAt); err != nil {
			continue
		}
		rebuttals = append(rebuttals, r)
	}

	return rebuttals, rows.Err()
}

// getResolutionForDispute retrieves resolution for a dispute
func (h *ExportHandler) getResolutionForDispute(ctx context.Context, disputeID uuid.UUID) (*ResolutionExport, error) {
	var r ResolutionExport
	err := h.db.QueryRowContext(ctx, `
		SELECT u.email, dr.resolution_type, dr.justification, dr.created_at
		FROM dispute_resolutions dr
		JOIN users u ON u.id = dr.resolved_by
		WHERE dr.dispute_id = $1
	`, disputeID).Scan(&r.ResolvedBy, &r.Type, &r.Justification, &r.ResolvedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &r, nil
}

// generateReportHash generates SHA-256 hash of report data (Requirement 4.3)
func (h *ExportHandler) generateReportHash(data PDFReportData) string {
	// Create deterministic representation for hashing
	hashData := fmt.Sprintf("%s|%s|%s|%s|%d|%d",
		data.Inspection.ID.String(),
		data.Inspection.Status,
		data.Inspection.StartedAt.UTC().Format(time.RFC3339),
		data.GeneratedAt.UTC().Format(time.RFC3339),
		len(data.Attestations),
		len(data.Disputes),
	)

	// Add attestation hashes
	for _, a := range data.Attestations {
		hashData += fmt.Sprintf("|%s:%s:%s", a.ID.String(), a.ActionType, a.ActorName)
	}

	// Add dispute hashes
	for _, d := range data.Disputes {
		hashData += fmt.Sprintf("|%s:%s:%s", d.ID.String(), d.Category, d.Status)
	}

	hash := sha256.Sum256([]byte(hashData))
	return hex.EncodeToString(hash[:])
}

// storeReportHash stores the report hash for later verification (Requirement 4.3)
func (h *ExportHandler) storeReportHash(ctx context.Context, inspectionID uuid.UUID, reportHash string, generatedBy uuid.UUID) error {
	_, err := h.db.ExecContext(ctx, `
		INSERT INTO report_hashes (inspection_id, report_hash, generated_by, generated_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (report_hash) DO NOTHING
	`, inspectionID, reportHash, generatedBy)
	return err
}

// ============================================================================
// GET /v1/exports/assets.csv - Export assets as CSV
// ============================================================================

func (h *ExportHandler) ExportAssetsCSV(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT 
			a.id, a.name, a.serial_number, a.criticality,
			a.inspection_interval_days, a.is_active, a.created_at,
			COUNT(i.id) as inspection_count,
			MAX(i.completed_at) as last_inspection
		FROM assets a
		LEFT JOIN inspections i ON i.asset_id = a.id AND i.status = 'SYNCED'
		GROUP BY a.id
		ORDER BY a.name
	`)
	if err != nil {
		h.logger.Error("failed to get assets for export", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	userID, _ := auth.GetUserID(r.Context())
	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "EXPORT_ASSETS_CSV",
		UserID:       &userID,
		ResourceType: "export",
	})

	filename := fmt.Sprintf("assets_%s.csv", time.Now().Format("20060102_150405"))
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(w)
	defer writer.Flush()

	header := []string{
		"ID", "Name", "Serial Number", "Criticality",
		"Inspection Interval (Days)", "Active", "Created At",
		"Total Inspections", "Last Inspection",
	}
	writer.Write(header)

	for rows.Next() {
		var id uuid.UUID
		var name, serialNumber, criticality string
		var intervalDays int
		var isActive bool
		var createdAt time.Time
		var inspCount int
		var lastInsp sql.NullTime

		if err := rows.Scan(&id, &name, &serialNumber, &criticality,
			&intervalDays, &isActive, &createdAt, &inspCount, &lastInsp); err != nil {
			continue
		}

		row := []string{
			id.String(), name, serialNumber, criticality,
			strconv.Itoa(intervalDays), strconv.FormatBool(isActive),
			createdAt.Format(time.RFC3339), strconv.Itoa(inspCount),
			formatNullTime(lastInsp),
		}
		writer.Write(row)
	}
}

// ============================================================================
// GET /v1/exports/audit.csv - Export audit log as CSV
// ============================================================================

func (h *ExportHandler) ExportAuditCSV(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	// Parse date range
	startStr := r.URL.Query().Get("start_date")
	endStr := r.URL.Query().Get("end_date")

	var startDate, endDate time.Time
	var err error

	if startStr != "" {
		startDate, err = time.Parse("2006-01-02", startStr)
		if err != nil {
			h.respondError(w, http.StatusBadRequest, "invalid start_date format (use YYYY-MM-DD)")
			return
		}
	} else {
		startDate = time.Now().AddDate(0, -1, 0) // Default: last 30 days
	}

	if endStr != "" {
		endDate, err = time.Parse("2006-01-02", endStr)
		if err != nil {
			h.respondError(w, http.StatusBadRequest, "invalid end_date format (use YYYY-MM-DD)")
			return
		}
		endDate = endDate.Add(24*time.Hour - time.Second) // End of day
	} else {
		endDate = time.Now()
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, action, user_id, resource_type, resource_id, metadata, ip_address, timestamp
		FROM audit_log
		WHERE timestamp BETWEEN $1 AND $2
		ORDER BY timestamp DESC
	`, startDate, endDate)
	if err != nil {
		h.logger.Error("failed to get audit log", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	userID, _ := auth.GetUserID(r.Context())
	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "EXPORT_AUDIT_LOG",
		UserID:       &userID,
		ResourceType: "export",
		Metadata:     map[string]interface{}{"start_date": startDate, "end_date": endDate},
	})

	filename := fmt.Sprintf("audit_%s.csv", time.Now().Format("20060102_150405"))
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	writer := csv.NewWriter(w)
	defer writer.Flush()

	header := []string{"ID", "Action", "Actor ID", "Entity Type", "Entity ID", "Details", "IP Address", "Timestamp"}
	writer.Write(header)

	for rows.Next() {
		var id uuid.UUID
		var action, resourceType string
		var userID, resourceID uuid.NullUUID
		var metadata sql.NullString
		var ipAddress sql.NullString
		var timestamp time.Time

		if err := rows.Scan(&id, &action, &userID, &resourceType, &resourceID, &metadata, &ipAddress, &timestamp); err != nil {
			continue
		}

		row := []string{
			id.String(), action, formatNullUUID(userID), resourceType, formatNullUUID(resourceID),
			metadata.String, ipAddress.String, timestamp.Format(time.RFC3339),
		}
		writer.Write(row)
	}
}

// ============================================================================
// HELPER METHODS
// ============================================================================

func (h *ExportHandler) parseFilters(r *http.Request) ExportFilters {
	var filters ExportFilters

	if s := r.URL.Query().Get("start_date"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			filters.StartDate = &t
		}
	}

	if s := r.URL.Query().Get("end_date"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			endOfDay := t.Add(24*time.Hour - time.Second)
			filters.EndDate = &endOfDay
		}
	}

	if s := r.URL.Query().Get("asset_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			filters.AssetID = &id
		}
	}

	if s := r.URL.Query().Get("technician_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			filters.TechnicianID = &id
		}
	}

	filters.Status = r.URL.Query().Get("status")

	return filters
}

func (h *ExportHandler) getInspectionsForExport(ctx context.Context, filters ExportFilters) ([]InspectionExport, error) {
	query := `
		SELECT 
			i.id, i.asset_id, a.name, COALESCE(a.serial_number, ''),
			i.technician_id, u.email,
			i.template_id, t.name,
			i.status, '', i.submitted_location_lat, i.submitted_location_lng,
			i.started_at, i.completed_at, i.synced_at,
			COUNT(ii.id) as item_count,
			COUNT(CASE WHEN ii.is_pass = true THEN 1 END) as passed_count,
			COUNT(CASE WHEN ii.is_pass = false THEN 1 END) as failed_count
		FROM inspections i
		JOIN assets a ON a.id = i.asset_id
		JOIN users u ON u.id = i.technician_id
		LEFT JOIN inspection_templates t ON t.id = i.template_id
		LEFT JOIN inspection_items ii ON ii.inspection_id = i.id
		WHERE 1=1
	`

	var args []interface{}
	argNum := 1

	if filters.StartDate != nil {
		query += fmt.Sprintf(" AND i.started_at >= $%d", argNum)
		args = append(args, *filters.StartDate)
		argNum++
	}

	if filters.EndDate != nil {
		query += fmt.Sprintf(" AND i.started_at <= $%d", argNum)
		args = append(args, *filters.EndDate)
		argNum++
	}

	if filters.AssetID != nil {
		query += fmt.Sprintf(" AND i.asset_id = $%d", argNum)
		args = append(args, *filters.AssetID)
		argNum++
	}

	if filters.TechnicianID != nil {
		query += fmt.Sprintf(" AND i.technician_id = $%d", argNum)
		args = append(args, *filters.TechnicianID)
		argNum++
	}

	if filters.Status != "" {
		query += fmt.Sprintf(" AND i.status = $%d", argNum)
		args = append(args, filters.Status)
		argNum++
	}

	query += `
		GROUP BY i.id, a.name, a.serial_number, u.email, t.name
		ORDER BY i.started_at DESC
	`

	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var inspections []InspectionExport
	for rows.Next() {
		var insp InspectionExport
		var templateID uuid.NullUUID
		var templateName sql.NullString
		var notes sql.NullString
		var lat, lng sql.NullFloat64

		if err := rows.Scan(
			&insp.ID, &insp.AssetID, &insp.AssetName, &insp.AssetLocation,
			&insp.TechnicianID, &insp.TechnicianName,
			&templateID, &templateName,
			&insp.Status, &notes, &lat, &lng,
			&insp.StartedAt, &insp.CompletedAt, &insp.SyncedAt,
			&insp.ItemCount, &insp.PassedCount, &insp.FailedCount,
		); err != nil {
			return nil, err
		}

		if templateID.Valid {
			insp.TemplateID = &templateID.UUID
		}
		if templateName.Valid {
			insp.TemplateName = &templateName.String
		}
		if notes.Valid {
			insp.Notes = &notes.String
		}
		if lat.Valid {
			insp.Latitude = &lat.Float64
		}
		if lng.Valid {
			insp.Longitude = &lng.Float64
		}

		inspections = append(inspections, insp)
	}

	return inspections, rows.Err()
}

func (h *ExportHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *ExportHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

// Format helpers
func ptrString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func formatFloat(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'f', 6, 64)
}

func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

func formatNullTime(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format(time.RFC3339)
}

func formatNullUUID(u uuid.NullUUID) string {
	if !u.Valid {
		return ""
	}
	return u.UUID.String()
}

// uuid.NullUUID helper for scanning
type NullUUID = uuid.NullUUID

// Ensure strings package is used
var _ = strings.TrimSpace

// ============================================================================
// GET /v1/audit - List audit log entries (JSON)
// ============================================================================

func (h *ExportHandler) ListAuditLog(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, action, user_id, resource_type, resource_id, metadata, ip_address, timestamp
		FROM audit_log
		ORDER BY timestamp DESC
		LIMIT $1
	`, limit)
	if err != nil {
		h.logger.Error("failed to get audit log", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	type AuditEntry struct {
		ID           uuid.UUID              `json:"id"`
		Action       string                 `json:"action"`
		UserID       *string                `json:"user_id"`
		ResourceType string                 `json:"resource_type"`
		ResourceID   *string                `json:"resource_id"`
		Metadata     map[string]interface{} `json:"metadata"`
		IPAddress    *string                `json:"ip_address"`
		Timestamp    time.Time              `json:"timestamp"`
	}

	var entries []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var userID, resourceID uuid.NullUUID
		var metadata sql.NullString
		var ipAddress sql.NullString

		if err := rows.Scan(&e.ID, &e.Action, &userID, &e.ResourceType, &resourceID, &metadata, &ipAddress, &e.Timestamp); err != nil {
			continue
		}

		if userID.Valid {
			s := userID.UUID.String()
			e.UserID = &s
		}
		if resourceID.Valid {
			s := resourceID.UUID.String()
			e.ResourceID = &s
		}
		if ipAddress.Valid {
			e.IPAddress = &ipAddress.String
		}
		if metadata.Valid {
			json.Unmarshal([]byte(metadata.String), &e.Metadata)
		}

		entries = append(entries, e)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"entries": entries,
		"count":   len(entries),
	})
}

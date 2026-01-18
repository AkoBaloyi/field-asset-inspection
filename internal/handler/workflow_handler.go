package handler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/attestation"
	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/evidence"
	"github.com/yourorg/field-asset-inspection/internal/policy"
)

// ============================================================================
// WORKFLOW HANDLER - End-to-End Operations
// Intake → Triage → Execution → Verification → Closure
// ============================================================================

type WorkflowHandler struct {
	db                 *sql.DB
	logger             *slog.Logger
	auditLogger        *audit.Logger
	attestationService attestation.ServiceInterface
	evidenceService    evidence.ServiceInterface
	policyEngine       policy.PolicyEngineInterface
	separationService  policy.SeparationServiceInterface
}

func NewWorkflowHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger) *WorkflowHandler {
	return &WorkflowHandler{db: db, logger: logger, auditLogger: auditLogger}
}

// NewWorkflowHandlerWithAttestation creates a new workflow handler with attestation service.
func NewWorkflowHandlerWithAttestation(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, attService attestation.ServiceInterface) *WorkflowHandler {
	return &WorkflowHandler{
		db:                 db,
		logger:             logger,
		auditLogger:        auditLogger,
		attestationService: attService,
	}
}

// SetAttestationService sets the attestation service for the handler.
func (h *WorkflowHandler) SetAttestationService(service attestation.ServiceInterface) {
	h.attestationService = service
}

// SetEvidenceService sets the evidence quality service for the handler.
func (h *WorkflowHandler) SetEvidenceService(service evidence.ServiceInterface) {
	h.evidenceService = service
}

// SetPolicyEngine sets the policy engine for the handler.
func (h *WorkflowHandler) SetPolicyEngine(engine policy.PolicyEngineInterface) {
	h.policyEngine = engine
}

// SetSeparationService sets the separation service for the handler.
func (h *WorkflowHandler) SetSeparationService(service policy.SeparationServiceInterface) {
	h.separationService = service
}

// ============================================================================
// PHASE 1: PROBLEM INTAKE (Reporter Role)
// ============================================================================

type CreateTicketRequest struct {
	Source             string   `json:"source"` // CALL_CENTER, IOT_ALERT, MANUAL, CLIENT_PORTAL
	AssetID            string   `json:"asset_id"`
	ProblemCategory    string   `json:"problem_category"`
	ProblemDescription string   `json:"problem_description"`
	Severity           string   `json:"severity"` // LOW, MEDIUM, HIGH, CRITICAL
	EvidenceText       string   `json:"evidence_text"`
	EvidencePhotos     []string `json:"evidence_photos"` // URLs
	ReporterName       string   `json:"reporter_name"`
	ReporterContact    string   `json:"reporter_contact"`
}

type TicketResponse struct {
	ID                 uuid.UUID  `json:"id"`
	TraceID            string     `json:"trace_id"`
	Source             string     `json:"source"`
	AssetID            uuid.UUID  `json:"asset_id"`
	AssetName          string     `json:"asset_name,omitempty"`
	ProblemCategory    string     `json:"problem_category"`
	ProblemDescription string     `json:"problem_description"`
	Severity           string     `json:"severity"`
	Status             string     `json:"status"`
	EvidenceHash       string     `json:"evidence_hash,omitempty"`
	ReportedAt         time.Time  `json:"reported_at"`
	ReportedBy         *uuid.UUID `json:"reported_by,omitempty"`
	ReporterName       string     `json:"reporter_name,omitempty"`
}

// POST /v1/tickets - Create problem ticket (Reporter, Dispatcher, Admin)
func (h *WorkflowHandler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	// Validate role
	if role != "ADMIN" && role != "DISPATCHER" && role != "REPORTER" {
		h.respondError(w, http.StatusForbidden, "only reporters, dispatchers, or admins can create tickets")
		return
	}

	var req CreateTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate required fields
	if req.AssetID == "" || req.ProblemCategory == "" || req.ProblemDescription == "" || req.Severity == "" {
		h.respondError(w, http.StatusBadRequest, "asset_id, problem_category, problem_description, and severity are required")
		return
	}

	assetID, err := uuid.Parse(req.AssetID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid asset_id")
		return
	}

	// Validate asset exists
	var assetExists bool
	h.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM assets WHERE id = $1 AND is_active = true)", assetID).Scan(&assetExists)
	if !assetExists {
		h.respondError(w, http.StatusBadRequest, "asset not found")
		return
	}

	// Validate source
	validSources := map[string]bool{"CALL_CENTER": true, "IOT_ALERT": true, "MANUAL": true, "CLIENT_PORTAL": true, "SCHEDULED": true}
	if req.Source == "" {
		req.Source = "MANUAL"
	}
	if !validSources[req.Source] {
		h.respondError(w, http.StatusBadRequest, "invalid source")
		return
	}

	// Validate severity
	validSeverities := map[string]bool{"LOW": true, "MEDIUM": true, "HIGH": true, "CRITICAL": true}
	if !validSeverities[req.Severity] {
		h.respondError(w, http.StatusBadRequest, "invalid severity")
		return
	}

	// Calculate evidence hash
	evidenceData := req.EvidenceText
	for _, photo := range req.EvidencePhotos {
		evidenceData += photo
	}
	hash := sha256.Sum256([]byte(evidenceData))
	evidenceHash := hex.EncodeToString(hash[:])

	// Prepare evidence photos JSON
	photosJSON, _ := json.Marshal(req.EvidencePhotos)

	ticketID := uuid.New()

	// Insert ticket
	var traceID string
	err = h.db.QueryRowContext(ctx, `
		INSERT INTO problem_tickets (
			id, source, reported_by, reporter_name, reporter_contact,
			asset_id, problem_category, problem_description, severity,
			evidence_text, evidence_photos, evidence_hash, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'OPEN')
		RETURNING trace_id
	`,
		ticketID, req.Source, userID, req.ReporterName, req.ReporterContact,
		assetID, req.ProblemCategory, req.ProblemDescription, req.Severity,
		req.EvidenceText, photosJSON, evidenceHash,
	).Scan(&traceID)

	if err != nil {
		h.logger.Error("failed to create ticket", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create ticket")
		return
	}

	// Log state transition
	h.logStateTransition(ctx, ticketID, "", "OPEN", userID, role, "Ticket created")

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "TICKET_CREATED",
		ResourceType: "ticket",
		ResourceID:   &ticketID,
		NewValues: map[string]interface{}{
			"trace_id":      traceID,
			"asset_id":      assetID,
			"severity":      req.Severity,
			"evidence_hash": evidenceHash,
		},
	})

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"id":            ticketID,
		"trace_id":      traceID,
		"status":        "OPEN",
		"evidence_hash": evidenceHash,
		"message":       "ticket created successfully",
	})
}

// GET /v1/tickets - List tickets (role-based filtering)
func (h *WorkflowHandler) ListTickets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	role, _ := auth.GetUserRole(ctx)
	userID, _ := auth.GetUserID(ctx)

	query := `
		SELECT t.id, t.trace_id, t.source, t.asset_id, a.name,
		       t.problem_category, t.problem_description, t.severity,
		       t.status, t.evidence_hash, t.reported_at, t.reported_by, t.reporter_name
		FROM problem_tickets t
		JOIN assets a ON a.id = t.asset_id
		WHERE 1=1
	`
	args := []interface{}{}
	argIdx := 1

	// Filter by status
	if status := r.URL.Query().Get("status"); status != "" {
		query += fmt.Sprintf(" AND t.status = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}

	// Filter by severity
	if severity := r.URL.Query().Get("severity"); severity != "" {
		query += fmt.Sprintf(" AND t.severity = $%d", argIdx)
		args = append(args, severity)
		argIdx++
	}

	// Reporters only see their own tickets
	if role == "REPORTER" {
		query += fmt.Sprintf(" AND t.reported_by = $%d", argIdx)
		args = append(args, userID)
		argIdx++
	}

	query += " ORDER BY t.reported_at DESC LIMIT 100"

	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		h.logger.Error("failed to list tickets", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	var tickets []TicketResponse
	for rows.Next() {
		var t TicketResponse
		var reportedBy uuid.NullUUID
		var reporterName, evidenceHash sql.NullString

		err := rows.Scan(
			&t.ID, &t.TraceID, &t.Source, &t.AssetID, &t.AssetName,
			&t.ProblemCategory, &t.ProblemDescription, &t.Severity,
			&t.Status, &evidenceHash, &t.ReportedAt, &reportedBy, &reporterName,
		)
		if err != nil {
			continue
		}

		if reportedBy.Valid {
			t.ReportedBy = &reportedBy.UUID
		}
		t.ReporterName = reporterName.String
		t.EvidenceHash = evidenceHash.String

		tickets = append(tickets, t)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"tickets": tickets,
		"count":   len(tickets),
	})
}

// GET /v1/tickets/{id} - Get ticket details
func (h *WorkflowHandler) GetTicket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := chi.URLParam(r, "id")
	ticketID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid ticket id")
		return
	}

	var t TicketResponse
	var reportedBy uuid.NullUUID
	var reporterName, evidenceHash sql.NullString

	err = h.db.QueryRowContext(ctx, `
		SELECT t.id, t.trace_id, t.source, t.asset_id, a.name,
		       t.problem_category, t.problem_description, t.severity,
		       t.status, t.evidence_hash, t.reported_at, t.reported_by, t.reporter_name
		FROM problem_tickets t
		JOIN assets a ON a.id = t.asset_id
		WHERE t.id = $1
	`, ticketID).Scan(
		&t.ID, &t.TraceID, &t.Source, &t.AssetID, &t.AssetName,
		&t.ProblemCategory, &t.ProblemDescription, &t.Severity,
		&t.Status, &evidenceHash, &t.ReportedAt, &reportedBy, &reporterName,
	)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	if reportedBy.Valid {
		t.ReportedBy = &reportedBy.UUID
	}
	t.ReporterName = reporterName.String
	t.EvidenceHash = evidenceHash.String

	h.respondJSON(w, http.StatusOK, t)
}

// ============================================================================
// PHASE 2: TRIAGE & ASSIGNMENT (Dispatcher Role)
// ============================================================================

type TriageTicketRequest struct {
	Priority        int    `json:"priority"` // 1-5 (1=highest)
	InternalNotes   string `json:"internal_notes"`
	ValidationNotes string `json:"validation_notes"`
	Declaration     string `json:"declaration"` // Attestation declaration (required)
}

// POST /v1/tickets/{id}/triage - Dispatcher triages ticket
// Requires attestation declaration confirming the triage decision.
func (h *WorkflowHandler) TriageTicket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	if role != "ADMIN" && role != "DISPATCHER" {
		h.respondError(w, http.StatusForbidden, "only dispatchers or admins can triage tickets")
		return
	}

	idStr := chi.URLParam(r, "id")
	ticketID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid ticket id")
		return
	}

	var req TriageTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate priority
	if req.Priority < 1 || req.Priority > 5 {
		req.Priority = 3
	}

	// Require attestation declaration
	if h.attestationService != nil && req.Declaration == "" {
		h.respondError(w, http.StatusBadRequest, "attestation declaration is required for triage")
		return
	}

	// Get current status
	var currentStatus string
	err = h.db.QueryRowContext(ctx, "SELECT status FROM problem_tickets WHERE id = $1", ticketID).Scan(&currentStatus)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if currentStatus != "OPEN" {
		h.respondError(w, http.StatusConflict, "ticket must be in OPEN status to triage")
		return
	}

	// Get actor name for attestation
	var actorName string
	h.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id = $1", userID).Scan(&actorName)

	// Calculate hash of triage decision
	type TriageSnapshot struct {
		Priority        int    `json:"priority"`
		InternalNotes   string `json:"internal_notes"`
		ValidationNotes string `json:"validation_notes"`
	}
	snapshot := TriageSnapshot{
		Priority:        req.Priority,
		InternalNotes:   req.InternalNotes,
		ValidationNotes: req.ValidationNotes,
	}
	snapshotBytes, _ := json.Marshal(snapshot)
	hash := sha256.Sum256(snapshotBytes)
	dataHash := hex.EncodeToString(hash[:])

	// Create attestation if service is available
	if h.attestationService != nil {
		_, err = h.attestationService.RequireAttestation(ctx, attestation.CreateAttestationRequest{
			ActionType:   attestation.ActionTriage,
			ActorID:      userID,
			ActorName:    actorName,
			ActorRole:    role,
			Declaration:  req.Declaration,
			ResourceType: attestation.ResourceTicket,
			ResourceID:   ticketID,
			IPAddress:    r.RemoteAddr,
			DataHash:     dataHash,
		})
		if err != nil {
			h.logger.Error("failed to create attestation", "error", err)
			h.respondError(w, http.StatusInternalServerError, "failed to create attestation")
			return
		}
	}

	// Update status to TRIAGED
	_, err = h.db.ExecContext(ctx, `
		UPDATE problem_tickets SET status = 'TRIAGED' WHERE id = $1
	`, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to update ticket")
		return
	}

	// Log state transition
	h.logStateTransition(ctx, ticketID, "OPEN", "TRIAGED", userID, role, req.ValidationNotes)

	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "TICKET_TRIAGED",
		ResourceType: "ticket",
		ResourceID:   &ticketID,
		NewValues:    map[string]interface{}{"priority": req.Priority},
	})

	h.respondJSON(w, http.StatusOK, map[string]string{
		"message": "ticket triaged successfully",
		"status":  "TRIAGED",
	})
}

type AssignTicketRequest struct {
	TechnicianID       string `json:"technician_id"`
	Priority           int    `json:"priority"`
	SLAHours           int    `json:"sla_hours"`
	RequiredSkillLevel string `json:"required_skill_level"`
	AssignmentReason   string `json:"assignment_reason"`
	InternalNotes      string `json:"internal_notes"`
	Declaration        string `json:"declaration"` // Attestation declaration (required)
}

// POST /v1/tickets/{id}/assign - Dispatcher assigns ticket to technician
// Requires attestation declaration confirming the assignment decision.
func (h *WorkflowHandler) AssignTicket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	if role != "ADMIN" && role != "DISPATCHER" {
		h.respondError(w, http.StatusForbidden, "only dispatchers or admins can assign tickets")
		return
	}

	idStr := chi.URLParam(r, "id")
	ticketID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid ticket id")
		return
	}

	var req AssignTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	technicianID, err := uuid.Parse(req.TechnicianID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid technician_id")
		return
	}

	// Require attestation declaration
	if h.attestationService != nil && req.Declaration == "" {
		h.respondError(w, http.StatusBadRequest, "attestation declaration is required for assignment")
		return
	}

	// Validate technician exists and is active
	var techRole string
	err = h.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id = $1 AND is_active = true", technicianID).Scan(&techRole)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusBadRequest, "technician not found or inactive")
		return
	}
	if techRole != "TECHNICIAN" {
		h.respondError(w, http.StatusBadRequest, "user is not a technician")
		return
	}

	// Get current status
	var currentStatus string
	var assetID uuid.UUID
	err = h.db.QueryRowContext(ctx, "SELECT status, asset_id FROM problem_tickets WHERE id = $1", ticketID).Scan(&currentStatus, &assetID)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if currentStatus != "TRIAGED" && currentStatus != "ASSIGNED" {
		h.respondError(w, http.StatusConflict, "ticket must be in TRIAGED or ASSIGNED status")
		return
	}

	// Default SLA
	if req.SLAHours <= 0 {
		req.SLAHours = 24
	}
	slaDeadline := time.Now().Add(time.Duration(req.SLAHours) * time.Hour)

	// Get actor name for attestation
	var actorName string
	h.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id = $1", userID).Scan(&actorName)

	// Calculate hash of assignment decision
	type AssignSnapshot struct {
		TechnicianID       string `json:"technician_id"`
		Priority           int    `json:"priority"`
		SLAHours           int    `json:"sla_hours"`
		RequiredSkillLevel string `json:"required_skill_level"`
		AssignmentReason   string `json:"assignment_reason"`
		InternalNotes      string `json:"internal_notes"`
	}
	snapshot := AssignSnapshot{
		TechnicianID:       req.TechnicianID,
		Priority:           req.Priority,
		SLAHours:           req.SLAHours,
		RequiredSkillLevel: req.RequiredSkillLevel,
		AssignmentReason:   req.AssignmentReason,
		InternalNotes:      req.InternalNotes,
	}
	snapshotBytes, _ := json.Marshal(snapshot)
	hash := sha256.Sum256(snapshotBytes)
	dataHash := hex.EncodeToString(hash[:])

	// Create attestation if service is available
	if h.attestationService != nil {
		_, err = h.attestationService.RequireAttestation(ctx, attestation.CreateAttestationRequest{
			ActionType:   attestation.ActionAssign,
			ActorID:      userID,
			ActorName:    actorName,
			ActorRole:    role,
			Declaration:  req.Declaration,
			ResourceType: attestation.ResourceTicket,
			ResourceID:   ticketID,
			IPAddress:    r.RemoteAddr,
			DataHash:     dataHash,
		})
		if err != nil {
			h.logger.Error("failed to create attestation", "error", err)
			h.respondError(w, http.StatusInternalServerError, "failed to create attestation")
			return
		}
	}

	// Start transaction
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Deactivate previous assignments
	tx.ExecContext(ctx, `
		UPDATE ticket_assignments SET is_active = false WHERE ticket_id = $1 AND is_active = true
	`, ticketID)

	// Create assignment
	assignmentID := uuid.New()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO ticket_assignments (
			id, ticket_id, assigned_by, assigned_to, priority,
			sla_deadline, required_skill_level, assignment_reason, internal_notes
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`,
		assignmentID, ticketID, userID, technicianID, req.Priority,
		slaDeadline, req.RequiredSkillLevel, req.AssignmentReason, req.InternalNotes,
	)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to create assignment")
		return
	}

	// Create work order
	workOrderID := uuid.New()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO work_orders (id, ticket_id, assignment_id, status, dispatcher_notes)
		VALUES ($1, $2, $3, 'PENDING', $4)
	`, workOrderID, ticketID, assignmentID, req.InternalNotes)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to create work order")
		return
	}

	// Update ticket status
	_, err = tx.ExecContext(ctx, `UPDATE problem_tickets SET status = 'ASSIGNED' WHERE id = $1`, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to update ticket")
		return
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	// Log state transition
	h.logStateTransition(ctx, ticketID, currentStatus, "ASSIGNED", userID, role, req.AssignmentReason)

	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "TICKET_ASSIGNED",
		ResourceType: "ticket",
		ResourceID:   &ticketID,
		NewValues: map[string]interface{}{
			"technician_id": technicianID,
			"sla_deadline":  slaDeadline,
			"work_order_id": workOrderID,
		},
	})

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":       "ticket assigned successfully",
		"assignment_id": assignmentID,
		"work_order_id": workOrderID,
		"sla_deadline":  slaDeadline,
	})
}

// ============================================================================
// PHASE 3: TECHNICIAN EXECUTION
// ============================================================================

// GET /v1/my-work - Technician views assigned work (cannot see dispatcher notes)
func (h *WorkflowHandler) GetMyWork(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	if role != "TECHNICIAN" && role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "only technicians can view their work")
		return
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT wo.id, wo.ticket_id, wo.status, wo.started_at, wo.completed_at,
		       t.trace_id, t.problem_category, t.problem_description, t.severity,
		       a.id, a.name, a.serial_number, a.location_lat, a.location_lng,
		       ta.priority, ta.sla_deadline, ta.required_skill_level
		FROM work_orders wo
		JOIN ticket_assignments ta ON ta.id = wo.assignment_id
		JOIN problem_tickets t ON t.id = wo.ticket_id
		JOIN assets a ON a.id = t.asset_id
		WHERE ta.assigned_to = $1 AND ta.is_active = true
		ORDER BY ta.priority ASC, ta.sla_deadline ASC
	`, userID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type WorkItem struct {
		WorkOrderID        uuid.UUID  `json:"work_order_id"`
		TicketID           uuid.UUID  `json:"ticket_id"`
		TraceID            string     `json:"trace_id"`
		Status             string     `json:"status"`
		StartedAt          *time.Time `json:"started_at,omitempty"`
		CompletedAt        *time.Time `json:"completed_at,omitempty"`
		ProblemCategory    string     `json:"problem_category"`
		ProblemDescription string     `json:"problem_description"`
		Severity           string     `json:"severity"`
		AssetID            uuid.UUID  `json:"asset_id"`
		AssetName          string     `json:"asset_name"`
		AssetSerial        string     `json:"asset_serial"`
		AssetLat           *float64   `json:"asset_lat,omitempty"`
		AssetLng           *float64   `json:"asset_lng,omitempty"`
		Priority           int        `json:"priority"`
		SLADeadline        time.Time  `json:"sla_deadline"`
		RequiredSkill      *string    `json:"required_skill,omitempty"`
	}

	var items []WorkItem
	for rows.Next() {
		var item WorkItem
		var lat, lng sql.NullFloat64
		var skill sql.NullString

		err := rows.Scan(
			&item.WorkOrderID, &item.TicketID, &item.Status, &item.StartedAt, &item.CompletedAt,
			&item.TraceID, &item.ProblemCategory, &item.ProblemDescription, &item.Severity,
			&item.AssetID, &item.AssetName, &item.AssetSerial, &lat, &lng,
			&item.Priority, &item.SLADeadline, &skill,
		)
		if err != nil {
			continue
		}

		if lat.Valid {
			item.AssetLat = &lat.Float64
		}
		if lng.Valid {
			item.AssetLng = &lng.Float64
		}
		if skill.Valid {
			item.RequiredSkill = &skill.String
		}

		items = append(items, item)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"work_items": items,
		"count":      len(items),
	})
}

// POST /v1/work-orders/{id}/start - Technician starts work
// Implements: Requirements 9.3 (job locking), 9.4 (concurrent start prevention)
func (h *WorkflowHandler) StartWork(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	idStr := chi.URLParam(r, "id")
	workOrderID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid work order id")
		return
	}

	// Verify technician is assigned
	var ticketID uuid.UUID
	var assignedTo uuid.UUID
	var woStatus string
	var lockedBy uuid.NullUUID
	err = h.db.QueryRowContext(ctx, `
		SELECT wo.ticket_id, ta.assigned_to, wo.status, wo.locked_by
		FROM work_orders wo
		JOIN ticket_assignments ta ON ta.id = wo.assignment_id
		WHERE wo.id = $1 AND ta.is_active = true
	`, workOrderID).Scan(&ticketID, &assignedTo, &woStatus, &lockedBy)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "work order not found")
		return
	}

	if role == "TECHNICIAN" && assignedTo != userID {
		h.respondError(w, http.StatusForbidden, "you are not assigned to this work order")
		return
	}

	if woStatus != "PENDING" {
		h.respondError(w, http.StatusConflict, "work order already started")
		return
	}

	// Check if job is already locked by another technician (Requirement 9.4)
	if lockedBy.Valid && lockedBy.UUID != userID {
		h.respondError(w, http.StatusConflict, "job is locked by another technician")
		return
	}

	// Start transaction with serializable isolation for concurrent start prevention
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Double-check status and lock within transaction (Requirement 9.4 - concurrent start prevention)
	var currentStatus string
	var currentLockedBy uuid.NullUUID
	err = tx.QueryRowContext(ctx, `
		SELECT status, locked_by FROM work_orders WHERE id = $1 FOR UPDATE
	`, workOrderID).Scan(&currentStatus, &currentLockedBy)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to lock work order")
		return
	}

	if currentStatus != "PENDING" {
		h.respondError(w, http.StatusConflict, "work order already started by another technician")
		return
	}

	if currentLockedBy.Valid && currentLockedBy.UUID != userID {
		h.respondError(w, http.StatusConflict, "job is locked by another technician")
		return
	}

	now := time.Now()

	// Lock the job to this technician and start work (Requirement 9.3)
	_, err = tx.ExecContext(ctx, `
		UPDATE work_orders 
		SET status = 'IN_PROGRESS', started_at = $1, locked_by = $2, locked_at = $3 
		WHERE id = $4
	`, now, userID, now, workOrderID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to start work order")
		return
	}

	_, err = tx.ExecContext(ctx, `UPDATE problem_tickets SET status = 'IN_PROGRESS' WHERE id = $1`, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to update ticket")
		return
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit - job may have been started by another technician")
		return
	}

	h.logStateTransition(ctx, ticketID, "ASSIGNED", "IN_PROGRESS", userID, role, "Work started - job locked to technician")

	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "WORK_STARTED",
		ResourceType: "work_order",
		ResourceID:   &workOrderID,
		NewValues: map[string]interface{}{
			"locked_by":  userID,
			"locked_at":  now,
			"started_at": now,
		},
	})

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":    "work started - job locked to you",
		"started_at": now,
		"locked_by":  userID,
	})
}

type SubmitInspectionRequest struct {
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	Notes       string    `json:"notes"`
	Photos      []struct {
		URL  string `json:"url"`
		Hash string `json:"hash"`
	} `json:"photos"`
	VideoURL    string `json:"video_url,omitempty"`
	Declaration string `json:"declaration"` // Attestation declaration (required)
	Items       []struct {
		CheckName string `json:"check_name"`
		IsPass    bool   `json:"is_pass"`
		Notes     string `json:"notes,omitempty"`
		PhotoURL  string `json:"photo_url,omitempty"`
	} `json:"items"`
}

// POST /v1/work-orders/{id}/submit - Technician submits inspection (IMMUTABLE)
// Requires attestation declaration confirming the inspection accuracy.
func (h *WorkflowHandler) SubmitInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	idStr := chi.URLParam(r, "id")
	workOrderID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid work order id")
		return
	}

	var req SubmitInspectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate minimum photos
	if len(req.Photos) < 3 {
		h.respondError(w, http.StatusBadRequest, "minimum 3 photos required")
		return
	}

	// Require attestation declaration
	if h.attestationService != nil && req.Declaration == "" {
		h.respondError(w, http.StatusBadRequest, "attestation declaration is required for inspection submission")
		return
	}

	// Verify technician is assigned
	var ticketID, assetID uuid.UUID
	var assignedTo uuid.UUID
	var woStatus string
	err = h.db.QueryRowContext(ctx, `
		SELECT wo.ticket_id, ta.assigned_to, wo.status, t.asset_id
		FROM work_orders wo
		JOIN ticket_assignments ta ON ta.id = wo.assignment_id
		JOIN problem_tickets t ON t.id = wo.ticket_id
		WHERE wo.id = $1 AND ta.is_active = true
	`, workOrderID).Scan(&ticketID, &assignedTo, &woStatus, &assetID)

	// Determine if this is a rework (Ticket status is REWORK)
	// If so, we allow submission even if WO is COMPLETED (or we should have reset WO to IN_PROGRESS)
	// For now, enforcing WO status IN_PROGRESS unless ticket is in REWORK.
	var ticketStatus string
	h.db.QueryRowContext(ctx, "SELECT status FROM problem_tickets WHERE id = $1", ticketID).Scan(&ticketStatus)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "work order not found")
		return
	}

	if role == "TECHNICIAN" && assignedTo != userID {
		h.respondError(w, http.StatusForbidden, "you are not assigned to this work order")
		return
	}

	if woStatus != "IN_PROGRESS" && ticketStatus != "REWORK" {
		h.respondError(w, http.StatusConflict, "work order must be in progress or in rework")
		return
	}

	// Get actor name for attestation
	var actorName string
	h.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id = $1", userID).Scan(&actorName)

	// Start transaction
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Create inspection
	inspectionID := uuid.New()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO inspections (
			id, asset_id, technician_id, started_at, completed_at, synced_at,
			status, submitted_location_lat, submitted_location_lng,
			photo_count, video_url, created_by, version
		) VALUES ($1, $2, $3, $4, $5, NOW(), 'SYNCED', $6, $7, $8, $9, $3, 1)
	`,
		inspectionID, assetID, userID, req.StartedAt, req.CompletedAt,
		req.Latitude, req.Longitude, len(req.Photos), req.VideoURL,
	)
	if err != nil {
		h.logger.Error("failed to create inspection", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create inspection")
		return
	}

	// Insert items
	for i, item := range req.Items {
		itemID := uuid.New()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO inspection_items (id, inspection_id, check_name, is_pass, notes, photo_url, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, itemID, inspectionID, item.CheckName, item.IsPass, item.Notes, item.PhotoURL, i)
		if err != nil {
			h.logger.Error("failed to create item", "error", err)
		}
	}

	// Update work order
	now := time.Now()
	_, err = tx.ExecContext(ctx, `
		UPDATE work_orders SET status = 'COMPLETED', inspection_id = $1, completed_at = $2
		WHERE id = $3
	`, inspectionID, now, workOrderID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to update work order")
		return
	}

	// Update ticket status to PENDING_REVIEW
	_, err = tx.ExecContext(ctx, `UPDATE problem_tickets SET status = 'PENDING_REVIEW' WHERE id = $1`, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to update ticket")
		return
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	// Calculate hash of the inspection data for attestation
	// Create a snapshot struct excluding the declaration itself
	type InspectionSnapshot struct {
		StartedAt   time.Time   `json:"started_at"`
		CompletedAt time.Time   `json:"completed_at"`
		Latitude    float64     `json:"latitude"`
		Longitude   float64     `json:"longitude"`
		Notes       string      `json:"notes"`
		Items       interface{} `json:"items"`
		Photos      interface{} `json:"photos"`
	}
	snapshot := InspectionSnapshot{
		StartedAt:   req.StartedAt,
		CompletedAt: req.CompletedAt,
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
		Notes:       req.Notes,
		Items:       req.Items,
		Photos:      req.Photos,
	}
	snapshotBytes, _ := json.Marshal(snapshot)
	hash := sha256.Sum256(snapshotBytes)
	dataHash := hex.EncodeToString(hash[:])

	// Create attestation if service is available (after successful commit)
	var attestationID uuid.UUID
	if h.attestationService != nil {
		attest, err := h.attestationService.RequireAttestation(ctx, attestation.CreateAttestationRequest{
			ActionType:   attestation.ActionSubmit,
			ActorID:      userID,
			ActorName:    actorName,
			ActorRole:    role,
			Declaration:  req.Declaration,
			ResourceType: attestation.ResourceInspection,
			ResourceID:   inspectionID,
			IPAddress:    r.RemoteAddr,
			DataHash:     dataHash,
		})
		if err != nil {
			h.logger.Error("failed to create attestation", "error", err)
			// Note: inspection is already committed, log the error but don't fail
		} else {
			attestationID = attest.ID
		}
	}

	// Create Immutable Version Record (Enterprise Hardening)
	if attestationID != uuid.Nil {
		// Use a separate transaction or connection for the version to ensure it captures the state
		// Ideally part of the main tx, but we needed attestation ID which comes from service (which might use its own tx).
		// Assuming service is transactional or we can append here.
		// Since attestation is already created, we can insert version now.
		versionID := uuid.New()
		_, err = h.db.ExecContext(ctx, `
			INSERT INTO inspection_versions (
				id, inspection_id, version_number, data_snapshot, created_by, attestation_id
			) VALUES ($1, $2, $3, $4, $5, $6)
		`, versionID, inspectionID, 1, snapshotBytes, userID, attestationID)
		if err != nil {
			h.logger.Error("failed to create inspection version", "error", err)
		}
	}

	// Check inspection duration policy
	// Implements: Requirement 5.1 (flag inspections completed faster than minimum duration)
	if h.policyEngine != nil {
		policyConfig, err := h.policyEngine.GetConfig(ctx, nil)
		if err != nil {
			h.logger.Warn("failed to get policy config", "error", err)
		} else if policyConfig != nil {
			durationInput := policy.InspectionDurationInput{
				InspectionID: inspectionID,
				TechnicianID: userID,
				StartTime:    req.StartedAt,
				EndTime:      req.CompletedAt,
			}
			durationResult := h.policyEngine.CheckInspectionDuration(ctx, durationInput, policyConfig)
			if !durationResult.Passed {
				// Record the violation - requires justification but doesn't block
				_, violationErr := h.policyEngine.ExecuteOutcome(ctx, durationResult, userID, "inspection", inspectionID, "")
				if violationErr != nil {
					h.logger.Error("failed to record policy violation", "error", violationErr)
				} else {
					h.logger.Info("policy violation recorded",
						"type", durationResult.ViolationType,
						"outcome", durationResult.Outcome,
						"inspection_id", inspectionID)
				}
			}
		}
	}

	h.logStateTransition(ctx, ticketID, "IN_PROGRESS", "PENDING_REVIEW", userID, role, "Inspection submitted")

	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "INSPECTION_SUBMITTED",
		ResourceType: "inspection",
		ResourceID:   &inspectionID,
		NewValues: map[string]interface{}{
			"work_order_id": workOrderID,
			"photo_count":   len(req.Photos),
			"item_count":    len(req.Items),
		},
	})

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"message":       "inspection submitted - awaiting engineering review",
		"inspection_id": inspectionID,
		"status":        "PENDING_REVIEW",
	})
}

// ============================================================================
// PHASE 4: ENGINEERING VERIFICATION
// ============================================================================

// GET /v1/reviews/pending - Engineer views pending reviews
func (h *WorkflowHandler) GetPendingReviews(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	role, _ := auth.GetUserRole(ctx)

	if role != "ADMIN" && role != "ENGINEER" {
		h.respondError(w, http.StatusForbidden, "only engineers or admins can view pending reviews")
		return
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT wo.id, wo.ticket_id, wo.inspection_id, wo.completed_at,
		       t.trace_id, t.problem_category, t.severity,
		       a.name, a.serial_number,
		       i.started_at, i.completed_at, i.photo_count,
		       u.email as technician_email,
		       ta.sla_deadline
		FROM work_orders wo
		JOIN problem_tickets t ON t.id = wo.ticket_id
		JOIN assets a ON a.id = t.asset_id
		JOIN inspections i ON i.id = wo.inspection_id
		JOIN ticket_assignments ta ON ta.id = wo.assignment_id
		JOIN users u ON u.id = ta.assigned_to
		WHERE t.status = 'PENDING_REVIEW'
		ORDER BY ta.sla_deadline ASC
	`)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type PendingReview struct {
		WorkOrderID     uuid.UUID  `json:"work_order_id"`
		TicketID        uuid.UUID  `json:"ticket_id"`
		InspectionID    uuid.UUID  `json:"inspection_id"`
		TraceID         string     `json:"trace_id"`
		ProblemCategory string     `json:"problem_category"`
		Severity        string     `json:"severity"`
		AssetName       string     `json:"asset_name"`
		AssetSerial     string     `json:"asset_serial"`
		InspStarted     time.Time  `json:"inspection_started"`
		InspCompleted   time.Time  `json:"inspection_completed"`
		PhotoCount      int        `json:"photo_count"`
		TechnicianEmail string     `json:"technician_email"`
		SLADeadline     time.Time  `json:"sla_deadline"`
		SubmittedAt     *time.Time `json:"submitted_at"`
	}

	var reviews []PendingReview
	for rows.Next() {
		var r PendingReview
		err := rows.Scan(
			&r.WorkOrderID, &r.TicketID, &r.InspectionID, &r.SubmittedAt,
			&r.TraceID, &r.ProblemCategory, &r.Severity,
			&r.AssetName, &r.AssetSerial,
			&r.InspStarted, &r.InspCompleted, &r.PhotoCount,
			&r.TechnicianEmail, &r.SLADeadline,
		)
		if err != nil {
			continue
		}
		reviews = append(reviews, r)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"pending_reviews": reviews,
		"count":           len(reviews),
	})
}

// Valid decision types for review (Requirement 16.1)
var ValidDecisionTypes = map[string]bool{
	"APPROVED":        true, // Approve
	"REJECTED":        true, // Reject
	"REWORK_REQUIRED": true, // Request Rework
	"ESCALATED":       true, // Escalate (additional option)
}

// Valid flag categories for review (Requirement 16.2)
var ValidFlagCategories = map[string]bool{
	"INSUFFICIENT_EVIDENCE":     true,
	"UNREALISTIC_TIMING":        true,
	"INCONSISTENT_MEASUREMENTS": true,
}

type SubmitReviewRequest struct {
	Decision            string   `json:"decision"` // APPROVED, REJECTED, REWORK_REQUIRED, ESCALATED
	CompletenessScore   int      `json:"completeness_score"`
	PhotoQualityScore   int      `json:"photo_quality_score"`
	MeasurementAccuracy int      `json:"measurement_accuracy_score"`
	TimeRealismScore    int      `json:"time_realism_score"`
	ReviewComments      string   `json:"review_comments"`
	RiskFlags           []string `json:"risk_flags"` // Must be valid flag categories
	ReworkReason        string   `json:"rework_reason,omitempty"`
	ReworkInstructions  string   `json:"rework_instructions,omitempty"`
	Declaration         string   `json:"declaration"`          // Attestation declaration (required)
	DisputeAcknowledged bool     `json:"dispute_acknowledged"` // Required if inspection has disputes (Requirement 17.4)
}

// POST /v1/work-orders/{id}/review - Engineer submits review
// Requires attestation declaration confirming the review decision.
func (h *WorkflowHandler) SubmitReview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	if role != "ADMIN" && role != "ENGINEER" {
		h.respondError(w, http.StatusForbidden, "only engineers or admins can submit reviews")
		return
	}

	idStr := chi.URLParam(r, "id")
	workOrderID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid work order id")
		return
	}

	var req SubmitReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate decision (Requirement 16.1)
	// Valid decisions: Approve, Reject, Request Rework (mapped to APPROVED, REJECTED, REWORK_REQUIRED)
	if !ValidDecisionTypes[req.Decision] {
		h.respondError(w, http.StatusBadRequest, "invalid decision - must be one of: APPROVED, REJECTED, REWORK_REQUIRED, ESCALATED")
		return
	}

	// Validate flag categories (Requirement 16.2)
	// Valid flags: INSUFFICIENT_EVIDENCE, UNREALISTIC_TIMING, INCONSISTENT_MEASUREMENTS
	for _, flag := range req.RiskFlags {
		if !ValidFlagCategories[flag] {
			h.respondError(w, http.StatusBadRequest, fmt.Sprintf("invalid flag category '%s' - must be one of: INSUFFICIENT_EVIDENCE, UNREALISTIC_TIMING, INCONSISTENT_MEASUREMENTS", flag))
			return
		}
	}

	// Rework requires reason
	if req.Decision == "REWORK_REQUIRED" && req.ReworkReason == "" {
		h.respondError(w, http.StatusBadRequest, "rework_reason required for REWORK_REQUIRED decision")
		return
	}

	// Require attestation declaration
	if h.attestationService != nil && req.Declaration == "" {
		h.respondError(w, http.StatusBadRequest, "attestation declaration is required for review submission")
		return
	}

	// Get work order details including technician who submitted the inspection
	var ticketID, inspectionID, technicianID uuid.UUID
	var ticketStatus string
	err = h.db.QueryRowContext(ctx, `
		SELECT wo.ticket_id, wo.inspection_id, t.status, i.technician_id
		FROM work_orders wo
		JOIN problem_tickets t ON t.id = wo.ticket_id
		JOIN inspections i ON i.id = wo.inspection_id
		WHERE wo.id = $1
	`, workOrderID).Scan(&ticketID, &inspectionID, &ticketStatus, &technicianID)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "work order not found")
		return
	}

	if ticketStatus != "PENDING_REVIEW" && ticketStatus != "REWORK" {
		h.respondError(w, http.StatusConflict, "ticket not in reviewable state")
		return
	}

	// Check dispute acknowledgment requirement (Requirement 17.4)
	// If inspection has disputes, require acknowledgment before accepting decision
	var disputeCount int
	err = h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM disputes WHERE inspection_id = $1
	`, inspectionID).Scan(&disputeCount)
	if err != nil && err != sql.ErrNoRows {
		h.logger.Warn("failed to check disputes", "error", err, "inspection_id", inspectionID)
		// Continue without blocking - dispute check is best effort
	}
	if disputeCount > 0 && !req.DisputeAcknowledged {
		h.respondError(w, http.StatusBadRequest, "dispute_acknowledged must be true when reviewing an inspection with disputes - please review dispute history before making a decision")
		return
	}

	// Check self-approval prevention for approval decisions
	// Implements: Requirement 6.1 (prevent approving own work)
	if req.Decision == "APPROVED" && h.separationService != nil {
		selfApprovalResult := h.separationService.CheckSelfApproval(ctx, policy.SelfApprovalCheckInput{
			ApproverID:   userID,
			InspectionID: inspectionID,
			SubmitterID:  technicianID,
		})
		if !selfApprovalResult.Passed {
			h.logger.Warn("self-approval attempt blocked",
				"approver_id", userID,
				"technician_id", technicianID,
				"inspection_id", inspectionID)
			h.respondError(w, http.StatusForbidden, "cannot approve your own inspection - separation of duties violation")
			return
		}
	}

	// Check evidence quality threshold before allowing approval
	// Implements: Requirement 3.3 - Quality Threshold Enforcement
	if req.Decision == "APPROVED" && h.evidenceService != nil {
		threshold, err := h.evidenceService.GetThresholdFromConfig(ctx, nil)
		if err != nil {
			h.logger.Warn("failed to get quality threshold config, using default", "error", err)
			threshold = 60 // Default threshold
		}

		meetsThreshold, score, err := h.evidenceService.CheckThreshold(ctx, inspectionID, threshold)
		if err != nil {
			// If no score exists, block approval
			h.logger.Warn("evidence quality check failed", "error", err, "inspection_id", inspectionID)
			h.respondError(w, http.StatusConflict, "evidence quality has not been assessed - cannot approve without quality score")
			return
		}

		if !meetsThreshold {
			h.logger.Info("approval blocked due to low evidence quality",
				"inspection_id", inspectionID,
				"aggregate_score", score.AggregateScore,
				"threshold", threshold)
			h.respondError(w, http.StatusConflict, fmt.Sprintf(
				"evidence quality below threshold - aggregate score %d is below required %d. Request rework to improve evidence quality.",
				score.AggregateScore, threshold))
			return
		}
	}

	// Get actor name for attestation
	var actorName string
	h.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id = $1", userID).Scan(&actorName)

	// Determine attestation action type based on decision
	var actionType attestation.ActionType
	switch req.Decision {
	case "APPROVED":
		actionType = attestation.ActionApprove
	case "REWORK_REQUIRED", "ESCALATED":
		actionType = attestation.ActionReject
	}

	// Calculate hash of review decision
	type ReviewSnapshot struct {
		Decision            string   `json:"decision"`
		CompletenessScore   int      `json:"completeness_score"`
		PhotoQualityScore   int      `json:"photo_quality_score"`
		MeasurementAccuracy int      `json:"measurement_accuracy_score"`
		TimeRealismScore    int      `json:"time_realism_score"`
		ReviewComments      string   `json:"review_comments"`
		RiskFlags           []string `json:"risk_flags"`
		ReworkReason        string   `json:"rework_reason,omitempty"`
		ReworkInstructions  string   `json:"rework_instructions,omitempty"`
	}
	revSnapshot := ReviewSnapshot{
		Decision:            req.Decision,
		CompletenessScore:   req.CompletenessScore,
		PhotoQualityScore:   req.PhotoQualityScore,
		MeasurementAccuracy: req.MeasurementAccuracy,
		TimeRealismScore:    req.TimeRealismScore,
		ReviewComments:      req.ReviewComments,
		RiskFlags:           req.RiskFlags,
		ReworkReason:        req.ReworkReason,
		ReworkInstructions:  req.ReworkInstructions,
	}
	revBytes, _ := json.Marshal(revSnapshot)
	revHashSum := sha256.Sum256(revBytes)
	revDataHash := hex.EncodeToString(revHashSum[:])

	// Create attestation if service is available
	if h.attestationService != nil {
		_, err = h.attestationService.RequireAttestation(ctx, attestation.CreateAttestationRequest{
			ActionType:   actionType,
			ActorID:      userID,
			ActorName:    actorName,
			ActorRole:    role,
			Declaration:  req.Declaration,
			ResourceType: attestation.ResourceReview,
			ResourceID:   inspectionID, // Link to the inspection being reviewed
			IPAddress:    r.RemoteAddr,
			DataHash:     revDataHash,
		})
		if err != nil {
			h.logger.Error("failed to create attestation", "error", err)
			h.respondError(w, http.StatusInternalServerError, "failed to create attestation")
			return
		}
	}

	// Start transaction
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Create review record
	reviewID := uuid.New()
	riskFlagsJSON, _ := json.Marshal(req.RiskFlags)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO engineering_reviews (
			id, work_order_id, inspection_id, reviewer_id, decision,
			completeness_score, photo_quality_score, measurement_accuracy_score, time_realism_score,
			review_comments, risk_flags, rework_reason, rework_instructions
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`,
		reviewID, workOrderID, inspectionID, userID, req.Decision,
		req.CompletenessScore, req.PhotoQualityScore, req.MeasurementAccuracy, req.TimeRealismScore,
		req.ReviewComments, riskFlagsJSON, req.ReworkReason, req.ReworkInstructions,
	)
	if err != nil {
		h.logger.Error("failed to create review", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create review")
		return
	}

	// Update ticket status based on decision
	var newStatus string
	switch req.Decision {
	case "APPROVED":
		newStatus = "APPROVED"
	case "REWORK_REQUIRED":
		newStatus = "REWORK"
		// Create rework history
		var iteration int
		h.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(iteration), 0) + 1 FROM rework_history WHERE work_order_id = $1`, workOrderID).Scan(&iteration)
		tx.ExecContext(ctx, `
			INSERT INTO rework_history (work_order_id, iteration, original_inspection_id, review_id, status)
			VALUES ($1, $2, $3, $4, 'PENDING')
		`, workOrderID, iteration, inspectionID, reviewID)
	case "ESCALATED":
		newStatus = "PENDING_REVIEW" // Stays in review but flagged
	}

	_, err = tx.ExecContext(ctx, `UPDATE problem_tickets SET status = $1 WHERE id = $2`, newStatus, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to update ticket")
		return
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	h.logStateTransition(ctx, ticketID, ticketStatus, newStatus, userID, role, req.ReviewComments)

	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "REVIEW_SUBMITTED",
		ResourceType: "review",
		ResourceID:   &reviewID,
		NewValues: map[string]interface{}{
			"decision":      req.Decision,
			"inspection_id": inspectionID,
			"scores": map[string]int{
				"completeness":  req.CompletenessScore,
				"photo_quality": req.PhotoQualityScore,
				"measurement":   req.MeasurementAccuracy,
				"time_realism":  req.TimeRealismScore,
			},
		},
	})

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"message":   "review submitted",
		"review_id": reviewID,
		"decision":  req.Decision,
		"status":    newStatus,
	})
}

// ============================================================================
// PHASE 5: CLOSURE & TRUST SCORING
// ============================================================================

// CloseTicketRequest represents the request body for closing a ticket.
type CloseTicketRequest struct {
	Declaration string `json:"declaration"` // Attestation declaration (required)
	Notes       string `json:"notes,omitempty"`
}

// POST /v1/tickets/{id}/close - Close approved ticket
// Requires attestation declaration confirming the closure decision.
func (h *WorkflowHandler) CloseTicket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	if role != "ADMIN" && role != "DISPATCHER" && role != "ENGINEER" {
		h.respondError(w, http.StatusForbidden, "only dispatchers, engineers, or admins can close tickets")
		return
	}

	idStr := chi.URLParam(r, "id")
	ticketID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid ticket id")
		return
	}

	// Parse request body for attestation declaration
	var req CloseTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// Allow empty body for backward compatibility, but attestation will be required
		req = CloseTicketRequest{}
	}

	// Require attestation declaration
	if h.attestationService != nil && req.Declaration == "" {
		h.respondError(w, http.StatusBadRequest, "attestation declaration is required for ticket closure")
		return
	}

	// Get ticket details including creator
	var status string
	var assetID uuid.UUID
	var reportedBy uuid.NullUUID
	err = h.db.QueryRowContext(ctx, `SELECT status, asset_id, reported_by FROM problem_tickets WHERE id = $1`, ticketID).Scan(&status, &assetID, &reportedBy)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "ticket not found")
		return
	}

	if status != "APPROVED" {
		h.respondError(w, http.StatusConflict, "only approved tickets can be closed")
		return
	}

	// Check self-closure prevention
	// Implements: Requirement 6.2 (prevent closing own tickets)
	if h.separationService != nil && reportedBy.Valid {
		selfClosureResult := h.separationService.CheckSelfClosure(ctx, policy.SelfClosureCheckInput{
			CloserID:  userID,
			TicketID:  ticketID,
			CreatorID: reportedBy.UUID,
		})
		if !selfClosureResult.Passed {
			h.logger.Warn("self-closure attempt blocked",
				"closer_id", userID,
				"creator_id", reportedBy.UUID,
				"ticket_id", ticketID)
			h.respondError(w, http.StatusForbidden, "cannot close your own ticket - separation of duties violation")
			return
		}
	}

	// Get work order and review details
	var workOrderID, reviewID, technicianID uuid.UUID
	var slaDeadline time.Time
	err = h.db.QueryRowContext(ctx, `
		SELECT wo.id, er.id, ta.assigned_to, ta.sla_deadline
		FROM work_orders wo
		JOIN ticket_assignments ta ON ta.id = wo.assignment_id
		JOIN engineering_reviews er ON er.work_order_id = wo.id AND er.decision = 'APPROVED'
		WHERE wo.ticket_id = $1
		ORDER BY er.reviewed_at DESC LIMIT 1
	`, ticketID).Scan(&workOrderID, &reviewID, &technicianID, &slaDeadline)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to get closure details")
		return
	}

	// Get actor name for attestation
	var actorName string
	h.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id = $1", userID).Scan(&actorName)

	// Calculate hash for closure
	closureData := fmt.Sprintf("CLOSE_TICKET:%s:BY:%s", ticketID, userID)
	closureHashSum := sha256.Sum256([]byte(closureData))
	closureDataHash := hex.EncodeToString(closureHashSum[:])

	// Create attestation if service is available
	if h.attestationService != nil {
		_, err = h.attestationService.RequireAttestation(ctx, attestation.CreateAttestationRequest{
			ActionType:   attestation.ActionClose,
			ActorID:      userID,
			ActorName:    actorName,
			ActorRole:    role,
			Declaration:  req.Declaration,
			ResourceType: attestation.ResourceTicket,
			ResourceID:   ticketID,
			IPAddress:    r.RemoteAddr,
			DataHash:     closureDataHash,
		})
		if err != nil {
			h.logger.Error("failed to create attestation", "error", err)
			h.respondError(w, http.StatusInternalServerError, "failed to create attestation")
			return
		}
	}

	// Calculate SLA compliance
	now := time.Now()
	slaMet := now.Before(slaDeadline)
	var slaBreachMinutes int
	if !slaMet {
		slaBreachMinutes = int(now.Sub(slaDeadline).Minutes())
	}

	// Get current trust score
	var trustBefore sql.NullInt64
	h.db.QueryRowContext(ctx, `SELECT overall_score FROM technician_trust_scores WHERE user_id = $1`, technicianID).Scan(&trustBefore)

	// Calculate new trust score (simplified)
	trustAfter := int(trustBefore.Int64)
	if slaMet {
		trustAfter = min(100, trustAfter+2)
	} else {
		trustAfter = max(0, trustAfter-5)
	}
	trustDelta := trustAfter - int(trustBefore.Int64)

	// Get asset risk
	var riskBefore sql.NullInt64
	h.db.QueryRowContext(ctx, `SELECT risk_score FROM asset_risk_scores WHERE asset_id = $1`, assetID).Scan(&riskBefore)
	riskAfter := max(0, int(riskBefore.Int64)-10) // Reduce risk after successful inspection

	// Start transaction
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Create closure record
	closureID := uuid.New()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO job_closures (
			id, ticket_id, work_order_id, final_review_id,
			sla_deadline, sla_met, sla_breach_minutes,
			technician_id, trust_score_before, trust_score_after, trust_score_delta,
			asset_id, asset_risk_before, asset_risk_after
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`,
		closureID, ticketID, workOrderID, reviewID,
		slaDeadline, slaMet, slaBreachMinutes,
		technicianID, trustBefore.Int64, trustAfter, trustDelta,
		assetID, riskBefore.Int64, riskAfter,
	)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to create closure")
		return
	}

	// Update ticket status
	_, err = tx.ExecContext(ctx, `UPDATE problem_tickets SET status = 'CLOSED' WHERE id = $1`, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to close ticket")
		return
	}

	// Update trust score
	tx.ExecContext(ctx, `
		INSERT INTO technician_trust_scores (user_id, overall_score, last_calculated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (user_id) DO UPDATE SET overall_score = $2, last_calculated_at = NOW()
	`, technicianID, trustAfter)

	// Update asset risk
	tx.ExecContext(ctx, `
		INSERT INTO asset_risk_scores (asset_id, risk_score, last_calculated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (asset_id) DO UPDATE SET risk_score = $2, last_calculated_at = NOW()
	`, assetID, riskAfter)

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	h.logStateTransition(ctx, ticketID, "APPROVED", "CLOSED", userID, role, "Job closed")

	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "TICKET_CLOSED",
		ResourceType: "ticket",
		ResourceID:   &ticketID,
		NewValues: map[string]interface{}{
			"sla_met":           slaMet,
			"trust_score_delta": trustDelta,
			"closure_id":        closureID,
		},
	})

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":            "ticket closed successfully",
		"closure_id":         closureID,
		"sla_met":            slaMet,
		"sla_breach_minutes": slaBreachMinutes,
		"trust_score_delta":  trustDelta,
	})
}

// ============================================================================
// LIFECYCLE & AUDIT TRAIL
// ============================================================================

// GET /v1/tickets/{id}/timeline - Full lifecycle timeline
func (h *WorkflowHandler) GetTicketTimeline(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := chi.URLParam(r, "id")
	ticketID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid ticket id")
		return
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT id, from_status, to_status, changed_by, actor_role, reason, changed_at
		FROM ticket_state_transitions
		WHERE ticket_id = $1
		ORDER BY changed_at ASC
	`, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type Transition struct {
		ID         uuid.UUID `json:"id"`
		FromStatus *string   `json:"from_status"`
		ToStatus   string    `json:"to_status"`
		ChangedBy  uuid.UUID `json:"changed_by"`
		ActorRole  string    `json:"actor_role"`
		Reason     *string   `json:"reason,omitempty"`
		ChangedAt  time.Time `json:"changed_at"`
	}

	var transitions []Transition
	for rows.Next() {
		var t Transition
		var fromStatus, reason sql.NullString
		err := rows.Scan(&t.ID, &fromStatus, &t.ToStatus, &t.ChangedBy, &t.ActorRole, &reason, &t.ChangedAt)
		if err != nil {
			continue
		}
		if fromStatus.Valid {
			t.FromStatus = &fromStatus.String
		}
		if reason.Valid {
			t.Reason = &reason.String
		}
		transitions = append(transitions, t)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"ticket_id":   ticketID,
		"transitions": transitions,
		"count":       len(transitions),
	})
}

// GET /v1/tickets/{id}/reviews - All reviews for a ticket
func (h *WorkflowHandler) GetTicketReviews(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	role, _ := auth.GetUserRole(ctx)

	if role != "ADMIN" && role != "ENGINEER" && role != "DISPATCHER" {
		h.respondError(w, http.StatusForbidden, "access denied")
		return
	}

	idStr := chi.URLParam(r, "id")
	ticketID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid ticket id")
		return
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT er.id, er.inspection_id, er.reviewer_id, u.email,
		       er.decision, er.completeness_score, er.photo_quality_score,
		       er.measurement_accuracy_score, er.time_realism_score,
		       er.review_comments, er.risk_flags, er.rework_reason, er.reviewed_at
		FROM engineering_reviews er
		JOIN work_orders wo ON wo.id = er.work_order_id
		JOIN users u ON u.id = er.reviewer_id
		WHERE wo.ticket_id = $1
		ORDER BY er.reviewed_at ASC
	`, ticketID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type Review struct {
		ID                uuid.UUID `json:"id"`
		InspectionID      uuid.UUID `json:"inspection_id"`
		ReviewerID        uuid.UUID `json:"reviewer_id"`
		ReviewerEmail     string    `json:"reviewer_email"`
		Decision          string    `json:"decision"`
		CompletenessScore *int      `json:"completeness_score,omitempty"`
		PhotoQualityScore *int      `json:"photo_quality_score,omitempty"`
		MeasurementScore  *int      `json:"measurement_accuracy_score,omitempty"`
		TimeRealismScore  *int      `json:"time_realism_score,omitempty"`
		ReviewComments    *string   `json:"review_comments,omitempty"`
		RiskFlags         []string  `json:"risk_flags,omitempty"`
		ReworkReason      *string   `json:"rework_reason,omitempty"`
		ReviewedAt        time.Time `json:"reviewed_at"`
	}

	var reviews []Review
	for rows.Next() {
		var r Review
		var completeness, photoQuality, measurement, timeRealism sql.NullInt64
		var comments, reworkReason sql.NullString
		var riskFlagsJSON []byte

		err := rows.Scan(
			&r.ID, &r.InspectionID, &r.ReviewerID, &r.ReviewerEmail,
			&r.Decision, &completeness, &photoQuality, &measurement, &timeRealism,
			&comments, &riskFlagsJSON, &reworkReason, &r.ReviewedAt,
		)
		if err != nil {
			continue
		}

		if completeness.Valid {
			v := int(completeness.Int64)
			r.CompletenessScore = &v
		}
		if photoQuality.Valid {
			v := int(photoQuality.Int64)
			r.PhotoQualityScore = &v
		}
		if measurement.Valid {
			v := int(measurement.Int64)
			r.MeasurementScore = &v
		}
		if timeRealism.Valid {
			v := int(timeRealism.Int64)
			r.TimeRealismScore = &v
		}
		if comments.Valid {
			r.ReviewComments = &comments.String
		}
		if reworkReason.Valid {
			r.ReworkReason = &reworkReason.String
		}
		json.Unmarshal(riskFlagsJSON, &r.RiskFlags)

		reviews = append(reviews, r)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"ticket_id": ticketID,
		"reviews":   reviews,
		"count":     len(reviews),
	})
}

// ============================================================================
// VERIFICATION CHECKS
// ============================================================================

// GET /v1/system/verify - System integrity verification
func (h *WorkflowHandler) VerifySystemIntegrity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	role, _ := auth.GetUserRole(ctx)

	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	var issues []string

	// Check 1: Technicians cannot close jobs
	var techClosures int
	h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM ticket_state_transitions
		WHERE to_status = 'CLOSED' AND actor_role = 'TECHNICIAN'
	`).Scan(&techClosures)
	if techClosures > 0 {
		issues = append(issues, fmt.Sprintf("VIOLATION: %d tickets closed by technicians", techClosures))
	}

	// Check 2: Engineers cannot edit raw inspection data
	var engineerEdits int
	h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit_log
		WHERE action = 'INSPECTION_UPDATE' AND 
		      (metadata->>'actor_role')::text = 'ENGINEER'
	`).Scan(&engineerEdits)
	if engineerEdits > 0 {
		issues = append(issues, fmt.Sprintf("VIOLATION: %d inspection edits by engineers", engineerEdits))
	}

	// Check 3: Self-approval check
	var selfApprovals int
	h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM engineering_reviews er
		JOIN work_orders wo ON wo.id = er.work_order_id
		JOIN ticket_assignments ta ON ta.id = wo.assignment_id
		WHERE er.reviewer_id = ta.assigned_to AND er.decision = 'APPROVED'
	`).Scan(&selfApprovals)
	if selfApprovals > 0 {
		issues = append(issues, fmt.Sprintf("VIOLATION: %d self-approvals detected", selfApprovals))
	}

	// Check 4: Invalid state transitions
	var invalidTransitions int
	h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM ticket_state_transitions t1
		JOIN ticket_state_transitions t2 ON t1.ticket_id = t2.ticket_id
		WHERE t1.changed_at < t2.changed_at
		AND t1.to_status != t2.from_status
		AND t2.from_status IS NOT NULL
	`).Scan(&invalidTransitions)
	if invalidTransitions > 0 {
		issues = append(issues, fmt.Sprintf("WARNING: %d potential invalid state transitions", invalidTransitions))
	}

	// Check 5: SLA clock validation
	var wrongSLAStart int
	h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM ticket_assignments ta
		JOIN ticket_state_transitions tst ON tst.ticket_id = ta.ticket_id
		WHERE tst.to_status = 'ASSIGNED'
		AND ta.assigned_at < tst.changed_at - INTERVAL '1 minute'
	`).Scan(&wrongSLAStart)
	if wrongSLAStart > 0 {
		issues = append(issues, fmt.Sprintf("WARNING: %d SLA clocks may have started at wrong phase", wrongSLAStart))
	}

	status := "HEALTHY"
	if len(issues) > 0 {
		status = "ISSUES_FOUND"
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"status":     status,
		"issues":     issues,
		"checked_at": time.Now().UTC(),
	})
}

// ============================================================================
// HELPERS
// ============================================================================

func (h *WorkflowHandler) logStateTransition(ctx context.Context, ticketID uuid.UUID, fromStatus, toStatus string, userID uuid.UUID, role, reason string) {
	var from interface{} = nil
	if fromStatus != "" {
		from = fromStatus
	}

	h.db.ExecContext(ctx, `
		INSERT INTO ticket_state_transitions (ticket_id, from_status, to_status, changed_by, actor_role, reason)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, ticketID, from, toStatus, userID, role, reason)
}

func (h *WorkflowHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *WorkflowHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

// ============================================================================
// INSPECTION IMMUTABILITY (Requirement 13.5)
// ============================================================================

// InspectionImmutabilityResult represents the result of an immutability check.
type InspectionImmutabilityResult struct {
	CanModify        bool   `json:"can_modify"`
	Reason           string `json:"reason"`
	HasReworkRequest bool   `json:"has_rework_request"`
}

// CheckInspectionImmutability checks if an inspection can be modified.
// Implements: Requirement 13.5 - Inspection Immutability
// Returns whether modification is allowed and the reason.
func (h *WorkflowHandler) CheckInspectionImmutability(ctx context.Context, inspectionID uuid.UUID) (*InspectionImmutabilityResult, error) {
	// Check inspection status
	var status string
	err := h.db.QueryRowContext(ctx, `SELECT status FROM inspections WHERE id = $1`, inspectionID).Scan(&status)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("inspection not found")
	}
	if err != nil {
		return nil, err
	}

	// Check if there's an active rework request
	var hasRework bool
	err = h.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM rework_history rh
			JOIN work_orders wo ON wo.id = rh.work_order_id
			WHERE rh.original_inspection_id = $1 AND rh.status = 'PENDING'
		)
	`, inspectionID).Scan(&hasRework)
	if err != nil {
		return nil, err
	}

	// Inspection is immutable once submitted (SYNCED status or later)
	// Only allow modification if there's a pending rework request
	if status == "SYNCED" || status == "PENDING_REVIEW" || status == "APPROVED" || status == "CLOSED" {
		if hasRework {
			return &InspectionImmutabilityResult{
				CanModify:        true,
				Reason:           "modification allowed due to pending rework request",
				HasReworkRequest: true,
			}, nil
		}
		return &InspectionImmutabilityResult{
			CanModify:        false,
			Reason:           "inspection is immutable - no modification allowed without formal rework request",
			HasReworkRequest: false,
		}, nil
	}

	// Draft inspections can be modified
	return &InspectionImmutabilityResult{
		CanModify:        true,
		Reason:           "inspection is in draft status",
		HasReworkRequest: false,
	}, nil
}

// UpdateInspectionReworkRequest represents a request to update an inspection during rework.
type UpdateInspectionReworkRequest struct {
	Notes    string `json:"notes,omitempty"`
	PhotoURL string `json:"photo_url,omitempty"`
}

// PUT /v1/inspections/{id} - Attempt to update inspection (blocked by immutability)
// Implements: Requirement 13.5 - Inspection Immutability
func (h *WorkflowHandler) UpdateInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	idStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Check immutability
	result, err := h.CheckInspectionImmutability(ctx, inspectionID)
	if err != nil {
		if err.Error() == "inspection not found" {
			h.respondError(w, http.StatusNotFound, "inspection not found")
			return
		}
		h.respondError(w, http.StatusInternalServerError, "failed to check immutability")
		return
	}

	if !result.CanModify {
		h.logger.Warn("inspection modification blocked by immutability",
			"inspection_id", inspectionID,
			"user_id", userID,
			"reason", result.Reason)
		h.respondError(w, http.StatusForbidden, result.Reason)
		return
	}

	// If we get here, modification is allowed (draft or rework)
	var req UpdateInspectionReworkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Perform the update (only for rework scenarios)
	if result.HasReworkRequest {
		// Update is allowed for rework
		_, err = h.db.ExecContext(ctx, `
			UPDATE inspections SET notes = COALESCE($1, notes), version = version + 1
			WHERE id = $2
		`, req.Notes, inspectionID)
		if err != nil {
			h.respondError(w, http.StatusInternalServerError, "failed to update inspection")
			return
		}

		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       "INSPECTION_UPDATED_REWORK",
			ResourceType: "inspection",
			ResourceID:   &inspectionID,
			NewValues:    map[string]interface{}{"notes": req.Notes},
		})

		h.respondJSON(w, http.StatusOK, map[string]interface{}{
			"message":    "inspection updated for rework",
			"can_modify": true,
			"has_rework": true,
		})
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":    "inspection is in draft - update allowed",
		"can_modify": true,
	})
}

// ============================================================================
// JOB LOCKING HELPERS (Requirements 9.3, 9.4)
// ============================================================================

// JobLockResult represents the result of a job lock check.
type JobLockResult struct {
	IsLocked bool       `json:"is_locked"`
	LockedBy *uuid.UUID `json:"locked_by,omitempty"`
	LockedAt *time.Time `json:"locked_at,omitempty"`
	CanStart bool       `json:"can_start"`
	Reason   string     `json:"reason"`
}

// CheckJobLock checks if a work order is locked and by whom.
// Implements: Requirements 9.3 (job locking), 9.4 (concurrent start prevention)
func (h *WorkflowHandler) CheckJobLock(ctx context.Context, workOrderID uuid.UUID, userID uuid.UUID) (*JobLockResult, error) {
	var status string
	var lockedBy uuid.NullUUID
	var lockedAt sql.NullTime

	err := h.db.QueryRowContext(ctx, `
		SELECT status, locked_by, locked_at FROM work_orders WHERE id = $1
	`, workOrderID).Scan(&status, &lockedBy, &lockedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("work order not found")
	}
	if err != nil {
		return nil, err
	}

	result := &JobLockResult{
		IsLocked: lockedBy.Valid,
	}

	if lockedBy.Valid {
		result.LockedBy = &lockedBy.UUID
		if lockedAt.Valid {
			result.LockedAt = &lockedAt.Time
		}
	}

	// Determine if user can start
	if status != "PENDING" {
		result.CanStart = false
		result.Reason = "work order already started"
	} else if lockedBy.Valid && lockedBy.UUID != userID {
		result.CanStart = false
		result.Reason = "job is locked by another technician"
	} else {
		result.CanStart = true
		result.Reason = "job available to start"
	}

	return result, nil
}

// GET /v1/work-orders/{id}/lock-status - Check job lock status
func (h *WorkflowHandler) GetJobLockStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	idStr := chi.URLParam(r, "id")
	workOrderID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid work order id")
		return
	}

	result, err := h.CheckJobLock(ctx, workOrderID, userID)
	if err != nil {
		if err.Error() == "work order not found" {
			h.respondError(w, http.StatusNotFound, "work order not found")
			return
		}
		h.respondError(w, http.StatusInternalServerError, "failed to check lock status")
		return
	}

	h.respondJSON(w, http.StatusOK, result)
}

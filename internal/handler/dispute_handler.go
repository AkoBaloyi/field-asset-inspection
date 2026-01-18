// Package handler provides HTTP handlers for the field asset inspection API.
package handler

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/dispute"
)

// DisputeHandler handles dispute-related HTTP requests.
// Implements: Requirements 2.1, 2.2, 2.3, 2.4, 2.5
type DisputeHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
	service     dispute.ServiceInterface
}

// NewDisputeHandler creates a new dispute handler.
func NewDisputeHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, service dispute.ServiceInterface) *DisputeHandler {
	return &DisputeHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
		service:     service,
	}
}

// CreateDisputeHTTPRequest represents the request body for creating a dispute.
type CreateDisputeHTTPRequest struct {
	Category  string `json:"category"`
	Reasoning string `json:"reasoning"`
}

// CreateRebuttalHTTPRequest represents the request body for creating a rebuttal.
type CreateRebuttalHTTPRequest struct {
	RebuttalText       string   `json:"rebuttal_text"`
	AdditionalEvidence []string `json:"additional_evidence,omitempty"`
}

// ResolveDisputeHTTPRequest represents the request body for resolving a dispute.
type ResolveDisputeHTTPRequest struct {
	ResolutionType string `json:"resolution_type"`
	Justification  string `json:"justification"`
}

// DisputeResponse represents a dispute in API responses.
type DisputeResponse struct {
	ID           uuid.UUID          `json:"id"`
	InspectionID uuid.UUID          `json:"inspection_id"`
	RaisedBy     uuid.UUID          `json:"raised_by"`
	Category     string             `json:"category"`
	Reasoning    string             `json:"reasoning"`
	Status       string             `json:"status"`
	CreatedAt    string             `json:"created_at"`
	UpdatedAt    string             `json:"updated_at"`
	Rebuttals    []RebuttalResponse `json:"rebuttals,omitempty"`
	Resolution   *ResolutionResponse `json:"resolution,omitempty"`
}

// RebuttalResponse represents a rebuttal in API responses.
type RebuttalResponse struct {
	ID                 uuid.UUID `json:"id"`
	DisputeID          uuid.UUID `json:"dispute_id"`
	TechnicianID       uuid.UUID `json:"technician_id"`
	RebuttalText       string    `json:"rebuttal_text"`
	AdditionalEvidence []string  `json:"additional_evidence"`
	CreatedAt          string    `json:"created_at"`
}

// ResolutionResponse represents a resolution in API responses.
type ResolutionResponse struct {
	ID            uuid.UUID `json:"id"`
	DisputeID     uuid.UUID `json:"dispute_id"`
	ResolvedBy    uuid.UUID `json:"resolved_by"`
	Type          string    `json:"type"`
	Justification string    `json:"justification"`
	CreatedAt     string    `json:"created_at"`
}


// toDisputeResponse converts a dispute model to an API response.
func toDisputeResponse(d *dispute.Dispute) DisputeResponse {
	resp := DisputeResponse{
		ID:           d.ID,
		InspectionID: d.InspectionID,
		RaisedBy:     d.RaisedBy,
		Category:     string(d.Category),
		Reasoning:    d.Reasoning,
		Status:       string(d.Status),
		CreatedAt:    d.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:    d.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		Rebuttals:    make([]RebuttalResponse, 0),
	}

	// Convert rebuttals
	for _, r := range d.Rebuttals {
		resp.Rebuttals = append(resp.Rebuttals, toRebuttalResponse(&r))
	}

	// Convert resolution if present
	if d.Resolution != nil {
		res := toResolutionResponse(d.Resolution)
		resp.Resolution = &res
	}

	return resp
}

// toRebuttalResponse converts a rebuttal model to an API response.
func toRebuttalResponse(r *dispute.Rebuttal) RebuttalResponse {
	evidence := r.AdditionalEvidence
	if evidence == nil {
		evidence = []string{}
	}
	return RebuttalResponse{
		ID:                 r.ID,
		DisputeID:          r.DisputeID,
		TechnicianID:       r.TechnicianID,
		RebuttalText:       r.RebuttalText,
		AdditionalEvidence: evidence,
		CreatedAt:          r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

// toResolutionResponse converts a resolution model to an API response.
func toResolutionResponse(r *dispute.Resolution) ResolutionResponse {
	return ResolutionResponse{
		ID:            r.ID,
		DisputeID:     r.DisputeID,
		ResolvedBy:    r.ResolvedBy,
		Type:          string(r.Type),
		Justification: r.Justification,
		CreatedAt:     r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

// POST /v1/inspections/{id}/disputes - Create a new dispute for an inspection
// Requires authentication. Engineers can create disputes.
// Implements: Requirements 2.1, 2.2
func (h *DisputeHandler) CreateDispute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	var req CreateDisputeHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate required fields
	if req.Category == "" || req.Reasoning == "" {
		h.respondError(w, http.StatusBadRequest, "category and reasoning are required")
		return
	}

	// Validate category
	category := dispute.DisputeCategory(req.Category)
	if !category.IsValid() {
		h.respondError(w, http.StatusBadRequest, "invalid category: must be one of INSUFFICIENT_EVIDENCE, INCONSISTENT_MEASUREMENTS, UNREALISTIC_TIMING")
		return
	}

	// Create dispute request
	createReq := dispute.CreateDisputeRequest{
		InspectionID: inspectionID,
		RaisedBy:     userID,
		Category:     category,
		Reasoning:    req.Reasoning,
	}

	// Create dispute
	d, err := h.service.CreateDispute(ctx, createReq)
	if err != nil {
		h.logger.Error("failed to create dispute", "error", err)
		if err.Error() == "inspection not found: "+inspectionID.String() {
			h.respondError(w, http.StatusNotFound, "inspection not found")
			return
		}
		h.respondError(w, http.StatusInternalServerError, "failed to create dispute")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "DISPUTE_CREATED",
		ResourceType: "dispute",
		ResourceID:   &d.ID,
		NewValues: map[string]interface{}{
			"inspection_id": d.InspectionID,
			"category":      d.Category,
			"reasoning":     d.Reasoning,
		},
	})

	h.respondJSON(w, http.StatusCreated, toDisputeResponse(d))
}

// POST /v1/disputes/{id}/rebuttals - Add a rebuttal to a dispute
// Requires authentication. Technicians can add rebuttals.
// Implements: Requirement 2.3
func (h *DisputeHandler) AddRebuttal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get dispute ID from URL
	disputeIDStr := chi.URLParam(r, "id")
	disputeID, err := uuid.Parse(disputeIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid dispute id")
		return
	}

	var req CreateRebuttalHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate required fields
	if req.RebuttalText == "" {
		h.respondError(w, http.StatusBadRequest, "rebuttal_text is required")
		return
	}

	// Create rebuttal request
	createReq := dispute.CreateRebuttalRequest{
		DisputeID:          disputeID,
		TechnicianID:       userID,
		RebuttalText:       req.RebuttalText,
		AdditionalEvidence: req.AdditionalEvidence,
	}

	// Add rebuttal
	rebuttal, err := h.service.AddRebuttal(ctx, createReq)
	if err != nil {
		h.logger.Error("failed to add rebuttal", "error", err)
		if err.Error() == "dispute not found: "+disputeID.String() {
			h.respondError(w, http.StatusNotFound, "dispute not found")
			return
		}
		if err.Error() == "cannot add rebuttal to RESOLVED dispute" || err.Error() == "cannot add rebuttal to ESCALATED dispute" {
			h.respondError(w, http.StatusConflict, err.Error())
			return
		}
		h.respondError(w, http.StatusInternalServerError, "failed to add rebuttal")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "REBUTTAL_ADDED",
		ResourceType: "rebuttal",
		ResourceID:   &rebuttal.ID,
		NewValues: map[string]interface{}{
			"dispute_id":          rebuttal.DisputeID,
			"rebuttal_text":       rebuttal.RebuttalText,
			"additional_evidence": len(rebuttal.AdditionalEvidence),
		},
	})

	h.respondJSON(w, http.StatusCreated, toRebuttalResponse(rebuttal))
}

// POST /v1/disputes/{id}/resolve - Resolve a dispute
// Requires authentication. Dispatchers and Admins can resolve disputes.
// Implements: Requirement 2.4
func (h *DisputeHandler) ResolveDispute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get dispute ID from URL
	disputeIDStr := chi.URLParam(r, "id")
	disputeID, err := uuid.Parse(disputeIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid dispute id")
		return
	}

	var req ResolveDisputeHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate required fields
	if req.ResolutionType == "" || req.Justification == "" {
		h.respondError(w, http.StatusBadRequest, "resolution_type and justification are required")
		return
	}

	// Validate resolution type
	resType := dispute.ResolutionType(req.ResolutionType)
	if !resType.IsValid() {
		h.respondError(w, http.StatusBadRequest, "invalid resolution_type: must be one of OVERRIDE, ESCALATE, APPROVE_WITH_RESERVATIONS")
		return
	}

	// Create resolution request
	createReq := dispute.CreateResolutionRequest{
		DisputeID:     disputeID,
		ResolvedBy:    userID,
		Type:          resType,
		Justification: req.Justification,
	}

	// Resolve dispute
	resolution, err := h.service.ResolveDispute(ctx, createReq)
	if err != nil {
		h.logger.Error("failed to resolve dispute", "error", err)
		if err.Error() == "dispute not found: "+disputeID.String() {
			h.respondError(w, http.StatusNotFound, "dispute not found")
			return
		}
		if err.Error() == "dispute already RESOLVED" || err.Error() == "dispute already ESCALATED" {
			h.respondError(w, http.StatusConflict, err.Error())
			return
		}
		h.respondError(w, http.StatusInternalServerError, "failed to resolve dispute")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "DISPUTE_RESOLVED",
		ResourceType: "resolution",
		ResourceID:   &resolution.ID,
		NewValues: map[string]interface{}{
			"dispute_id":      resolution.DisputeID,
			"resolution_type": resolution.Type,
			"justification":   resolution.Justification,
		},
	})

	h.respondJSON(w, http.StatusCreated, toResolutionResponse(resolution))
}


// GET /v1/inspections/{id}/disputes - Get dispute history for an inspection
// Requires authentication.
// Implements: Requirement 2.5
func (h *DisputeHandler) GetDisputesByInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Get disputes for inspection
	disputes, err := h.service.GetByInspection(ctx, inspectionID)
	if err != nil {
		h.logger.Error("failed to get disputes", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get disputes")
		return
	}

	// Convert to response format
	responses := make([]DisputeResponse, len(disputes))
	for i, d := range disputes {
		responses[i] = toDisputeResponse(&d)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"disputes":      responses,
		"count":         len(responses),
		"inspection_id": inspectionID,
	})
}

// GET /v1/disputes/{id} - Get a specific dispute by ID with full history
// Requires authentication.
// Implements: Requirement 2.5
func (h *DisputeHandler) GetDispute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get dispute ID from URL
	disputeIDStr := chi.URLParam(r, "id")
	disputeID, err := uuid.Parse(disputeIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid dispute id")
		return
	}

	// Get dispute with full history
	history, err := h.service.GetDisputeHistory(ctx, disputeID)
	if err != nil {
		h.logger.Error("failed to get dispute history", "error", err)
		if err.Error() == "dispute not found: "+disputeID.String() {
			h.respondError(w, http.StatusNotFound, "dispute not found")
			return
		}
		h.respondError(w, http.StatusInternalServerError, "failed to get dispute")
		return
	}

	// Convert to response format
	response := toDisputeResponse(history.Dispute)

	// Add events timeline
	events := make([]map[string]interface{}, len(history.Events))
	for i, e := range history.Events {
		events[i] = map[string]interface{}{
			"type":      e.Type,
			"timestamp": e.Timestamp.Format("2006-01-02T15:04:05Z07:00"),
			"actor_id":  e.ActorID,
			"details":   e.Details,
		}
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"dispute": response,
		"events":  events,
	})
}

// GET /v1/disputes/{id}/history - Get complete dispute history with timeline
// Requires authentication.
// Implements: Requirement 2.5
func (h *DisputeHandler) GetDisputeHistory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get dispute ID from URL
	disputeIDStr := chi.URLParam(r, "id")
	disputeID, err := uuid.Parse(disputeIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid dispute id")
		return
	}

	// Get dispute with full history
	history, err := h.service.GetDisputeHistory(ctx, disputeID)
	if err != nil {
		h.logger.Error("failed to get dispute history", "error", err)
		if err.Error() == "dispute not found: "+disputeID.String() {
			h.respondError(w, http.StatusNotFound, "dispute not found")
			return
		}
		h.respondError(w, http.StatusInternalServerError, "failed to get dispute history")
		return
	}

	// Convert rebuttals
	rebuttals := make([]RebuttalResponse, len(history.Rebuttals))
	for i, r := range history.Rebuttals {
		rebuttals[i] = toRebuttalResponse(&r)
	}

	// Convert events
	events := make([]map[string]interface{}, len(history.Events))
	for i, e := range history.Events {
		events[i] = map[string]interface{}{
			"type":      e.Type,
			"timestamp": e.Timestamp.Format("2006-01-02T15:04:05Z07:00"),
			"actor_id":  e.ActorID,
			"details":   e.Details,
		}
	}

	response := map[string]interface{}{
		"dispute_id":    history.Dispute.ID,
		"inspection_id": history.Dispute.InspectionID,
		"category":      history.Dispute.Category,
		"reasoning":     history.Dispute.Reasoning,
		"status":        history.Dispute.Status,
		"raised_by":     history.Dispute.RaisedBy,
		"created_at":    history.Dispute.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		"rebuttals":     rebuttals,
		"events":        events,
	}

	// Add resolution if present
	if history.Resolution != nil {
		response["resolution"] = toResolutionResponse(history.Resolution)
	}

	h.respondJSON(w, http.StatusOK, response)
}

// respondJSON writes a JSON response.
func (h *DisputeHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError writes an error response.
func (h *DisputeHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

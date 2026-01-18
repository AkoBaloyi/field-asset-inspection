// Package handler provides HTTP handlers for the field asset inspection API.
package handler

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/attestation"
	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// AttestationHandler handles attestation-related HTTP requests.
// Implements: Requirements 1.1, 1.2, 1.3, 1.4, 1.5
type AttestationHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
	service     attestation.ServiceInterface
}

// NewAttestationHandler creates a new attestation handler.
func NewAttestationHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, service attestation.ServiceInterface) *AttestationHandler {
	return &AttestationHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
		service:     service,
	}
}

// CreateAttestationRequest represents the request body for creating an attestation.
type CreateAttestationHTTPRequest struct {
	ActionType   string `json:"action_type"`
	ActorName    string `json:"actor_name"`
	ActorRole    string `json:"actor_role"`
	Declaration  string `json:"declaration"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	IPAddress    string `json:"ip_address,omitempty"`
	DeviceID     string `json:"device_id,omitempty"`
}

// AttestationResponse represents an attestation in API responses.
type AttestationResponse struct {
	ID           uuid.UUID `json:"id"`
	ActionType   string    `json:"action_type"`
	ActorID      uuid.UUID `json:"actor_id"`
	ActorName    string    `json:"actor_name"`
	ActorRole    string    `json:"actor_role"`
	Declaration  string    `json:"declaration"`
	ResourceType string    `json:"resource_type"`
	ResourceID   uuid.UUID `json:"resource_id"`
	Timestamp    string    `json:"timestamp"`
	IPAddress    string    `json:"ip_address,omitempty"`
	DeviceID     string    `json:"device_id,omitempty"`
	ContentHash  string    `json:"content_hash"`
}


// toResponse converts an attestation model to an API response.
func toAttestationResponse(a *attestation.Attestation) AttestationResponse {
	return AttestationResponse{
		ID:           a.ID,
		ActionType:   string(a.ActionType),
		ActorID:      a.ActorID,
		ActorName:    a.ActorName,
		ActorRole:    a.ActorRole,
		Declaration:  a.Declaration,
		ResourceType: string(a.ResourceType),
		ResourceID:   a.ResourceID,
		Timestamp:    a.Timestamp.Format("2006-01-02T15:04:05Z07:00"),
		IPAddress:    a.IPAddress,
		DeviceID:     a.DeviceID,
		ContentHash:  a.ContentHash,
	}
}

// POST /v1/attestations - Create a new attestation
// Requires authentication. Any authenticated user can create attestations for their actions.
func (h *AttestationHandler) CreateAttestation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	var req CreateAttestationHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate required fields
	if req.ActionType == "" || req.Declaration == "" || req.ResourceType == "" || req.ResourceID == "" {
		h.respondError(w, http.StatusBadRequest, "action_type, declaration, resource_type, and resource_id are required")
		return
	}

	// Parse resource ID
	resourceID, err := uuid.Parse(req.ResourceID)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid resource_id")
		return
	}

	// Validate action type
	actionType := attestation.ActionType(req.ActionType)
	if !actionType.IsValid() {
		h.respondError(w, http.StatusBadRequest, "invalid action_type: must be one of TRIAGE, ASSIGN, SUBMIT, APPROVE, REJECT, CLOSE")
		return
	}

	// Validate resource type
	resourceType := attestation.ResourceType(req.ResourceType)
	if !resourceType.IsValid() {
		h.respondError(w, http.StatusBadRequest, "invalid resource_type: must be one of ticket, inspection, review, work_order")
		return
	}

	// Get actor name and role from request or context
	actorName := req.ActorName
	actorRole := req.ActorRole
	if actorName == "" {
		// Try to get from user context
		var email string
		h.db.QueryRowContext(ctx, "SELECT email FROM users WHERE id = $1", userID).Scan(&email)
		actorName = email
	}
	if actorRole == "" {
		role, _ := auth.GetUserRole(ctx)
		actorRole = role
	}

	// Get IP address from request if not provided
	ipAddress := req.IPAddress
	if ipAddress == "" {
		ipAddress = r.RemoteAddr
	}

	// Create attestation request
	createReq := attestation.CreateAttestationRequest{
		ActionType:   actionType,
		ActorID:      userID,
		ActorName:    actorName,
		ActorRole:    actorRole,
		Declaration:  req.Declaration,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		IPAddress:    ipAddress,
		DeviceID:     req.DeviceID,
	}

	// Create attestation
	att, err := h.service.Create(ctx, createReq)
	if err != nil {
		h.logger.Error("failed to create attestation", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create attestation")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "ATTESTATION_CREATED",
		ResourceType: "attestation",
		ResourceID:   &att.ID,
		NewValues: map[string]interface{}{
			"action_type":   att.ActionType,
			"resource_type": att.ResourceType,
			"resource_id":   att.ResourceID,
			"content_hash":  att.ContentHash,
		},
	})

	h.respondJSON(w, http.StatusCreated, toAttestationResponse(att))
}

// GET /v1/attestations - Get attestations for a resource
// Query params: resource_type, resource_id (both required)
func (h *AttestationHandler) GetAttestations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	resourceTypeStr := r.URL.Query().Get("resource_type")
	resourceIDStr := r.URL.Query().Get("resource_id")

	if resourceTypeStr == "" || resourceIDStr == "" {
		h.respondError(w, http.StatusBadRequest, "resource_type and resource_id query parameters are required")
		return
	}

	resourceType := attestation.ResourceType(resourceTypeStr)
	if !resourceType.IsValid() {
		h.respondError(w, http.StatusBadRequest, "invalid resource_type")
		return
	}

	resourceID, err := uuid.Parse(resourceIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid resource_id")
		return
	}

	attestations, err := h.service.GetByResource(ctx, resourceType, resourceID)
	if err != nil {
		h.logger.Error("failed to get attestations", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get attestations")
		return
	}

	// Convert to response format
	responses := make([]AttestationResponse, len(attestations))
	for i, a := range attestations {
		responses[i] = toAttestationResponse(&a)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"attestations": responses,
		"count":        len(responses),
	})
}


// GET /v1/attestations/{id} - Get a specific attestation by ID
func (h *AttestationHandler) GetAttestation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid attestation id")
		return
	}

	att, err := h.service.GetByID(ctx, id)
	if err != nil {
		h.logger.Error("failed to get attestation", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get attestation")
		return
	}

	if att == nil {
		h.respondError(w, http.StatusNotFound, "attestation not found")
		return
	}

	h.respondJSON(w, http.StatusOK, toAttestationResponse(att))
}

// GET /v1/attestations/{id}/verify - Verify attestation integrity
// Returns whether the attestation's content hash matches the calculated hash.
func (h *AttestationHandler) VerifyAttestation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid attestation id")
		return
	}

	valid, err := h.service.Verify(ctx, id)
	if err != nil {
		if err.Error() == "attestation not found" {
			h.respondError(w, http.StatusNotFound, "attestation not found")
			return
		}
		h.logger.Error("failed to verify attestation", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to verify attestation")
		return
	}

	// Get the attestation for additional details
	att, _ := h.service.GetByID(ctx, id)

	response := map[string]interface{}{
		"attestation_id": id,
		"is_valid":       valid,
		"message":        "attestation integrity verified",
	}

	if !valid {
		response["message"] = "attestation integrity check failed - content may have been tampered with"
	}

	if att != nil {
		response["content_hash"] = att.ContentHash
		response["timestamp"] = att.Timestamp.Format("2006-01-02T15:04:05Z07:00")
	}

	h.respondJSON(w, http.StatusOK, response)
}

// GET /v1/attestations/actor/{actorId} - Get attestations by actor
func (h *AttestationHandler) GetAttestationsByActor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	actorIDStr := chi.URLParam(r, "actorId")
	actorID, err := uuid.Parse(actorIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid actor id")
		return
	}

	attestations, err := h.service.GetByActor(ctx, actorID)
	if err != nil {
		h.logger.Error("failed to get attestations by actor", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get attestations")
		return
	}

	responses := make([]AttestationResponse, len(attestations))
	for i, a := range attestations {
		responses[i] = toAttestationResponse(&a)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"attestations": responses,
		"count":        len(responses),
		"actor_id":     actorID,
	})
}

// respondJSON writes a JSON response.
func (h *AttestationHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError writes an error response.
func (h *AttestationHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

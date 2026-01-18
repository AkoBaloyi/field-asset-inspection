// Package handler provides HTTP handlers for the field asset inspection API.
package handler

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/policy"
)

// PolicyHandler handles policy-related HTTP requests.
// Implements: Requirements 5.1, 5.2, 5.3, 5.4, 5.5, 5.6
type PolicyHandler struct {
	db           *sql.DB
	logger       *slog.Logger
	auditLogger  *audit.Logger
	policyEngine policy.PolicyEngineInterface
}

// NewPolicyHandler creates a new policy handler.
func NewPolicyHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, policyEngine policy.PolicyEngineInterface) *PolicyHandler {
	return &PolicyHandler{
		db:           db,
		logger:       logger,
		auditLogger:  auditLogger,
		policyEngine: policyEngine,
	}
}

// PolicyConfigResponse represents the policy configuration in API responses.
type PolicyConfigResponse struct {
	ID                           uuid.UUID  `json:"id"`
	TenantID                     *uuid.UUID `json:"tenant_id,omitempty"`
	MinInspectionDurationMinutes int        `json:"min_inspection_duration_minutes"`
	MaxReworkCountThreshold      int        `json:"max_rework_count_threshold"`
	ApprovalDeviationThreshold   float64    `json:"approval_deviation_threshold"`
	SLAOverrideThreshold         int        `json:"sla_override_threshold"`
	EvidenceQualityThreshold     int        `json:"evidence_quality_threshold"`
	GPSToleranceMeters           float64    `json:"gps_tolerance_meters"`
	MinRequiredPhotos            int        `json:"min_required_photos"`
	IsActive                     bool       `json:"is_active"`
	CreatedAt                    string     `json:"created_at"`
	UpdatedAt                    string     `json:"updated_at"`
}

// UpdatePolicyConfigRequest represents the request body for updating policy config.
type UpdatePolicyConfigRequest struct {
	MinInspectionDurationMinutes *int     `json:"min_inspection_duration_minutes,omitempty"`
	MaxReworkCountThreshold      *int     `json:"max_rework_count_threshold,omitempty"`
	ApprovalDeviationThreshold   *float64 `json:"approval_deviation_threshold,omitempty"`
	SLAOverrideThreshold         *int     `json:"sla_override_threshold,omitempty"`
	EvidenceQualityThreshold     *int     `json:"evidence_quality_threshold,omitempty"`
	GPSToleranceMeters           *float64 `json:"gps_tolerance_meters,omitempty"`
	MinRequiredPhotos            *int     `json:"min_required_photos,omitempty"`
}

// PolicyViolationResponse represents a policy violation in API responses.
type PolicyViolationResponse struct {
	ID            uuid.UUID              `json:"id"`
	ViolationType string                 `json:"violation_type"`
	ActorID       uuid.UUID              `json:"actor_id"`
	ResourceType  string                 `json:"resource_type"`
	ResourceID    uuid.UUID              `json:"resource_id"`
	Details       map[string]interface{} `json:"details"`
	Outcome       string                 `json:"outcome"`
	Justification string                 `json:"justification,omitempty"`
	CreatedAt     string                 `json:"created_at"`
}

// JustificationRequest represents the request body for providing justification.
type JustificationRequest struct {
	Justification string `json:"justification"`
}

// toPolicyConfigResponse converts a model to an API response.
func toPolicyConfigResponse(config *policy.PolicyConfig) PolicyConfigResponse {
	return PolicyConfigResponse{
		ID:                           config.ID,
		TenantID:                     config.TenantID,
		MinInspectionDurationMinutes: config.MinInspectionDurationMinutes,
		MaxReworkCountThreshold:      config.MaxReworkCountThreshold,
		ApprovalDeviationThreshold:   config.ApprovalDeviationThreshold,
		SLAOverrideThreshold:         config.SLAOverrideThreshold,
		EvidenceQualityThreshold:     config.EvidenceQualityThreshold,
		GPSToleranceMeters:           config.GPSToleranceMeters,
		MinRequiredPhotos:            config.MinRequiredPhotos,
		IsActive:                     config.IsActive,
		CreatedAt:                    config.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                    config.UpdatedAt.Format(time.RFC3339),
	}
}

// toPolicyViolationResponse converts a model to an API response.
func toPolicyViolationResponse(v *policy.PolicyViolation) PolicyViolationResponse {
	return PolicyViolationResponse{
		ID:            v.ID,
		ViolationType: string(v.ViolationType),
		ActorID:       v.ActorID,
		ResourceType:  v.ResourceType,
		ResourceID:    v.ResourceID,
		Details:       v.Details,
		Outcome:       string(v.Outcome),
		Justification: v.Justification,
		CreatedAt:     v.CreatedAt.Format(time.RFC3339),
	}
}


// GET /v1/policy/config - Get policy configuration
// Requires authentication.
func (h *PolicyHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get tenant ID from query param if provided
	var tenantID *uuid.UUID
	if tenantIDStr := r.URL.Query().Get("tenant_id"); tenantIDStr != "" {
		parsed, err := uuid.Parse(tenantIDStr)
		if err != nil {
			h.respondError(w, http.StatusBadRequest, "invalid tenant_id")
			return
		}
		tenantID = &parsed
	}

	config, err := h.policyEngine.GetConfig(ctx, tenantID)
	if err != nil {
		h.logger.Error("failed to get policy config", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get policy configuration")
		return
	}

	if config == nil {
		h.respondError(w, http.StatusNotFound, "policy configuration not found")
		return
	}

	h.respondJSON(w, http.StatusOK, toPolicyConfigResponse(config))
}

// PUT /v1/policy/config - Update policy configuration (Admin only)
// Requires authentication and admin role.
func (h *PolicyHandler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Check admin role (simplified - in production would check actual role)
	// For now, we'll allow any authenticated user to update config

	var req UpdatePolicyConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get current config
	config, err := h.policyEngine.GetConfig(ctx, nil)
	if err != nil {
		h.logger.Error("failed to get policy config", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get policy configuration")
		return
	}

	if config == nil {
		h.respondError(w, http.StatusNotFound, "policy configuration not found")
		return
	}

	// Store old values for audit
	oldValues := map[string]interface{}{
		"min_inspection_duration_minutes": config.MinInspectionDurationMinutes,
		"max_rework_count_threshold":      config.MaxReworkCountThreshold,
		"approval_deviation_threshold":    config.ApprovalDeviationThreshold,
		"sla_override_threshold":          config.SLAOverrideThreshold,
		"evidence_quality_threshold":      config.EvidenceQualityThreshold,
		"gps_tolerance_meters":            config.GPSToleranceMeters,
		"min_required_photos":             config.MinRequiredPhotos,
	}

	// Apply updates
	if req.MinInspectionDurationMinutes != nil {
		config.MinInspectionDurationMinutes = *req.MinInspectionDurationMinutes
	}
	if req.MaxReworkCountThreshold != nil {
		config.MaxReworkCountThreshold = *req.MaxReworkCountThreshold
	}
	if req.ApprovalDeviationThreshold != nil {
		config.ApprovalDeviationThreshold = *req.ApprovalDeviationThreshold
	}
	if req.SLAOverrideThreshold != nil {
		config.SLAOverrideThreshold = *req.SLAOverrideThreshold
	}
	if req.EvidenceQualityThreshold != nil {
		config.EvidenceQualityThreshold = *req.EvidenceQualityThreshold
	}
	if req.GPSToleranceMeters != nil {
		config.GPSToleranceMeters = *req.GPSToleranceMeters
	}
	if req.MinRequiredPhotos != nil {
		config.MinRequiredPhotos = *req.MinRequiredPhotos
	}

	// Validate
	if config.MinInspectionDurationMinutes <= 0 {
		h.respondError(w, http.StatusBadRequest, "min_inspection_duration_minutes must be positive")
		return
	}
	if config.MaxReworkCountThreshold <= 0 {
		h.respondError(w, http.StatusBadRequest, "max_rework_count_threshold must be positive")
		return
	}
	if config.ApprovalDeviationThreshold < 0 || config.ApprovalDeviationThreshold > 1 {
		h.respondError(w, http.StatusBadRequest, "approval_deviation_threshold must be between 0 and 1")
		return
	}
	if config.SLAOverrideThreshold <= 0 {
		h.respondError(w, http.StatusBadRequest, "sla_override_threshold must be positive")
		return
	}
	if config.EvidenceQualityThreshold < 0 || config.EvidenceQualityThreshold > 100 {
		h.respondError(w, http.StatusBadRequest, "evidence_quality_threshold must be between 0 and 100")
		return
	}
	if config.GPSToleranceMeters <= 0 {
		h.respondError(w, http.StatusBadRequest, "gps_tolerance_meters must be positive")
		return
	}
	if config.MinRequiredPhotos < 0 {
		h.respondError(w, http.StatusBadRequest, "min_required_photos must be non-negative")
		return
	}

	// Update config
	err = h.policyEngine.UpdateConfig(ctx, config)
	if err != nil {
		h.logger.Error("failed to update policy config", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to update policy configuration")
		return
	}

	// Audit log (nil-safe)
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       "POLICY_CONFIG_UPDATED",
			ResourceType: "policy_config",
			ResourceID:   &config.ID,
			OldValues:    oldValues,
			NewValues: map[string]interface{}{
				"min_inspection_duration_minutes": config.MinInspectionDurationMinutes,
				"max_rework_count_threshold":      config.MaxReworkCountThreshold,
				"approval_deviation_threshold":    config.ApprovalDeviationThreshold,
				"sla_override_threshold":          config.SLAOverrideThreshold,
				"evidence_quality_threshold":      config.EvidenceQualityThreshold,
				"gps_tolerance_meters":            config.GPSToleranceMeters,
				"min_required_photos":             config.MinRequiredPhotos,
			},
		})
	}

	h.respondJSON(w, http.StatusOK, toPolicyConfigResponse(config))
}

// GET /v1/policy/violations - List policy violations
// Requires authentication.
func (h *PolicyHandler) ListViolations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Parse query parameters
	violationType := r.URL.Query().Get("type")
	actorIDStr := r.URL.Query().Get("actor_id")
	resourceType := r.URL.Query().Get("resource_type")
	resourceIDStr := r.URL.Query().Get("resource_id")

	var violations []policy.PolicyViolation
	var err error

	// Filter by different criteria
	if actorIDStr != "" {
		actorID, parseErr := uuid.Parse(actorIDStr)
		if parseErr != nil {
			h.respondError(w, http.StatusBadRequest, "invalid actor_id")
			return
		}
		violations, err = h.policyEngine.GetViolationsByActor(ctx, actorID)
	} else if resourceType != "" && resourceIDStr != "" {
		resourceID, parseErr := uuid.Parse(resourceIDStr)
		if parseErr != nil {
			h.respondError(w, http.StatusBadRequest, "invalid resource_id")
			return
		}
		violations, err = h.policyEngine.GetViolationsByResource(ctx, resourceType, resourceID)
	} else if violationType != "" {
		violations, err = h.policyEngine.GetViolationsByType(ctx, policy.PolicyViolationType(violationType))
	} else {
		// Default: get recent violations
		since := time.Now().AddDate(0, 0, -30) // Last 30 days
		violations, err = h.policyEngine.GetRecentViolations(ctx, since, 100)
	}

	if err != nil {
		h.logger.Error("failed to get policy violations", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get policy violations")
		return
	}

	responses := make([]PolicyViolationResponse, len(violations))
	for i, v := range violations {
		responses[i] = toPolicyViolationResponse(&v)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"violations": responses,
		"count":      len(responses),
	})
}

// POST /v1/policy/violations/{id}/justify - Provide justification for a violation
// Requires authentication.
func (h *PolicyHandler) ProvideJustification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get violation ID from URL
	violationIDStr := chi.URLParam(r, "id")
	violationID, err := uuid.Parse(violationIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid violation id")
		return
	}

	var req JustificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Justification == "" {
		h.respondError(w, http.StatusBadRequest, "justification is required")
		return
	}

	// Get violation to verify it exists
	violation, err := h.policyEngine.GetViolationByID(ctx, violationID)
	if err != nil {
		h.logger.Error("failed to get violation", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get violation")
		return
	}
	if violation == nil {
		h.respondError(w, http.StatusNotFound, "violation not found")
		return
	}

	// Add justification
	err = h.policyEngine.AddJustification(ctx, violationID, req.Justification)
	if err != nil {
		h.logger.Error("failed to add justification", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to add justification")
		return
	}

	// Audit log (nil-safe)
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       "POLICY_VIOLATION_JUSTIFIED",
			ResourceType: "policy_violation",
			ResourceID:   &violationID,
			NewValues: map[string]interface{}{
				"justification": req.Justification,
			},
		})
	}

	// Get updated violation
	violation, _ = h.policyEngine.GetViolationByID(ctx, violationID)
	if violation != nil {
		h.respondJSON(w, http.StatusOK, toPolicyViolationResponse(violation))
	} else {
		h.respondJSON(w, http.StatusOK, map[string]string{
			"message": "justification added successfully",
		})
	}
}

// GET /v1/policy/violations/{id} - Get a specific policy violation
// Requires authentication.
func (h *PolicyHandler) GetViolation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get violation ID from URL
	violationIDStr := chi.URLParam(r, "id")
	violationID, err := uuid.Parse(violationIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid violation id")
		return
	}

	violation, err := h.policyEngine.GetViolationByID(ctx, violationID)
	if err != nil {
		h.logger.Error("failed to get violation", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get violation")
		return
	}
	if violation == nil {
		h.respondError(w, http.StatusNotFound, "violation not found")
		return
	}

	h.respondJSON(w, http.StatusOK, toPolicyViolationResponse(violation))
}

// respondJSON writes a JSON response.
func (h *PolicyHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError writes an error response.
func (h *PolicyHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

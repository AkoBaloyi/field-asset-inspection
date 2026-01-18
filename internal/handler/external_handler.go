// Package handler provides HTTP handlers for the field asset inspection API.
package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/external"
)

// ExternalHandler handles external verification-related HTTP requests.
// Implements: Requirements 4.1, 4.2, 4.4, 4.5, 4.6
type ExternalHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
	linkService external.LinkServiceInterface
	hashService external.HashServiceInterface
}

// NewExternalHandler creates a new external handler.
func NewExternalHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, linkService external.LinkServiceInterface, hashService external.HashServiceInterface) *ExternalHandler {
	return &ExternalHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
		linkService: linkService,
		hashService: hashService,
	}
}

// GenerateLinkRequest represents the request body for generating a shareable link.
type GenerateLinkRequest struct {
	ExpiresInHours int `json:"expires_in_hours"`
}

// ExternalLinkResponse represents an external link in API responses.
type ExternalLinkResponse struct {
	ID           uuid.UUID `json:"id"`
	Token        string    `json:"token"`
	InspectionID uuid.UUID `json:"inspection_id"`
	ShareURL     string    `json:"share_url"`
	ExpiresAt    string    `json:"expires_at"`
	IsRevoked    bool      `json:"is_revoked"`
	AccessCount  int       `json:"access_count"`
	CreatedAt    string    `json:"created_at"`
}

// toExternalLinkResponse converts a model to an API response.
func toExternalLinkResponse(link *external.ExternalLink, baseURL string) ExternalLinkResponse {
	return ExternalLinkResponse{
		ID:           link.ID,
		Token:        link.Token,
		InspectionID: link.InspectionID,
		ShareURL:     baseURL + "/v1/external/" + link.Token,
		ExpiresAt:    link.ExpiresAt.Format(time.RFC3339),
		IsRevoked:    link.IsRevoked,
		AccessCount:  link.AccessCount,
		CreatedAt:    link.CreatedAt.Format(time.RFC3339),
	}
}


// POST /v1/inspections/{id}/share - Generate shareable link
// Requires authentication. Creates a time-limited, read-only link for external access.
// Implements: Requirement 4.1
func (h *ExternalHandler) GenerateShareLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	var req GenerateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Default to 24 hours if not specified
	if req.ExpiresInHours <= 0 {
		req.ExpiresInHours = 24
	}

	// Maximum 168 hours (1 week)
	if req.ExpiresInHours > 168 {
		h.respondError(w, http.StatusBadRequest, "expires_in_hours cannot exceed 168 (1 week)")
		return
	}

	// Generate link
	linkReq := external.GenerateLinkRequest{
		InspectionID: inspectionID,
		CreatedBy:    userID,
		ExpiresIn:    time.Duration(req.ExpiresInHours) * time.Hour,
	}

	link, err := h.linkService.GenerateLink(ctx, linkReq)
	if err != nil {
		h.logger.Error("failed to generate share link", "error", err, "inspection_id", inspectionID)
		h.respondError(w, http.StatusInternalServerError, "failed to generate share link")
		return
	}

	// Audit log (nil-safe)
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       "EXTERNAL_LINK_GENERATED",
			ResourceType: "inspection",
			ResourceID:   &inspectionID,
			NewValues: map[string]interface{}{
				"link_id":    link.ID,
				"expires_at": link.ExpiresAt,
			},
		})
	}

	// Get base URL from request
	baseURL := getBaseURL(r)
	h.respondJSON(w, http.StatusCreated, toExternalLinkResponse(link, baseURL))
}

// GET /v1/external/{token} - Access shared inspection (read-only)
// Public endpoint. Returns inspection data without allowing modifications.
// Implements: Requirements 4.2, 4.5
func (h *ExternalHandler) AccessSharedInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get token from URL
	token := chi.URLParam(r, "token")
	if token == "" {
		h.respondError(w, http.StatusBadRequest, "token is required")
		return
	}

	// Validate link
	result, err := h.linkService.ValidateLink(ctx, token)
	if err != nil {
		h.logger.Error("failed to validate link", "error", err, "token", token[:8]+"...")
		h.respondError(w, http.StatusInternalServerError, "failed to validate link")
		return
	}

	if !result.Valid {
		// Return appropriate error based on reason
		if result.ErrorMessage == "link not found" {
			h.respondError(w, http.StatusNotFound, "link not found")
			return
		}
		if result.ErrorMessage == "link has been revoked" {
			h.respondError(w, http.StatusForbidden, "link has been revoked")
			return
		}
		// Expired
		h.respondError(w, http.StatusGone, result.ErrorMessage)
		return
	}

	// Log access
	ipAddress := getClientIP(r)
	userAgent := r.UserAgent()
	_, err = h.linkService.LogAccess(ctx, result.Link.ID, ipAddress, userAgent)
	if err != nil {
		h.logger.Error("failed to log access", "error", err, "link_id", result.Link.ID)
		// Continue anyway - don't fail the request due to logging failure
	}

	// Get inspection data (read-only view)
	inspectionData, err := h.getInspectionReadOnlyView(ctx, result.Link.InspectionID)
	if err != nil {
		h.logger.Error("failed to get inspection data", "error", err, "inspection_id", result.Link.InspectionID)
		h.respondError(w, http.StatusInternalServerError, "failed to get inspection data")
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"inspection":  inspectionData,
		"access_type": "read_only",
		"expires_at":  result.Link.ExpiresAt.Format(time.RFC3339),
	})
}

// DELETE /v1/external/{token} - Revoke link
// Requires authentication. Immediately invalidates the link.
// Implements: Requirement 4.6
func (h *ExternalHandler) RevokeLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get token from URL
	token := chi.URLParam(r, "token")
	if token == "" {
		h.respondError(w, http.StatusBadRequest, "token is required")
		return
	}

	// Get link first to get inspection ID for audit
	link, err := h.linkService.GetByToken(ctx, token)
	if err != nil {
		h.logger.Error("failed to get link", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to revoke link")
		return
	}
	if link == nil {
		h.respondError(w, http.StatusNotFound, "link not found")
		return
	}

	// Revoke link
	err = h.linkService.RevokeLink(ctx, token)
	if err != nil {
		h.logger.Error("failed to revoke link", "error", err, "token", token[:8]+"...")
		h.respondError(w, http.StatusInternalServerError, "failed to revoke link")
		return
	}

	// Audit log (nil-safe)
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       "EXTERNAL_LINK_REVOKED",
			ResourceType: "inspection",
			ResourceID:   &link.InspectionID,
			NewValues: map[string]interface{}{
				"link_id": link.ID,
			},
		})
	}

	h.respondJSON(w, http.StatusOK, map[string]string{
		"message": "link revoked successfully",
	})
}


// GET /v1/verify/{hash} - Public hash verification endpoint
// Public endpoint. Validates report hash and returns verification result.
// Implements: Requirement 4.4
func (h *ExternalHandler) VerifyReportHash(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get hash from URL
	hashValue := chi.URLParam(r, "hash")
	if hashValue == "" {
		h.respondError(w, http.StatusBadRequest, "hash is required")
		return
	}

	// Validate hash format (should be 64 hex characters)
	if len(hashValue) != 64 {
		h.respondError(w, http.StatusBadRequest, "invalid hash format: must be 64 hexadecimal characters")
		return
	}

	// Verify hash
	verification, err := h.hashService.VerifyHash(ctx, hashValue)
	if err != nil {
		h.logger.Error("failed to verify hash", "error", err, "hash", hashValue[:8]+"...")
		h.respondError(w, http.StatusInternalServerError, "failed to verify hash")
		return
	}

	response := map[string]interface{}{
		"report_hash": verification.ReportHash,
		"is_valid":    verification.IsValid,
		"message":     verification.Message,
	}

	if verification.IsValid {
		response["generated_at"] = verification.GeneratedAt.Format(time.RFC3339)
		response["inspection_id"] = verification.InspectionID
	}

	h.respondJSON(w, http.StatusOK, response)
}

// GET /v1/inspections/{id}/links - Get all links for an inspection
// Requires authentication.
func (h *ExternalHandler) GetInspectionLinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Get links
	links, err := h.linkService.GetLinksByInspection(ctx, inspectionID)
	if err != nil {
		h.logger.Error("failed to get links", "error", err, "inspection_id", inspectionID)
		h.respondError(w, http.StatusInternalServerError, "failed to get links")
		return
	}

	baseURL := getBaseURL(r)
	responses := make([]ExternalLinkResponse, len(links))
	for i, link := range links {
		responses[i] = toExternalLinkResponse(&link, baseURL)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"links": responses,
		"count": len(responses),
	})
}

// GET /v1/external/{token}/logs - Get access logs for a link
// Requires authentication.
func (h *ExternalHandler) GetAccessLogs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get token from URL
	token := chi.URLParam(r, "token")
	if token == "" {
		h.respondError(w, http.StatusBadRequest, "token is required")
		return
	}

	// Get link first
	link, err := h.linkService.GetByToken(ctx, token)
	if err != nil {
		h.logger.Error("failed to get link", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get access logs")
		return
	}
	if link == nil {
		h.respondError(w, http.StatusNotFound, "link not found")
		return
	}

	// Get access logs
	logs, err := h.linkService.GetAccessLogs(ctx, link.ID)
	if err != nil {
		h.logger.Error("failed to get access logs", "error", err, "link_id", link.ID)
		h.respondError(w, http.StatusInternalServerError, "failed to get access logs")
		return
	}

	logResponses := make([]map[string]interface{}, len(logs))
	for i, log := range logs {
		logResponses[i] = map[string]interface{}{
			"id":          log.ID,
			"ip_address":  log.IPAddress,
			"user_agent":  log.UserAgent,
			"accessed_at": log.AccessedAt.Format(time.RFC3339),
		}
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"logs":  logResponses,
		"count": len(logResponses),
	})
}

// getInspectionReadOnlyView retrieves inspection data for external read-only access.
// This excludes internal notes and sensitive information.
func (h *ExternalHandler) getInspectionReadOnlyView(ctx context.Context, inspectionID uuid.UUID) (map[string]interface{}, error) {
	query := `
		SELECT i.id, i.asset_id, i.template_id, i.status, i.created_at, i.updated_at,
			   a.name as asset_name, a.asset_type, a.location
		FROM inspections i
		LEFT JOIN assets a ON i.asset_id = a.id
		WHERE i.id = $1
	`

	var id uuid.UUID
	var assetID, templateID uuid.UUID
	var status string
	var createdAt, updatedAt time.Time
	var assetName, assetType, location sql.NullString

	err := h.db.QueryRowContext(ctx, query, inspectionID).Scan(
		&id, &assetID, &templateID, &status, &createdAt, &updatedAt,
		&assetName, &assetType, &location,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	result := map[string]interface{}{
		"id":          id,
		"asset_id":    assetID,
		"template_id": templateID,
		"status":      status,
		"created_at":  createdAt.Format(time.RFC3339),
		"updated_at":  updatedAt.Format(time.RFC3339),
	}

	if assetName.Valid {
		result["asset_name"] = assetName.String
	}
	if assetType.Valid {
		result["asset_type"] = assetType.String
	}
	if location.Valid {
		result["location"] = location.String
	}

	return result, nil
}

// getBaseURL extracts the base URL from the request.
func getBaseURL(r *http.Request) string {
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}

// getClientIP extracts the client IP address from the request.
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header first (for proxied requests)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return xff
	}
	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	// Fall back to RemoteAddr
	return r.RemoteAddr
}

// respondJSON writes a JSON response.
func (h *ExternalHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError writes an error response.
func (h *ExternalHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

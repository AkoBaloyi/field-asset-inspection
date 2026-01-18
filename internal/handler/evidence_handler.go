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
	"github.com/yourorg/field-asset-inspection/internal/evidence"
)

// EvidenceHandler handles evidence quality-related HTTP requests.
// Implements: Requirements 3.1, 3.2, 3.3, 3.5
type EvidenceHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
	service     evidence.ServiceInterface
}

// NewEvidenceHandler creates a new evidence handler.
func NewEvidenceHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, service evidence.ServiceInterface) *EvidenceHandler {
	return &EvidenceHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
		service:     service,
	}
}

// CreateScoreHTTPRequest represents the request body for creating an evidence quality score.
type CreateScoreHTTPRequest struct {
	ClarityScore       int                       `json:"clarity_score"`
	RelevanceScore     int                       `json:"relevance_score"`
	CompletenessScore  int                       `json:"completeness_score"`
	VerifiabilityScore int                       `json:"verifiability_score"`
	PhotoFlags         []PhotoFlagHTTPRequest    `json:"photo_flags,omitempty"`
}

// PhotoFlagHTTPRequest represents a photo flag in HTTP requests.
type PhotoFlagHTTPRequest struct {
	PhotoURL string `json:"photo_url"`
	Category string `json:"category"`
	Notes    string `json:"notes,omitempty"`
}

// FlagPhotoHTTPRequest represents the request body for flagging a photo.
type FlagPhotoHTTPRequest struct {
	Category string `json:"category"`
	Notes    string `json:"notes,omitempty"`
}


// EvidenceQualityScoreResponse represents an evidence quality score in API responses.
type EvidenceQualityScoreResponse struct {
	ID                 uuid.UUID           `json:"id"`
	InspectionID       uuid.UUID           `json:"inspection_id"`
	ReviewerID         uuid.UUID           `json:"reviewer_id"`
	ClarityScore       int                 `json:"clarity_score"`
	RelevanceScore     int                 `json:"relevance_score"`
	CompletenessScore  int                 `json:"completeness_score"`
	VerifiabilityScore int                 `json:"verifiability_score"`
	AggregateScore     int                 `json:"aggregate_score"`
	PhotoFlags         []PhotoFlagResponse `json:"photo_flags"`
	CreatedAt          string              `json:"created_at"`
}

// PhotoFlagResponse represents a photo flag in API responses.
type PhotoFlagResponse struct {
	PhotoURL string `json:"photo_url"`
	Category string `json:"category"`
	Notes    string `json:"notes,omitempty"`
}

// toEvidenceQualityScoreResponse converts a model to an API response.
func toEvidenceQualityScoreResponse(s *evidence.EvidenceQualityScore) EvidenceQualityScoreResponse {
	flags := make([]PhotoFlagResponse, len(s.PhotoFlags))
	for i, f := range s.PhotoFlags {
		flags[i] = PhotoFlagResponse{
			PhotoURL: f.PhotoURL,
			Category: string(f.Category),
			Notes:    f.Notes,
		}
	}

	return EvidenceQualityScoreResponse{
		ID:                 s.ID,
		InspectionID:       s.InspectionID,
		ReviewerID:         s.ReviewerID,
		ClarityScore:       s.ClarityScore,
		RelevanceScore:     s.RelevanceScore,
		CompletenessScore:  s.CompletenessScore,
		VerifiabilityScore: s.VerifiabilityScore,
		AggregateScore:     s.AggregateScore,
		PhotoFlags:         flags,
		CreatedAt:          s.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

// POST /v1/inspections/{id}/evidence-quality - Score evidence quality
// Requires authentication. Engineers can score evidence quality for inspections.
func (h *EvidenceHandler) ScoreEvidence(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	var req CreateScoreHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Convert photo flags
	photoFlags := make([]evidence.PhotoFlag, len(req.PhotoFlags))
	for i, f := range req.PhotoFlags {
		photoFlags[i] = evidence.PhotoFlag{
			PhotoURL: f.PhotoURL,
			Category: evidence.PhotoFlagCategory(f.Category),
			Notes:    f.Notes,
		}
	}

	// Create score request
	createReq := evidence.CreateScoreRequest{
		InspectionID:       inspectionID,
		ReviewerID:         userID,
		ClarityScore:       req.ClarityScore,
		RelevanceScore:     req.RelevanceScore,
		CompletenessScore:  req.CompletenessScore,
		VerifiabilityScore: req.VerifiabilityScore,
		PhotoFlags:         photoFlags,
	}

	// Create score
	score, err := h.service.ScoreEvidence(ctx, createReq)
	if err != nil {
		h.logger.Error("failed to score evidence", "error", err, "inspection_id", inspectionID)
		
		// Check for validation errors
		if err.Error() == "invalid score request: clarity_score must be between 0 and 100" ||
			err.Error() == "invalid score request: relevance_score must be between 0 and 100" ||
			err.Error() == "invalid score request: completeness_score must be between 0 and 100" ||
			err.Error() == "invalid score request: verifiability_score must be between 0 and 100" {
			h.respondError(w, http.StatusBadRequest, err.Error())
			return
		}
		
		// Check for not found
		if err.Error() == "inspection not found: "+inspectionID.String() {
			h.respondError(w, http.StatusNotFound, "inspection not found")
			return
		}

		h.respondError(w, http.StatusInternalServerError, "failed to score evidence")
		return
	}

	// Audit log (nil-safe)
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       "EVIDENCE_QUALITY_SCORED",
			ResourceType: "inspection",
			ResourceID:   &inspectionID,
			NewValues: map[string]interface{}{
				"clarity_score":       score.ClarityScore,
				"relevance_score":     score.RelevanceScore,
				"completeness_score":  score.CompletenessScore,
				"verifiability_score": score.VerifiabilityScore,
				"aggregate_score":     score.AggregateScore,
				"photo_flags_count":   len(score.PhotoFlags),
			},
		})
	}

	h.respondJSON(w, http.StatusCreated, toEvidenceQualityScoreResponse(score))
}


// POST /v1/inspections/{id}/photos/{photoId}/flag - Flag a photo
// Requires authentication. Engineers can flag photos with quality issues.
func (h *EvidenceHandler) FlagPhoto(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Get photo ID from URL (used as photo URL identifier)
	photoID := chi.URLParam(r, "photoId")
	if photoID == "" {
		h.respondError(w, http.StatusBadRequest, "photo id is required")
		return
	}

	var req FlagPhotoHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate category
	category := evidence.PhotoFlagCategory(req.Category)
	if !category.IsValid() {
		h.respondError(w, http.StatusBadRequest, "invalid category: must be one of BLURRY, WRONG_ASSET, POOR_ANGLE, INSUFFICIENT_CONTEXT")
		return
	}

	// Create flag request
	flagReq := evidence.FlagPhotoRequest{
		InspectionID: inspectionID,
		ReviewerID:   userID,
		PhotoURL:     photoID, // Using photoId as the photo URL/identifier
		Category:     category,
		Notes:        req.Notes,
	}

	// Flag photo
	flag, err := h.service.FlagPhoto(ctx, flagReq)
	if err != nil {
		h.logger.Error("failed to flag photo", "error", err, "inspection_id", inspectionID, "photo_id", photoID)
		
		// Check for not found errors
		if err.Error() == "no quality score found for inspection "+inspectionID.String()+" by reviewer "+userID.String() {
			h.respondError(w, http.StatusNotFound, "no quality score found - please score evidence first")
			return
		}

		h.respondError(w, http.StatusInternalServerError, "failed to flag photo")
		return
	}

	// Audit log (nil-safe)
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       "PHOTO_FLAGGED",
			ResourceType: "inspection",
			ResourceID:   &inspectionID,
			NewValues: map[string]interface{}{
				"photo_url": flag.PhotoURL,
				"category":  flag.Category,
				"notes":     flag.Notes,
			},
		})
	}

	h.respondJSON(w, http.StatusCreated, PhotoFlagResponse{
		PhotoURL: flag.PhotoURL,
		Category: string(flag.Category),
		Notes:    flag.Notes,
	})
}

// GET /v1/inspections/{id}/evidence-quality - Get quality scores for an inspection
// Requires authentication.
func (h *EvidenceHandler) GetEvidenceQuality(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Get score
	score, err := h.service.GetByInspection(ctx, inspectionID)
	if err != nil {
		h.logger.Error("failed to get evidence quality", "error", err, "inspection_id", inspectionID)
		h.respondError(w, http.StatusInternalServerError, "failed to get evidence quality")
		return
	}

	if score == nil {
		h.respondError(w, http.StatusNotFound, "no quality score found for this inspection")
		return
	}

	h.respondJSON(w, http.StatusOK, toEvidenceQualityScoreResponse(score))
}

// GET /v1/inspections/{id}/evidence-quality/threshold - Check if quality meets threshold
// Requires authentication. Returns whether the inspection can be approved based on quality.
func (h *EvidenceHandler) CheckQualityThreshold(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get inspection ID from URL
	inspectionIDStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(inspectionIDStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Get threshold from config
	threshold, err := h.service.GetThresholdFromConfig(ctx, nil)
	if err != nil {
		h.logger.Error("failed to get threshold config", "error", err)
		threshold = 60 // Default threshold
	}

	// Check threshold
	meetsThreshold, score, err := h.service.CheckThreshold(ctx, inspectionID, threshold)
	if err != nil {
		h.logger.Error("failed to check threshold", "error", err, "inspection_id", inspectionID)
		
		// Check for not found
		if err.Error() == "no quality score found for inspection "+inspectionID.String() {
			h.respondJSON(w, http.StatusOK, map[string]interface{}{
				"inspection_id":    inspectionID,
				"meets_threshold":  false,
				"threshold":        threshold,
				"message":          "no quality score found - evidence has not been assessed",
				"can_approve":      false,
				"requires_rework":  true,
			})
			return
		}

		h.respondError(w, http.StatusInternalServerError, "failed to check threshold")
		return
	}

	response := map[string]interface{}{
		"inspection_id":   inspectionID,
		"meets_threshold": meetsThreshold,
		"threshold":       threshold,
		"can_approve":     meetsThreshold,
		"requires_rework": !meetsThreshold,
	}

	if score != nil {
		response["aggregate_score"] = score.AggregateScore
		response["clarity_score"] = score.ClarityScore
		response["relevance_score"] = score.RelevanceScore
		response["completeness_score"] = score.CompletenessScore
		response["verifiability_score"] = score.VerifiabilityScore
	}

	if meetsThreshold {
		response["message"] = "evidence quality meets threshold - approval allowed"
	} else {
		response["message"] = "evidence quality below threshold - rework required"
	}

	h.respondJSON(w, http.StatusOK, response)
}

// respondJSON writes a JSON response.
func (h *EvidenceHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError writes an error response.
func (h *EvidenceHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

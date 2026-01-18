package handler

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"time"

	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// MEDIA HANDLER - S3 Presigned URL workflow for photo/video evidence
// ============================================================================

type MediaHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
	s3Bucket    string
	s3Region    string
	s3Endpoint  string // For MinIO/LocalStack compatibility
}

type MediaConfig struct {
	S3Bucket   string
	S3Region   string
	S3Endpoint string
}

func NewMediaHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, config MediaConfig) *MediaHandler {
	bucket := config.S3Bucket
	if bucket == "" {
		bucket = os.Getenv("S3_BUCKET")
	}
	if bucket == "" {
		bucket = "field-inspection-media"
	}

	region := config.S3Region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	if region == "" {
		region = "us-east-1"
	}

	return &MediaHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
		s3Bucket:    bucket,
		s3Region:    region,
		s3Endpoint:  config.S3Endpoint,
	}
}

// ============================================================================
// DTOs
// ============================================================================

type PresignRequest struct {
	InspectionID *uuid.UUID `json:"inspection_id,omitempty"`
	ItemID       *uuid.UUID `json:"item_id,omitempty"`
	FileName     string     `json:"file_name"`
	ContentType  string     `json:"content_type"`
	FileSizeBytes int64     `json:"file_size_bytes"`
	CapturedAt   *time.Time `json:"captured_at,omitempty"`
	CapturedLat  *float64   `json:"captured_lat,omitempty"`
	CapturedLng  *float64   `json:"captured_lng,omitempty"`
	DeviceID     *string    `json:"device_id,omitempty"`
}

type PresignResponse struct {
	MediaID      uuid.UUID `json:"media_id"`
	UploadURL    string    `json:"upload_url"`
	S3Key        string    `json:"s3_key"`
	ExpiresAt    time.Time `json:"expires_at"`
	Method       string    `json:"method"`
	Headers      map[string]string `json:"headers"`
}

type ConfirmRequest struct {
	MediaID     uuid.UUID `json:"media_id"`
	ContentHash *string   `json:"content_hash,omitempty"` // SHA-256 from client
}

type MediaDTO struct {
	ID           uuid.UUID  `json:"id"`
	InspectionID *uuid.UUID `json:"inspection_id,omitempty"`
	ItemID       *uuid.UUID `json:"item_id,omitempty"`
	FileName     string     `json:"file_name"`
	ContentType  string     `json:"content_type"`
	FileSizeBytes *int64    `json:"file_size_bytes,omitempty"`
	Status       string     `json:"status"`
	S3Key        string     `json:"s3_key"`
	ContentHash  *string    `json:"content_hash,omitempty"`
	CapturedAt   *time.Time `json:"captured_at,omitempty"`
	CapturedLat  *float64   `json:"captured_lat,omitempty"`
	CapturedLng  *float64   `json:"captured_lng,omitempty"`
	ConfirmedAt  *time.Time `json:"confirmed_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// ============================================================================
// PRESIGN - POST /v1/media/presign
// ============================================================================

func (h *MediaHandler) Presign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req PresignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validation
	if req.FileName == "" {
		h.respondError(w, http.StatusBadRequest, "file_name required")
		return
	}

	// Validate content type
	allowedTypes := map[string]bool{
		"image/jpeg": true, "image/png": true, "image/webp": true,
		"image/heic": true, "image/heif": true,
		"video/mp4": true, "video/quicktime": true,
		"application/pdf": true,
	}
	if !allowedTypes[req.ContentType] {
		h.respondError(w, http.StatusBadRequest, "unsupported content type")
		return
	}

	// Max file size: 50MB
	const maxSize = 50 * 1024 * 1024
	if req.FileSizeBytes > maxSize {
		h.respondError(w, http.StatusBadRequest, "file too large (max 50MB)")
		return
	}

	// Validate coordinates if provided
	if req.CapturedLat != nil {
		if *req.CapturedLat < -90 || *req.CapturedLat > 90 {
			h.respondError(w, http.StatusBadRequest, "invalid latitude")
			return
		}
	}
	if req.CapturedLng != nil {
		if *req.CapturedLng < -180 || *req.CapturedLng > 180 {
			h.respondError(w, http.StatusBadRequest, "invalid longitude")
			return
		}
	}

	// Verify inspection ownership if provided
	if req.InspectionID != nil {
		role, _ := auth.GetUserRole(ctx)
		var technicianID uuid.UUID
		err := h.db.QueryRowContext(ctx,
			"SELECT technician_id FROM inspections WHERE id = $1",
			req.InspectionID,
		).Scan(&technicianID)
		if err == sql.ErrNoRows {
			h.respondError(w, http.StatusNotFound, "inspection not found")
			return
		}
		if err != nil {
			h.respondError(w, http.StatusInternalServerError, "database error")
			return
		}
		// Technicians can only upload to their own inspections
		if role == "TECHNICIAN" && technicianID != userID {
			h.respondError(w, http.StatusForbidden, "cannot upload to another technician's inspection")
			return
		}
	}

	// Generate unique S3 key
	mediaID := uuid.New()
	randomSuffix := make([]byte, 8)
	rand.Read(randomSuffix)
	
	ext := path.Ext(req.FileName)
	if ext == "" {
		ext = h.getExtensionFromContentType(req.ContentType)
	}
	
	// S3 key format: inspections/{inspection_id}/{media_id}_{random}.{ext}
	var s3Key string
	if req.InspectionID != nil {
		s3Key = fmt.Sprintf("inspections/%s/%s_%s%s",
			req.InspectionID.String(),
			mediaID.String(),
			hex.EncodeToString(randomSuffix),
			ext,
		)
	} else {
		s3Key = fmt.Sprintf("uploads/%s/%s_%s%s",
			userID.String(),
			mediaID.String(),
			hex.EncodeToString(randomSuffix),
			ext,
		)
	}

	// Presign expiration: 15 minutes
	expiresAt := time.Now().Add(15 * time.Minute)

	// Insert pending media record
	_, err := h.db.ExecContext(ctx, `
		INSERT INTO media_uploads (
			id, inspection_id, item_id, uploaded_by, file_name, content_type,
			file_size_bytes, s3_bucket, s3_key, status, presign_expires_at,
			captured_at, captured_lat, captured_lng, device_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'PENDING', $10, $11, $12, $13, $14)
	`,
		mediaID, req.InspectionID, req.ItemID, userID, req.FileName, req.ContentType,
		req.FileSizeBytes, h.s3Bucket, s3Key, expiresAt,
		req.CapturedAt, req.CapturedLat, req.CapturedLng, req.DeviceID,
	)
	if err != nil {
		h.logger.Error("failed to create media record", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create upload")
		return
	}

	// Generate presigned URL
	// NOTE: In production, use AWS SDK v2 to generate actual presigned URL
	// This is a placeholder that shows the expected structure
	uploadURL := h.generatePresignedURL(s3Key, req.ContentType, expiresAt)

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       audit.Action("MEDIA_PRESIGN"),
		ResourceType: "media",
		ResourceID:   &mediaID,
		NewValues: map[string]interface{}{
			"inspection_id": req.InspectionID,
			"file_name":     req.FileName,
			"content_type":  req.ContentType,
		},
	})

	h.respondJSON(w, http.StatusOK, PresignResponse{
		MediaID:   mediaID,
		UploadURL: uploadURL,
		S3Key:     s3Key,
		ExpiresAt: expiresAt,
		Method:    "PUT",
		Headers: map[string]string{
			"Content-Type": req.ContentType,
		},
	})
}

// ============================================================================
// CONFIRM - POST /v1/media/confirm
// ============================================================================

func (h *MediaHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req ConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Verify ownership and status
	var uploadedBy uuid.UUID
	var status string
	var expiresAt time.Time
	err := h.db.QueryRowContext(ctx, `
		SELECT uploaded_by, status, presign_expires_at
		FROM media_uploads WHERE id = $1
	`, req.MediaID).Scan(&uploadedBy, &status, &expiresAt)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "media not found")
		return
	}
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Only uploader can confirm
	if uploadedBy != userID {
		role, _ := auth.GetUserRole(ctx)
		if role != "ADMIN" {
			h.respondError(w, http.StatusForbidden, "cannot confirm another user's upload")
			return
		}
	}

	// Check status
	if status == "CONFIRMED" {
		h.respondError(w, http.StatusConflict, "media already confirmed")
		return
	}
	if status != "PENDING" {
		h.respondError(w, http.StatusBadRequest, "media cannot be confirmed")
		return
	}

	// Check expiration
	if time.Now().After(expiresAt) {
		// Mark as expired
		h.db.ExecContext(ctx, "UPDATE media_uploads SET status = 'EXPIRED' WHERE id = $1", req.MediaID)
		h.respondError(w, http.StatusGone, "upload expired")
		return
	}

	// TODO: In production, verify file exists in S3 and get actual size/hash
	// For now, trust the client

	// Confirm the upload
	_, err = h.db.ExecContext(ctx, `
		UPDATE media_uploads 
		SET status = 'CONFIRMED', confirmed_at = NOW(), content_hash = $1
		WHERE id = $2
	`, req.ContentHash, req.MediaID)
	if err != nil {
		h.logger.Error("failed to confirm media", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to confirm")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       audit.Action("MEDIA_CONFIRM"),
		ResourceType: "media",
		ResourceID:   &req.MediaID,
	})

	h.logger.Info("media confirmed", "media_id", req.MediaID, "user_id", userID)

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "media confirmed"})
}

// ============================================================================
// LIST MEDIA - GET /v1/inspections/{id}/media
// ============================================================================

func (h *MediaHandler) ListByInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	idStr := r.PathValue("id")
	inspectionID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Verify access
	var technicianID uuid.UUID
	err = h.db.QueryRowContext(ctx,
		"SELECT technician_id FROM inspections WHERE id = $1", inspectionID,
	).Scan(&technicianID)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "inspection not found")
		return
	}
	if role == "TECHNICIAN" && technicianID != userID {
		h.respondError(w, http.StatusForbidden, "access denied")
		return
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT id, inspection_id, item_id, file_name, content_type, file_size_bytes,
		       status, s3_key, content_hash, captured_at, captured_lat, captured_lng,
		       confirmed_at, created_at
		FROM media_uploads
		WHERE inspection_id = $1 AND status = 'CONFIRMED'
		ORDER BY created_at ASC
	`, inspectionID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	media := []MediaDTO{}
	for rows.Next() {
		var m MediaDTO
		err := rows.Scan(
			&m.ID, &m.InspectionID, &m.ItemID, &m.FileName, &m.ContentType, &m.FileSizeBytes,
			&m.Status, &m.S3Key, &m.ContentHash, &m.CapturedAt, &m.CapturedLat, &m.CapturedLng,
			&m.ConfirmedAt, &m.CreatedAt,
		)
		if err != nil {
			continue
		}
		media = append(media, m)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"media": media,
		"count": len(media),
	})
}

// ============================================================================
// HELPERS
// ============================================================================

func (h *MediaHandler) generatePresignedURL(s3Key, contentType string, expiresAt time.Time) string {
	// NOTE: This is a placeholder. In production, use AWS SDK v2:
	//
	// cfg, _ := config.LoadDefaultConfig(ctx)
	// presignClient := s3.NewPresignClient(s3.NewFromConfig(cfg))
	// req, _ := presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
	//     Bucket:      aws.String(h.s3Bucket),
	//     Key:         aws.String(s3Key),
	//     ContentType: aws.String(contentType),
	// }, s3.WithPresignExpires(15*time.Minute))
	// return req.URL

	if h.s3Endpoint != "" {
		return fmt.Sprintf("%s/%s/%s", h.s3Endpoint, h.s3Bucket, s3Key)
	}
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", h.s3Bucket, h.s3Region, s3Key)
}

func (h *MediaHandler) getExtensionFromContentType(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/heic", "image/heif":
		return ".heic"
	case "video/mp4":
		return ".mp4"
	case "video/quicktime":
		return ".mov"
	case "application/pdf":
		return ".pdf"
	default:
		return ""
	}
}

func (h *MediaHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *MediaHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

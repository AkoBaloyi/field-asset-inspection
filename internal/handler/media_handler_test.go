package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func newTestMediaHandler(db *sql.DB) *MediaHandler {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	auditLogger := audit.NewLogger(db)
	return NewMediaHandler(db, logger, auditLogger, MediaConfig{
		S3Bucket: "test-bucket",
		S3Region: "us-east-1",
	})
}

func TestMediaHandler_Presign_Unauthorized(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	body := `{"file_name": "photo.jpg", "content_type": "image/jpeg", "file_size_bytes": 1024}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/presign", bytes.NewBufferString(body))
	// No auth context

	w := httptest.NewRecorder()
	handler.Presign(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestMediaHandler_Presign_InvalidContentType(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	body := `{"file_name": "malware.exe", "content_type": "application/x-executable", "file_size_bytes": 1024}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/presign", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Presign(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid content type, got %d", w.Code)
	}
}

func TestMediaHandler_Presign_FileTooLarge(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	body := `{"file_name": "huge.jpg", "content_type": "image/jpeg", "file_size_bytes": 100000000}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/presign", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Presign(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for file too large, got %d", w.Code)
	}
}

func TestMediaHandler_Presign_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	mock.ExpectExec("INSERT INTO media_uploads").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_log").WillReturnResult(sqlmock.NewResult(1, 1))

	body := `{"file_name": "inspection_photo.jpg", "content_type": "image/jpeg", "file_size_bytes": 1048576}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/presign", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Presign(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp PresignResponse
	json.NewDecoder(w.Body).Decode(&resp)

	if resp.MediaID == uuid.Nil {
		t.Error("expected media_id in response")
	}
	if resp.UploadURL == "" {
		t.Error("expected upload_url in response")
	}
	if resp.Method != "PUT" {
		t.Errorf("expected PUT method, got %s", resp.Method)
	}
}

func TestMediaHandler_Presign_WithInspection_TechnicianOwnership(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	techID := uuid.New()
	otherTechID := uuid.New()
	inspectionID := uuid.New()

	// Inspection belongs to different technician
	mock.ExpectQuery("SELECT technician_id FROM inspections").
		WillReturnRows(sqlmock.NewRows([]string{"technician_id"}).AddRow(otherTechID.String()))

	body := `{"file_name": "photo.jpg", "content_type": "image/jpeg", "file_size_bytes": 1024, "inspection_id": "` + inspectionID.String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/presign", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, techID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Presign(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for other technician's inspection, got %d", w.Code)
	}
}

func TestMediaHandler_Confirm_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	mock.ExpectQuery("SELECT uploaded_by, status, presign_expires_at").WillReturnError(sql.ErrNoRows)

	body := `{"media_id": "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/confirm", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Confirm(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestMediaHandler_Confirm_AlreadyConfirmed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	userID := uuid.New()
	mock.ExpectQuery("SELECT uploaded_by, status, presign_expires_at").
		WillReturnRows(sqlmock.NewRows([]string{"uploaded_by", "status", "presign_expires_at"}).
			AddRow(userID.String(), "CONFIRMED", time.Now().Add(time.Hour)))

	body := `{"media_id": "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/confirm", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Confirm(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 for already confirmed, got %d", w.Code)
	}
}

func TestMediaHandler_Confirm_Expired(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	userID := uuid.New()
	mock.ExpectQuery("SELECT uploaded_by, status, presign_expires_at").
		WillReturnRows(sqlmock.NewRows([]string{"uploaded_by", "status", "presign_expires_at"}).
			AddRow(userID.String(), "PENDING", time.Now().Add(-time.Hour))) // Expired

	mock.ExpectExec("UPDATE media_uploads SET status").WillReturnResult(sqlmock.NewResult(0, 1))

	body := `{"media_id": "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/confirm", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Confirm(w, req)

	if w.Code != http.StatusGone {
		t.Errorf("expected 410 for expired, got %d", w.Code)
	}
}

func TestMediaHandler_Confirm_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestMediaHandler(db)

	userID := uuid.New()
	mock.ExpectQuery("SELECT uploaded_by, status, presign_expires_at").
		WillReturnRows(sqlmock.NewRows([]string{"uploaded_by", "status", "presign_expires_at"}).
			AddRow(userID.String(), "PENDING", time.Now().Add(time.Hour)))

	mock.ExpectExec("UPDATE media_uploads").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_log").WillReturnResult(sqlmock.NewResult(1, 1))

	body := `{"media_id": "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", "content_hash": "abc123"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/media/confirm", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.Confirm(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMediaHandler_GetExtensionFromContentType(t *testing.T) {
	handler := &MediaHandler{}

	tests := []struct {
		contentType string
		expected    string
	}{
		{"image/jpeg", ".jpg"},
		{"image/png", ".png"},
		{"video/mp4", ".mp4"},
		{"application/pdf", ".pdf"},
		{"unknown/type", ""},
	}

	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			ext := handler.getExtensionFromContentType(tt.contentType)
			if ext != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, ext)
			}
		})
	}
}

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestTemplateHandler_ListTemplates(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewTemplateHandler(db, logger)

	// Use time.Time for timestamps
	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "name", "description", "asset_type", "criticality",
		"status", "version", "created_at", "updated_at",
	}).AddRow(
		"6d5c74b7-a4e9-4714-bc15-850658301d82", "Pump Checklist", "Standard pump inspection",
		"PUMP", "MEDIUM", "ACTIVE", 1, now, now,
	)

	mock.ExpectQuery("SELECT id, name, description").WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/templates", nil)
	w := httptest.NewRecorder()

	handler.ListTemplates(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["count"].(float64) != 1 {
		t.Errorf("expected 1 template, got %v", resp["count"])
	}
}

func TestTemplateHandler_CreateTemplate_AdminOnly(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewTemplateHandler(db, logger)

	body := `{"name": "Test Template", "criticality": "LOW", "items": []}`
	req := httptest.NewRequest(http.MethodPost, "/templates", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	// Technician role - should fail
	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.CreateTemplate(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for non-admin, got %d", w.Code)
	}
}

func TestTemplateHandler_CreateTemplate_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewTemplateHandler(db, logger)

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO inspection_templates").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO template_items").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	body := `{
		"name": "Test Template",
		"description": "A test template",
		"criticality": "LOW",
		"items": [{"check_name": "Check 1", "is_required": true}]
	}`
	req := httptest.NewRequest(http.MethodPost, "/templates", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	ctx = context.WithValue(ctx, auth.UserIDKey, "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.CreateTemplate(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestTemplateHandler_CreateTemplate_ValidationError(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewTemplateHandler(db, logger)

	// Missing name
	body := `{"criticality": "LOW"}`
	req := httptest.NewRequest(http.MethodPost, "/templates", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.CreateTemplate(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing name, got %d", w.Code)
	}
}

func TestTemplateHandler_ActivateTemplate_AdminOnly(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewTemplateHandler(db, logger)

	req := httptest.NewRequest(http.MethodPost, "/templates/6d5c74b7-a4e9-4714-bc15-850658301d82/activate", nil)
	req.SetPathValue("id", "6d5c74b7-a4e9-4714-bc15-850658301d82")

	// No role
	w := httptest.NewRecorder()
	handler.ActivateTemplate(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestTemplateHandler_ActivateTemplate_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewTemplateHandler(db, logger)

	mock.ExpectExec("UPDATE inspection_templates").WillReturnResult(sqlmock.NewResult(0, 1))

	req := httptest.NewRequest(http.MethodPost, "/templates/6d5c74b7-a4e9-4714-bc15-850658301d82/activate", nil)
	req.SetPathValue("id", "6d5c74b7-a4e9-4714-bc15-850658301d82")

	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ActivateTemplate(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestTemplateHandler_ArchiveTemplate_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewTemplateHandler(db, logger)

	mock.ExpectExec("UPDATE inspection_templates").WillReturnResult(sqlmock.NewResult(0, 0))

	req := httptest.NewRequest(http.MethodPost, "/templates/00000000-0000-0000-0000-000000000000/archive", nil)
	req.SetPathValue("id", "00000000-0000-0000-0000-000000000000")

	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ArchiveTemplate(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

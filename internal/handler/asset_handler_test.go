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

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestAssetHandler_ListAssets(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewAssetHandler(db, logger)

	rows := sqlmock.NewRows([]string{
		"id", "serial_number", "name", "location_lat", "location_lng",
		"criticality", "is_active", "created_at", "updated_at",
	}).AddRow(
		"b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22", "ASSET-001", "Test Asset",
		37.7749, -122.4194, "HIGH", true, nil, nil,
	)

	mock.ExpectQuery("SELECT id, serial_number, name").WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/assets", nil)
	w := httptest.NewRecorder()

	handler.ListAssets(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var resp AssetListResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if len(resp.Assets) != 1 {
		t.Errorf("expected 1 asset, got %d", len(resp.Assets))
	}
}

func TestAssetHandler_CreateAsset_AdminOnly(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewAssetHandler(db, logger)

	body := `{"serial_number": "TEST-001", "name": "Test", "criticality": "LOW"}`
	req := httptest.NewRequest(http.MethodPost, "/assets", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	// No role in context - should fail
	w := httptest.NewRecorder()
	handler.CreateAsset(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for non-admin, got %d", w.Code)
	}
}

func TestAssetHandler_CreateAsset_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewAssetHandler(db, logger)

	mock.ExpectExec("INSERT INTO assets").WillReturnResult(sqlmock.NewResult(1, 1))

	body := `{"serial_number": "TEST-001", "name": "Test Asset", "criticality": "LOW"}`
	req := httptest.NewRequest(http.MethodPost, "/assets", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	// Add admin role to context
	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.CreateAsset(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestAssetHandler_CreateAsset_ValidationError(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewAssetHandler(db, logger)

	// Missing required fields
	body := `{"name": ""}`
	req := httptest.NewRequest(http.MethodPost, "/assets", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.CreateAsset(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for missing fields, got %d", w.Code)
	}
}

func TestAssetHandler_DeleteAsset_SoftDelete(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewAssetHandler(db, logger)

	mock.ExpectExec("UPDATE assets SET is_active = false").
		WillReturnResult(sqlmock.NewResult(0, 1))

	req := httptest.NewRequest(http.MethodDelete, "/assets/b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22", nil)
	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.DeleteAsset(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

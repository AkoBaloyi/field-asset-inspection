package handler

import (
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
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestInspectionHandler_ListInspections_Admin(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewInspectionHandler(db, logger, nil)

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "asset_id", "technician_id", "started_at", "completed_at",
		"synced_at", "status", "submitted_location_lat", "submitted_location_lng",
		"template_id", "template_version", "created_at", "updated_at",
	}).AddRow(
		"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
		"b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
		"c2eebc99-9c0b-4ef8-bb6d-6bb9bd380a33",
		now, now, now, "SYNCED", 37.7749, -122.4194, nil, nil, now, now,
	)

	mock.ExpectQuery("SELECT i.id, i.asset_id").WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/inspections", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ListInspections(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp InspectionListResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if len(resp.Inspections) != 1 {
		t.Errorf("expected 1 inspection, got %d", len(resp.Inspections))
	}
}

func TestInspectionHandler_ListInspections_Technician(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewInspectionHandler(db, logger, nil)

	techID := uuid.New()
	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "asset_id", "technician_id", "started_at", "completed_at",
		"synced_at", "status", "submitted_location_lat", "submitted_location_lng",
		"template_id", "template_version", "created_at", "updated_at",
	}).AddRow(
		"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
		"b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
		techID.String(),
		now, now, now, "SYNCED", nil, nil, nil, nil, now, now,
	)

	// Technician query includes technician_id filter
	mock.ExpectQuery("SELECT i.id, i.asset_id").WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/inspections", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, techID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ListInspections(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestInspectionHandler_GetInspection_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewInspectionHandler(db, logger, nil)

	mock.ExpectQuery("SELECT id, asset_id").WillReturnError(sql.ErrNoRows)

	req := httptest.NewRequest(http.MethodGet, "/inspections/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	
	// Use chi's route context for URL params
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetInspection(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestInspectionHandler_GetInspection_Forbidden(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewInspectionHandler(db, logger, nil)

	techID := uuid.New()
	otherTechID := uuid.New()
	now := time.Now()

	// Return inspection owned by different technician
	mock.ExpectQuery("SELECT id, asset_id").WillReturnRows(
		sqlmock.NewRows([]string{
			"id", "asset_id", "technician_id", "started_at", "completed_at",
			"synced_at", "status", "submitted_location_lat", "submitted_location_lng",
			"template_id", "template_version", "created_at", "updated_at",
		}).AddRow(
			"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
			"b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
			otherTechID.String(),
			now, now, now, "SYNCED", nil, nil, nil, nil, now, now,
		),
	)

	req := httptest.NewRequest(http.MethodGet, "/inspections/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, techID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	
	// Use chi's route context for URL params
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetInspection(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

func TestInspectionHandler_InvalidID(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewInspectionHandler(db, logger, nil)

	req := httptest.NewRequest(http.MethodGet, "/inspections/not-a-uuid", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	
	// Use chi's route context for URL params
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "not-a-uuid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetInspection(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

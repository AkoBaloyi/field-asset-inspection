package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestDashboardHandler_GetStats_AdminOnly(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewDashboardHandler(db, logger)

	// Test without admin role
	req := httptest.NewRequest(http.MethodGet, "/dashboard/stats", nil)
	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetStats(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for non-admin, got %d", w.Code)
	}
}

func TestDashboardHandler_GetMyStats_AnyUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewDashboardHandler(db, logger)

	// Mock all the queries in order they're called
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM inspections WHERE technician_id").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM inspections WHERE technician_id").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM inspections WHERE technician_id").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM inspections WHERE technician_id").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(8))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM inspections WHERE technician_id").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM inspection_items").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(50))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM inspection_items").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))

	req := httptest.NewRequest(http.MethodGet, "/dashboard/me", nil)
	userID, _ := uuid.Parse("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetMyStats(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var stats map[string]interface{}
	json.NewDecoder(w.Body).Decode(&stats)
	if _, ok := stats["total_inspections"]; !ok {
		t.Error("expected total_inspections in response")
	}
}

func TestDashboardHandler_GetAssetHealth_AdminOnly(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewDashboardHandler(db, logger)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/assets", nil)
	// No role - should fail
	w := httptest.NewRecorder()
	handler.GetAssetHealth(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

func TestDashboardHandler_GetTechnicianPerformance(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewDashboardHandler(db, logger)

	rows := sqlmock.NewRows([]string{"id", "email", "total_inspections", "this_month", "avg_duration_mins"}).
		AddRow("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", "tech@test.com", 15, 5, 45.5)

	mock.ExpectQuery("SELECT u.id, u.email").WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/technicians", nil)
	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetTechnicianPerformance(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestDashboardHandler_GetOverdueInspections(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewDashboardHandler(db, logger)

	rows := sqlmock.NewRows([]string{"id", "serial_number", "name", "criticality", "last_inspection"}).
		AddRow("b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22", "ASSET-001", "Critical Pump", "CRITICAL", nil)

	mock.ExpectQuery("SELECT a.id, a.serial_number").WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/overdue", nil)
	ctx := context.WithValue(req.Context(), auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.GetOverdueInspections(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if _, ok := resp["overdue_assets"]; !ok {
		t.Error("expected overdue_assets in response")
	}
}

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestExportHandler_ExportInspectionsCSV_Forbidden(t *testing.T) {
	handler := NewExportHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/exports/inspections.csv", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ExportInspectionsCSV(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestExportHandler_ExportInspectionsJSON_Forbidden(t *testing.T) {
	handler := NewExportHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/exports/inspections.json", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ExportInspectionsJSON(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestExportHandler_ExportAssetsCSV_Forbidden(t *testing.T) {
	handler := NewExportHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/exports/assets.csv", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ExportAssetsCSV(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestExportHandler_ExportAuditCSV_Forbidden(t *testing.T) {
	handler := NewExportHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/exports/audit.csv", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ExportAuditCSV(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestExportHandler_ParseFilters(t *testing.T) {
	handler := NewExportHandler(nil, testLogger(), nil)

	tests := []struct {
		name        string
		queryString string
		wantAssetID bool
		wantStatus  string
	}{
		{
			name:        "no filters",
			queryString: "",
			wantAssetID: false,
			wantStatus:  "",
		},
		{
			name:        "with status",
			queryString: "?status=SYNCED",
			wantAssetID: false,
			wantStatus:  "SYNCED",
		},
		{
			name:        "with asset_id",
			queryString: "?asset_id=" + uuid.New().String(),
			wantAssetID: true,
			wantStatus:  "",
		},
		{
			name:        "with dates",
			queryString: "?start_date=2024-01-01&end_date=2024-12-31",
			wantAssetID: false,
			wantStatus:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/exports/inspections.csv"+tt.queryString, nil)
			filters := handler.parseFilters(req)

			if (filters.AssetID != nil) != tt.wantAssetID {
				t.Errorf("AssetID presence = %v, want %v", filters.AssetID != nil, tt.wantAssetID)
			}

			if filters.Status != tt.wantStatus {
				t.Errorf("Status = %s, want %s", filters.Status, tt.wantStatus)
			}
		})
	}
}

func TestFormatHelpers(t *testing.T) {
	// Test ptrString
	s := "test"
	if ptrString(&s) != "test" {
		t.Error("ptrString failed for non-nil")
	}
	if ptrString(nil) != "" {
		t.Error("ptrString failed for nil")
	}

	// Test formatFloat
	f := 3.14159
	if formatFloat(&f) == "" {
		t.Error("formatFloat failed for non-nil")
	}
	if formatFloat(nil) != "" {
		t.Error("formatFloat failed for nil")
	}

	// Test formatTime
	now := time.Now()
	if formatTime(&now) == "" {
		t.Error("formatTime failed for non-nil")
	}
	if formatTime(nil) != "" {
		t.Error("formatTime failed for nil")
	}
}

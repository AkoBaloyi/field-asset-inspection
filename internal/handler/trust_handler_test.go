package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestTrustHandler_GetExecutiveSummary_Forbidden(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/trust/executive-summary", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetExecutiveSummary(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestTrustHandler_VerifyInspection_InvalidID(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodPost, "/v1/trust/verify/invalid", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.VerifyInspection(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestTrustHandler_GetTechnicianTrustScores_Forbidden(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/trust/technicians", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetTechnicianTrustScores(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestTrustHandler_GetAssetRiskScores_Forbidden(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/trust/assets/risk", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAssetRiskScores(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestTrustHandler_GetAnomalies_Forbidden(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/trust/anomalies", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAnomalies(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestTrustHandler_ListDevices_Forbidden(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/trust/devices", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ListDevices(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusForbidden)
	}
}

func TestTrustHandler_CalculateTrustScore_InvalidID(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodPost, "/v1/trust/technicians/invalid/calculate", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CalculateTrustScore(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestTrustHandler_CalculateAssetRisk_InvalidID(t *testing.T) {
	handler := NewTrustHandler(nil, testLogger(), nil)

	req := httptest.NewRequest(http.MethodPost, "/v1/trust/assets/invalid/calculate", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CalculateAssetRisk(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

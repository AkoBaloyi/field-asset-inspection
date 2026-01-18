package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestAlertHandler_ListSLAViolations(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		wantStatus int
		skipDB     bool // Skip if test requires DB
	}{
		{
			name:       "technician forbidden",
			role:       "TECHNICIAN",
			wantStatus: http.StatusForbidden,
			skipDB:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewAlertHandler(nil, testLogger(), nil, AlertConfig{})

			req := httptest.NewRequest(http.MethodGet, "/v1/alerts/sla-violations", nil)
			ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
			ctx = context.WithValue(ctx, auth.UserRoleKey, tt.role)
			req = req.WithContext(ctx)

			rr := httptest.NewRecorder()
			handler.ListSLAViolations(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rr.Code, tt.wantStatus)
			}
		})
	}
}

func TestAlertHandler_CreateSubscription(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		body       CreateSubscriptionRequest
		wantStatus int
		skipDB     bool // Skip if test requires DB
	}{
		{
			name: "invalid alert type",
			role: "ADMIN",
			body: CreateSubscriptionRequest{
				AlertType:   "INVALID",
				Channel:     "EMAIL",
				Destination: "admin@test.com",
			},
			wantStatus: http.StatusBadRequest,
			skipDB:     false,
		},
		{
			name: "invalid channel",
			role: "ADMIN",
			body: CreateSubscriptionRequest{
				AlertType:   "SLA_VIOLATION",
				Channel:     "SMS",
				Destination: "+1234567890",
			},
			wantStatus: http.StatusBadRequest,
			skipDB:     false,
		},
		{
			name:       "technician forbidden",
			role:       "TECHNICIAN",
			body:       CreateSubscriptionRequest{},
			wantStatus: http.StatusForbidden,
			skipDB:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewAlertHandler(nil, testLogger(), nil, AlertConfig{})

			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest(http.MethodPost, "/v1/alerts/subscriptions", bytes.NewReader(body))
			ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
			ctx = context.WithValue(ctx, auth.UserRoleKey, tt.role)
			req = req.WithContext(ctx)

			rr := httptest.NewRecorder()
			handler.CreateSubscription(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rr.Code, tt.wantStatus)
			}
		})
	}
}

func TestAlertHandler_DeleteSubscription(t *testing.T) {
	handler := NewAlertHandler(nil, testLogger(), nil, AlertConfig{})

	// Test with invalid UUID
	req := httptest.NewRequest(http.MethodDelete, "/v1/alerts/subscriptions/invalid", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.DeleteSubscription(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestCalculateSeverity(t *testing.T) {
	handler := &AlertHandler{}

	tests := []struct {
		daysOverdue int
		criticality string
		want        string
	}{
		{1, "LOW", "WARNING"},
		{7, "LOW", "CRITICAL"},
		{14, "LOW", "SEVERE"},
		{1, "CRITICAL", "WARNING"},
		{2, "CRITICAL", "CRITICAL"},
		{4, "CRITICAL", "SEVERE"},
		{3, "HIGH", "WARNING"},
		{4, "HIGH", "CRITICAL"},
		{7, "HIGH", "SEVERE"},
	}

	for _, tt := range tests {
		got := handler.calculateSeverity(tt.daysOverdue, tt.criticality)
		if got != tt.want {
			t.Errorf("calculateSeverity(%d, %s) = %s, want %s",
				tt.daysOverdue, tt.criticality, got, tt.want)
		}
	}
}

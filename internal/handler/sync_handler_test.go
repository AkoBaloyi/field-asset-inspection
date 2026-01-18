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

	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// MockDB implements the DB interface for testing
type MockDB struct {
	BeginTxFunc func(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

func (m *MockDB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	if m.BeginTxFunc != nil {
		return m.BeginTxFunc(ctx, opts)
	}
	return nil, nil
}

func TestSyncHandler_MethodNotAllowed(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewSyncHandler(&MockDB{}, logger)

	methods := []string{"GET", "PUT", "DELETE", "PATCH"}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/sync", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("expected status 405, got %d", rec.Code)
			}
		})
	}
}

func TestSyncHandler_InvalidJSON(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewSyncHandler(&MockDB{}, logger)

	req := httptest.NewRequest("POST", "/sync", bytes.NewBufferString("not json"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestSyncHandler_EmptyInspections(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewSyncHandler(&MockDB{}, logger)

	body := `{"inspections": []}`
	req := httptest.NewRequest("POST", "/sync", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestSyncHandler_MissingAuthContext(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := NewSyncHandler(&MockDB{}, logger)

	inspection := InspectionDTO{
		ID:           uuid.New(),
		AssetID:      uuid.New(),
		TechnicianID: uuid.New(),
		StartedAt:    time.Now(),
		Status:       "COMPLETED",
	}

	payload := SyncRequest{Inspections: []InspectionDTO{inspection}}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/sync", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	// No auth context set
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestSyncHandler_WithAuthContext(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	
	// This test verifies the handler accepts requests with proper auth context
	// Full integration test would require a real DB
	mockDB := &MockDB{
		BeginTxFunc: func(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
			// Return error to simulate DB issue - we're testing the auth flow
			return nil, sql.ErrConnDone
		},
	}
	
	handler := NewSyncHandler(mockDB, logger)

	inspection := InspectionDTO{
		ID:           uuid.New(),
		AssetID:      uuid.New(),
		TechnicianID: uuid.New(),
		StartedAt:    time.Now(),
		Status:       "COMPLETED",
	}

	payload := SyncRequest{Inspections: []InspectionDTO{inspection}}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/sync", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	
	// Add auth context
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)
	
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	// Should fail at DB level, not auth level
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500 (DB error), got %d", rec.Code)
	}
}

func TestInspectionDTO_Validation(t *testing.T) {
	tests := []struct {
		name    string
		dto     InspectionDTO
		wantErr bool
	}{
		{
			name: "valid inspection",
			dto: InspectionDTO{
				ID:           uuid.New(),
				AssetID:      uuid.New(),
				TechnicianID: uuid.New(),
				StartedAt:    time.Now().Add(-1 * time.Hour),
				CompletedAt:  timePtr(time.Now()),
				Status:       "COMPLETED",
			},
			wantErr: false,
		},
		{
			name: "completed before started",
			dto: InspectionDTO{
				ID:           uuid.New(),
				AssetID:      uuid.New(),
				TechnicianID: uuid.New(),
				StartedAt:    time.Now(),
				CompletedAt:  timePtr(time.Now().Add(-1 * time.Hour)),
				Status:       "COMPLETED",
			},
			wantErr: true,
		},
		{
			name: "invalid latitude",
			dto: InspectionDTO{
				ID:                   uuid.New(),
				AssetID:              uuid.New(),
				TechnicianID:         uuid.New(),
				StartedAt:            time.Now(),
				Status:               "DRAFT",
				SubmittedLocationLat: float64Ptr(100.0), // Invalid: > 90
			},
			wantErr: true,
		},
		{
			name: "invalid longitude",
			dto: InspectionDTO{
				ID:                   uuid.New(),
				AssetID:              uuid.New(),
				TechnicianID:         uuid.New(),
				StartedAt:            time.Now(),
				Status:               "DRAFT",
				SubmittedLocationLng: float64Ptr(200.0), // Invalid: > 180
			},
			wantErr: true,
		},
		{
			name: "invalid status",
			dto: InspectionDTO{
				ID:           uuid.New(),
				AssetID:      uuid.New(),
				TechnicianID: uuid.New(),
				StartedAt:    time.Now(),
				Status:       "INVALID_STATUS",
			},
			wantErr: true,
		},
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	handler := &SyncHandler{logger: logger}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := handler.validateInspection(tt.dto)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateInspection() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSyncResponse_JSON(t *testing.T) {
	response := SyncResponse{
		Success:       true,
		Message:       "sync completed",
		SyncedAt:      time.Now(),
		ProcessedIDs:  []uuid.UUID{uuid.New()},
		SkippedIDs:    []uuid.UUID{},
		TotalReceived: 1,
		TotalSynced:   1,
	}

	data, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("failed to marshal response: %v", err)
	}

	var decoded SyncResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if decoded.Success != response.Success {
		t.Errorf("expected success %v, got %v", response.Success, decoded.Success)
	}

	if decoded.TotalSynced != response.TotalSynced {
		t.Errorf("expected total_synced %d, got %d", response.TotalSynced, decoded.TotalSynced)
	}
}

// Helper functions
func timePtr(t time.Time) *time.Time {
	return &t
}

func float64Ptr(f float64) *float64 {
	return &f
}

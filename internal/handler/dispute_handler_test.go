package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/dispute"
)

// mockDisputeService is a mock implementation of dispute.ServiceInterface
type mockDisputeService struct {
	createDisputeFunc        func(ctx context.Context, req dispute.CreateDisputeRequest) (*dispute.Dispute, error)
	addRebuttalFunc          func(ctx context.Context, req dispute.CreateRebuttalRequest) (*dispute.Rebuttal, error)
	resolveDisputeFunc       func(ctx context.Context, req dispute.CreateResolutionRequest) (*dispute.Resolution, error)
	getByIDFunc              func(ctx context.Context, id uuid.UUID) (*dispute.Dispute, error)
	getByInspectionFunc      func(ctx context.Context, inspectionID uuid.UUID) ([]dispute.Dispute, error)
	getDisputeHistoryFunc    func(ctx context.Context, disputeID uuid.UUID) (*dispute.DisputeHistory, error)
	getInspectionSnapshotFunc func(ctx context.Context, inspectionID uuid.UUID) (map[string]interface{}, error)
}

func (m *mockDisputeService) CreateDispute(ctx context.Context, req dispute.CreateDisputeRequest) (*dispute.Dispute, error) {
	if m.createDisputeFunc != nil {
		return m.createDisputeFunc(ctx, req)
	}
	return nil, nil
}

func (m *mockDisputeService) AddRebuttal(ctx context.Context, req dispute.CreateRebuttalRequest) (*dispute.Rebuttal, error) {
	if m.addRebuttalFunc != nil {
		return m.addRebuttalFunc(ctx, req)
	}
	return nil, nil
}

func (m *mockDisputeService) ResolveDispute(ctx context.Context, req dispute.CreateResolutionRequest) (*dispute.Resolution, error) {
	if m.resolveDisputeFunc != nil {
		return m.resolveDisputeFunc(ctx, req)
	}
	return nil, nil
}

func (m *mockDisputeService) GetByID(ctx context.Context, id uuid.UUID) (*dispute.Dispute, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}
	return nil, nil
}

func (m *mockDisputeService) GetByInspection(ctx context.Context, inspectionID uuid.UUID) ([]dispute.Dispute, error) {
	if m.getByInspectionFunc != nil {
		return m.getByInspectionFunc(ctx, inspectionID)
	}
	return nil, nil
}

func (m *mockDisputeService) GetDisputeHistory(ctx context.Context, disputeID uuid.UUID) (*dispute.DisputeHistory, error) {
	if m.getDisputeHistoryFunc != nil {
		return m.getDisputeHistoryFunc(ctx, disputeID)
	}
	return nil, nil
}

func (m *mockDisputeService) GetInspectionSnapshot(ctx context.Context, inspectionID uuid.UUID) (map[string]interface{}, error) {
	if m.getInspectionSnapshotFunc != nil {
		return m.getInspectionSnapshotFunc(ctx, inspectionID)
	}
	return nil, nil
}


// Test: Create Dispute - Success
func TestDisputeHandler_CreateDispute_Success(t *testing.T) {
	inspectionID := uuid.New()
	userID := uuid.New()

	mockService := &mockDisputeService{
		createDisputeFunc: func(ctx context.Context, req dispute.CreateDisputeRequest) (*dispute.Dispute, error) {
			now := time.Now()
			return &dispute.Dispute{
				ID:           uuid.New(),
				InspectionID: req.InspectionID,
				RaisedBy:     req.RaisedBy,
				Category:     req.Category,
				Reasoning:    req.Reasoning,
				Status:       dispute.StatusOpen,
				CreatedAt:    now,
				UpdatedAt:    now,
				Rebuttals:    []dispute.Rebuttal{},
			}, nil
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	body := CreateDisputeHTTPRequest{
		Category:  "INSUFFICIENT_EVIDENCE",
		Reasoning: "The photos do not clearly show the asset condition",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/disputes", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateDispute(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusCreated)
	}

	var response DisputeResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if response.Category != "INSUFFICIENT_EVIDENCE" {
		t.Errorf("got category %s, want INSUFFICIENT_EVIDENCE", response.Category)
	}
	if response.Status != "OPEN" {
		t.Errorf("got status %s, want OPEN", response.Status)
	}
}

// Test: Create Dispute - Invalid Category
func TestDisputeHandler_CreateDispute_InvalidCategory(t *testing.T) {
	handler := NewDisputeHandler(nil, testLogger(), nil, &mockDisputeService{})

	body := CreateDisputeHTTPRequest{
		Category:  "INVALID_CATEGORY",
		Reasoning: "Test reasoning",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+uuid.New().String()+"/disputes", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.New().String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateDispute(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// Test: Create Dispute - Missing Fields
func TestDisputeHandler_CreateDispute_MissingFields(t *testing.T) {
	handler := NewDisputeHandler(nil, testLogger(), nil, &mockDisputeService{})

	body := CreateDisputeHTTPRequest{
		Category: "INSUFFICIENT_EVIDENCE",
		// Missing reasoning
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+uuid.New().String()+"/disputes", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.New().String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateDispute(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// Test: Create Dispute - Invalid Inspection ID
func TestDisputeHandler_CreateDispute_InvalidInspectionID(t *testing.T) {
	handler := NewDisputeHandler(nil, testLogger(), nil, &mockDisputeService{})

	body := CreateDisputeHTTPRequest{
		Category:  "INSUFFICIENT_EVIDENCE",
		Reasoning: "Test reasoning",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/invalid/disputes", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateDispute(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// Test: Create Dispute - Inspection Not Found
func TestDisputeHandler_CreateDispute_InspectionNotFound(t *testing.T) {
	inspectionID := uuid.New()
	mockService := &mockDisputeService{
		createDisputeFunc: func(ctx context.Context, req dispute.CreateDisputeRequest) (*dispute.Dispute, error) {
			return nil, fmt.Errorf("inspection not found: %s", req.InspectionID)
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	body := CreateDisputeHTTPRequest{
		Category:  "INSUFFICIENT_EVIDENCE",
		Reasoning: "Test reasoning",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/disputes", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateDispute(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusNotFound)
	}
}


// Test: Add Rebuttal - Success
func TestDisputeHandler_AddRebuttal_Success(t *testing.T) {
	disputeID := uuid.New()
	userID := uuid.New()

	mockService := &mockDisputeService{
		addRebuttalFunc: func(ctx context.Context, req dispute.CreateRebuttalRequest) (*dispute.Rebuttal, error) {
			return &dispute.Rebuttal{
				ID:                 uuid.New(),
				DisputeID:          req.DisputeID,
				TechnicianID:       req.TechnicianID,
				RebuttalText:       req.RebuttalText,
				AdditionalEvidence: req.AdditionalEvidence,
				CreatedAt:          time.Now(),
			}, nil
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	body := CreateRebuttalHTTPRequest{
		RebuttalText:       "The photos clearly show the asset condition. Here is additional evidence.",
		AdditionalEvidence: []string{"photo1.jpg", "photo2.jpg"},
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+disputeID.String()+"/rebuttals", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.AddRebuttal(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusCreated)
	}

	var response RebuttalResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if response.RebuttalText != body.RebuttalText {
		t.Errorf("got rebuttal_text %s, want %s", response.RebuttalText, body.RebuttalText)
	}
	if len(response.AdditionalEvidence) != 2 {
		t.Errorf("got %d evidence items, want 2", len(response.AdditionalEvidence))
	}
}

// Test: Add Rebuttal - Missing Rebuttal Text
func TestDisputeHandler_AddRebuttal_MissingText(t *testing.T) {
	handler := NewDisputeHandler(nil, testLogger(), nil, &mockDisputeService{})

	body := CreateRebuttalHTTPRequest{
		AdditionalEvidence: []string{"photo1.jpg"},
		// Missing rebuttal_text
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+uuid.New().String()+"/rebuttals", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.New().String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.AddRebuttal(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// Test: Add Rebuttal - Dispute Not Found
func TestDisputeHandler_AddRebuttal_DisputeNotFound(t *testing.T) {
	disputeID := uuid.New()
	mockService := &mockDisputeService{
		addRebuttalFunc: func(ctx context.Context, req dispute.CreateRebuttalRequest) (*dispute.Rebuttal, error) {
			return nil, fmt.Errorf("dispute not found: %s", req.DisputeID)
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	body := CreateRebuttalHTTPRequest{
		RebuttalText: "Test rebuttal",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+disputeID.String()+"/rebuttals", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.AddRebuttal(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusNotFound)
	}
}

// Test: Add Rebuttal - Dispute Already Resolved
func TestDisputeHandler_AddRebuttal_DisputeResolved(t *testing.T) {
	disputeID := uuid.New()
	mockService := &mockDisputeService{
		addRebuttalFunc: func(ctx context.Context, req dispute.CreateRebuttalRequest) (*dispute.Rebuttal, error) {
			return nil, fmt.Errorf("cannot add rebuttal to RESOLVED dispute")
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	body := CreateRebuttalHTTPRequest{
		RebuttalText: "Test rebuttal",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+disputeID.String()+"/rebuttals", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.AddRebuttal(rr, req)

	if rr.Code != http.StatusConflict {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusConflict)
	}
}


// Test: Resolve Dispute - Success
func TestDisputeHandler_ResolveDispute_Success(t *testing.T) {
	disputeID := uuid.New()
	userID := uuid.New()

	mockService := &mockDisputeService{
		resolveDisputeFunc: func(ctx context.Context, req dispute.CreateResolutionRequest) (*dispute.Resolution, error) {
			return &dispute.Resolution{
				ID:            uuid.New(),
				DisputeID:     req.DisputeID,
				ResolvedBy:    req.ResolvedBy,
				Type:          req.Type,
				Justification: req.Justification,
				CreatedAt:     time.Now(),
			}, nil
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	body := ResolveDisputeHTTPRequest{
		ResolutionType: "OVERRIDE",
		Justification:  "After reviewing additional evidence, the inspection is approved",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+disputeID.String()+"/resolve", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ResolveDispute(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusCreated)
	}

	var response ResolutionResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if response.Type != "OVERRIDE" {
		t.Errorf("got type %s, want OVERRIDE", response.Type)
	}
	if response.Justification != body.Justification {
		t.Errorf("got justification %s, want %s", response.Justification, body.Justification)
	}
}

// Test: Resolve Dispute - Invalid Resolution Type
func TestDisputeHandler_ResolveDispute_InvalidType(t *testing.T) {
	handler := NewDisputeHandler(nil, testLogger(), nil, &mockDisputeService{})

	body := ResolveDisputeHTTPRequest{
		ResolutionType: "INVALID_TYPE",
		Justification:  "Test justification",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+uuid.New().String()+"/resolve", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.New().String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ResolveDispute(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// Test: Resolve Dispute - Missing Justification
func TestDisputeHandler_ResolveDispute_MissingJustification(t *testing.T) {
	handler := NewDisputeHandler(nil, testLogger(), nil, &mockDisputeService{})

	body := ResolveDisputeHTTPRequest{
		ResolutionType: "OVERRIDE",
		// Missing justification
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+uuid.New().String()+"/resolve", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.New().String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ResolveDispute(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// Test: Resolve Dispute - Dispute Already Resolved
func TestDisputeHandler_ResolveDispute_AlreadyResolved(t *testing.T) {
	disputeID := uuid.New()
	mockService := &mockDisputeService{
		resolveDisputeFunc: func(ctx context.Context, req dispute.CreateResolutionRequest) (*dispute.Resolution, error) {
			return nil, fmt.Errorf("dispute already RESOLVED")
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	body := ResolveDisputeHTTPRequest{
		ResolutionType: "OVERRIDE",
		Justification:  "Test justification",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+disputeID.String()+"/resolve", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ResolveDispute(rr, req)

	if rr.Code != http.StatusConflict {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusConflict)
	}
}

// Test: Resolve Dispute - All Valid Resolution Types
func TestDisputeHandler_ResolveDispute_AllValidTypes(t *testing.T) {
	validTypes := []string{"OVERRIDE", "ESCALATE", "APPROVE_WITH_RESERVATIONS"}

	for _, resType := range validTypes {
		t.Run(resType, func(t *testing.T) {
			disputeID := uuid.New()
			mockService := &mockDisputeService{
				resolveDisputeFunc: func(ctx context.Context, req dispute.CreateResolutionRequest) (*dispute.Resolution, error) {
					return &dispute.Resolution{
						ID:            uuid.New(),
						DisputeID:     req.DisputeID,
						ResolvedBy:    req.ResolvedBy,
						Type:          req.Type,
						Justification: req.Justification,
						CreatedAt:     time.Now(),
					}, nil
				},
			}

			handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

			body := ResolveDisputeHTTPRequest{
				ResolutionType: resType,
				Justification:  "Test justification for " + resType,
			}
			bodyBytes, _ := json.Marshal(body)

			req := httptest.NewRequest(http.MethodPost, "/v1/disputes/"+disputeID.String()+"/resolve", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
			ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")

			rctx := chi.NewRouteContext()
			rctx.URLParams.Add("id", disputeID.String())
			ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
			req = req.WithContext(ctx)

			rr := httptest.NewRecorder()
			handler.ResolveDispute(rr, req)

			if rr.Code != http.StatusCreated {
				t.Errorf("got status %d, want %d for type %s", rr.Code, http.StatusCreated, resType)
			}
		})
	}
}


// Test: Get Disputes By Inspection - Success
func TestDisputeHandler_GetDisputesByInspection_Success(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockDisputeService{
		getByInspectionFunc: func(ctx context.Context, insID uuid.UUID) ([]dispute.Dispute, error) {
			now := time.Now()
			return []dispute.Dispute{
				{
					ID:           uuid.New(),
					InspectionID: insID,
					RaisedBy:     uuid.New(),
					Category:     dispute.CategoryInsufficientEvidence,
					Reasoning:    "Test reasoning 1",
					Status:       dispute.StatusOpen,
					CreatedAt:    now,
					UpdatedAt:    now,
					Rebuttals:    []dispute.Rebuttal{},
				},
				{
					ID:           uuid.New(),
					InspectionID: insID,
					RaisedBy:     uuid.New(),
					Category:     dispute.CategoryUnrealisticTiming,
					Reasoning:    "Test reasoning 2",
					Status:       dispute.StatusResolved,
					CreatedAt:    now,
					UpdatedAt:    now,
					Rebuttals:    []dispute.Rebuttal{},
				},
			}, nil
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/"+inspectionID.String()+"/disputes", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetDisputesByInspection(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["count"].(float64) != 2 {
		t.Errorf("got count %v, want 2", response["count"])
	}
}

// Test: Get Disputes By Inspection - Empty List
func TestDisputeHandler_GetDisputesByInspection_Empty(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockDisputeService{
		getByInspectionFunc: func(ctx context.Context, insID uuid.UUID) ([]dispute.Dispute, error) {
			return []dispute.Dispute{}, nil
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/"+inspectionID.String()+"/disputes", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetDisputesByInspection(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["count"].(float64) != 0 {
		t.Errorf("got count %v, want 0", response["count"])
	}
}

// Test: Get Dispute History - Success
func TestDisputeHandler_GetDisputeHistory_Success(t *testing.T) {
	disputeID := uuid.New()
	inspectionID := uuid.New()
	now := time.Now()

	mockService := &mockDisputeService{
		getDisputeHistoryFunc: func(ctx context.Context, dID uuid.UUID) (*dispute.DisputeHistory, error) {
			d := &dispute.Dispute{
				ID:           dID,
				InspectionID: inspectionID,
				RaisedBy:     uuid.New(),
				Category:     dispute.CategoryInsufficientEvidence,
				Reasoning:    "Test reasoning",
				Status:       dispute.StatusRebutted,
				CreatedAt:    now,
				UpdatedAt:    now,
				Rebuttals: []dispute.Rebuttal{
					{
						ID:                 uuid.New(),
						DisputeID:          dID,
						TechnicianID:       uuid.New(),
						RebuttalText:       "Test rebuttal",
						AdditionalEvidence: []string{"photo.jpg"},
						CreatedAt:          now.Add(time.Hour),
					},
				},
			}
			return d.GetHistory(), nil
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/disputes/"+disputeID.String()+"/history", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetDisputeHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	rebuttals := response["rebuttals"].([]interface{})
	if len(rebuttals) != 1 {
		t.Errorf("got %d rebuttals, want 1", len(rebuttals))
	}

	events := response["events"].([]interface{})
	if len(events) != 2 { // DISPUTE_CREATED + REBUTTAL_ADDED
		t.Errorf("got %d events, want 2", len(events))
	}
}

// Test: Get Dispute History - Not Found
func TestDisputeHandler_GetDisputeHistory_NotFound(t *testing.T) {
	disputeID := uuid.New()
	mockService := &mockDisputeService{
		getDisputeHistoryFunc: func(ctx context.Context, dID uuid.UUID) (*dispute.DisputeHistory, error) {
			return nil, fmt.Errorf("dispute not found: %s", dID)
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/disputes/"+disputeID.String()+"/history", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetDisputeHistory(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusNotFound)
	}
}

// Test: Get Dispute - Success
func TestDisputeHandler_GetDispute_Success(t *testing.T) {
	disputeID := uuid.New()
	inspectionID := uuid.New()
	now := time.Now()

	mockService := &mockDisputeService{
		getDisputeHistoryFunc: func(ctx context.Context, dID uuid.UUID) (*dispute.DisputeHistory, error) {
			d := &dispute.Dispute{
				ID:           dID,
				InspectionID: inspectionID,
				RaisedBy:     uuid.New(),
				Category:     dispute.CategoryInconsistentMeasurements,
				Reasoning:    "Measurements don't match",
				Status:       dispute.StatusOpen,
				CreatedAt:    now,
				UpdatedAt:    now,
				Rebuttals:    []dispute.Rebuttal{},
			}
			return d.GetHistory(), nil
		},
	}

	handler := NewDisputeHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/disputes/"+disputeID.String(), nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", disputeID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetDispute(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	disputeResp := response["dispute"].(map[string]interface{})
	if disputeResp["category"] != "INCONSISTENT_MEASUREMENTS" {
		t.Errorf("got category %v, want INCONSISTENT_MEASUREMENTS", disputeResp["category"])
	}
}

// Test: Get Dispute - Invalid ID
func TestDisputeHandler_GetDispute_InvalidID(t *testing.T) {
	handler := NewDisputeHandler(nil, testLogger(), nil, &mockDisputeService{})

	req := httptest.NewRequest(http.MethodGet, "/v1/disputes/invalid", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetDispute(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

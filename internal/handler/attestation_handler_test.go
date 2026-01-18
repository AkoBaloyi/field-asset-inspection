package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/attestation"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// mockAttestationService is a mock implementation of attestation.ServiceInterface
type mockAttestationService struct {
	createFunc                func(ctx context.Context, req attestation.CreateAttestationRequest) (*attestation.Attestation, error)
	getByIDFunc               func(ctx context.Context, id uuid.UUID) (*attestation.Attestation, error)
	getByResourceFunc         func(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID) ([]attestation.Attestation, error)
	getByActorFunc            func(ctx context.Context, actorID uuid.UUID) ([]attestation.Attestation, error)
	verifyFunc                func(ctx context.Context, attestationID uuid.UUID) (bool, error)
	getByResourceAndActionFunc func(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID, actionType attestation.ActionType) ([]attestation.Attestation, error)
	hasAttestationFunc        func(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID, actionType attestation.ActionType) (bool, error)
	getLatestByResourceFunc   func(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID) (*attestation.Attestation, error)
	getByTimeRangeFunc        func(ctx context.Context, start, end time.Time) ([]attestation.Attestation, error)
	requireAttestationFunc    func(ctx context.Context, req attestation.CreateAttestationRequest) (*attestation.Attestation, error)
}

func (m *mockAttestationService) Create(ctx context.Context, req attestation.CreateAttestationRequest) (*attestation.Attestation, error) {
	if m.createFunc != nil {
		return m.createFunc(ctx, req)
	}
	return nil, nil
}

func (m *mockAttestationService) GetByID(ctx context.Context, id uuid.UUID) (*attestation.Attestation, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}
	return nil, nil
}

func (m *mockAttestationService) GetByResource(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID) ([]attestation.Attestation, error) {
	if m.getByResourceFunc != nil {
		return m.getByResourceFunc(ctx, resourceType, resourceID)
	}
	return nil, nil
}

func (m *mockAttestationService) GetByActor(ctx context.Context, actorID uuid.UUID) ([]attestation.Attestation, error) {
	if m.getByActorFunc != nil {
		return m.getByActorFunc(ctx, actorID)
	}
	return nil, nil
}

func (m *mockAttestationService) Verify(ctx context.Context, attestationID uuid.UUID) (bool, error) {
	if m.verifyFunc != nil {
		return m.verifyFunc(ctx, attestationID)
	}
	return false, nil
}

func (m *mockAttestationService) GetByResourceAndAction(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID, actionType attestation.ActionType) ([]attestation.Attestation, error) {
	if m.getByResourceAndActionFunc != nil {
		return m.getByResourceAndActionFunc(ctx, resourceType, resourceID, actionType)
	}
	return nil, nil
}


func (m *mockAttestationService) HasAttestation(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID, actionType attestation.ActionType) (bool, error) {
	if m.hasAttestationFunc != nil {
		return m.hasAttestationFunc(ctx, resourceType, resourceID, actionType)
	}
	return false, nil
}

func (m *mockAttestationService) GetLatestByResource(ctx context.Context, resourceType attestation.ResourceType, resourceID uuid.UUID) (*attestation.Attestation, error) {
	if m.getLatestByResourceFunc != nil {
		return m.getLatestByResourceFunc(ctx, resourceType, resourceID)
	}
	return nil, nil
}

func (m *mockAttestationService) GetByTimeRange(ctx context.Context, start, end time.Time) ([]attestation.Attestation, error) {
	if m.getByTimeRangeFunc != nil {
		return m.getByTimeRangeFunc(ctx, start, end)
	}
	return nil, nil
}

func (m *mockAttestationService) RequireAttestation(ctx context.Context, req attestation.CreateAttestationRequest) (*attestation.Attestation, error) {
	if m.requireAttestationFunc != nil {
		return m.requireAttestationFunc(ctx, req)
	}
	return nil, nil
}

func TestAttestationHandler_CreateAttestation_Success(t *testing.T) {
	mockService := &mockAttestationService{
		createFunc: func(ctx context.Context, req attestation.CreateAttestationRequest) (*attestation.Attestation, error) {
			return &attestation.Attestation{
				ID:           uuid.New(),
				ActionType:   req.ActionType,
				ActorID:      req.ActorID,
				ActorName:    req.ActorName,
				ActorRole:    req.ActorRole,
				Declaration:  req.Declaration,
				ResourceType: req.ResourceType,
				ResourceID:   req.ResourceID,
				Timestamp:    time.Now(),
				ContentHash:  "abc123hash",
			}, nil
		},
	}

	handler := NewAttestationHandler(nil, testLogger(), nil, mockService)

	resourceID := uuid.New()
	body := CreateAttestationHTTPRequest{
		ActionType:   "TRIAGE",
		ActorName:    "Test User",
		ActorRole:    "DISPATCHER",
		Declaration:  "I attest this ticket has been properly triaged",
		ResourceType: "ticket",
		ResourceID:   resourceID.String(),
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/attestations", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateAttestation(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusCreated)
	}

	var response AttestationResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if response.ActionType != "TRIAGE" {
		t.Errorf("got action_type %s, want TRIAGE", response.ActionType)
	}
	if response.Declaration != body.Declaration {
		t.Errorf("got declaration %s, want %s", response.Declaration, body.Declaration)
	}
}

func TestAttestationHandler_CreateAttestation_InvalidActionType(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	body := CreateAttestationHTTPRequest{
		ActionType:   "INVALID",
		Declaration:  "Test declaration",
		ResourceType: "ticket",
		ResourceID:   uuid.New().String(),
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/attestations", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateAttestation(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestAttestationHandler_CreateAttestation_InvalidResourceType(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	body := CreateAttestationHTTPRequest{
		ActionType:   "TRIAGE",
		Declaration:  "Test declaration",
		ResourceType: "invalid_resource",
		ResourceID:   uuid.New().String(),
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/attestations", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateAttestation(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}


func TestAttestationHandler_CreateAttestation_MissingFields(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	body := CreateAttestationHTTPRequest{
		ActionType: "TRIAGE",
		// Missing declaration, resource_type, resource_id
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/attestations", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateAttestation(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestAttestationHandler_CreateAttestation_InvalidResourceID(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	body := CreateAttestationHTTPRequest{
		ActionType:   "TRIAGE",
		Declaration:  "Test declaration",
		ResourceType: "ticket",
		ResourceID:   "not-a-uuid",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/attestations", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "DISPATCHER")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CreateAttestation(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestAttestationHandler_GetAttestations_Success(t *testing.T) {
	resourceID := uuid.New()
	mockService := &mockAttestationService{
		getByResourceFunc: func(ctx context.Context, resourceType attestation.ResourceType, resID uuid.UUID) ([]attestation.Attestation, error) {
			return []attestation.Attestation{
				{
					ID:           uuid.New(),
					ActionType:   attestation.ActionTriage,
					ActorID:      uuid.New(),
					ActorName:    "Test User",
					ActorRole:    "DISPATCHER",
					Declaration:  "Test declaration",
					ResourceType: resourceType,
					ResourceID:   resID,
					Timestamp:    time.Now(),
					ContentHash:  "hash123",
				},
			}, nil
		},
	}

	handler := NewAttestationHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations?resource_type=ticket&resource_id="+resourceID.String(), nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAttestations(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["count"].(float64) != 1 {
		t.Errorf("got count %v, want 1", response["count"])
	}
}

func TestAttestationHandler_GetAttestations_MissingParams(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAttestations(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestAttestationHandler_GetAttestation_Success(t *testing.T) {
	attID := uuid.New()
	mockService := &mockAttestationService{
		getByIDFunc: func(ctx context.Context, id uuid.UUID) (*attestation.Attestation, error) {
			return &attestation.Attestation{
				ID:           id,
				ActionType:   attestation.ActionTriage,
				ActorID:      uuid.New(),
				ActorName:    "Test User",
				ActorRole:    "DISPATCHER",
				Declaration:  "Test declaration",
				ResourceType: attestation.ResourceTicket,
				ResourceID:   uuid.New(),
				Timestamp:    time.Now(),
				ContentHash:  "hash123",
			}, nil
		},
	}

	handler := NewAttestationHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/"+attID.String(), nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", attID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAttestation(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestAttestationHandler_GetAttestation_NotFound(t *testing.T) {
	mockService := &mockAttestationService{
		getByIDFunc: func(ctx context.Context, id uuid.UUID) (*attestation.Attestation, error) {
			return nil, nil
		},
	}

	handler := NewAttestationHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/"+uuid.New().String(), nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", uuid.New().String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAttestation(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestAttestationHandler_GetAttestation_InvalidID(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/invalid", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAttestation(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}


func TestAttestationHandler_VerifyAttestation_Valid(t *testing.T) {
	attID := uuid.New()
	mockService := &mockAttestationService{
		verifyFunc: func(ctx context.Context, attestationID uuid.UUID) (bool, error) {
			return true, nil
		},
		getByIDFunc: func(ctx context.Context, id uuid.UUID) (*attestation.Attestation, error) {
			return &attestation.Attestation{
				ID:          id,
				ContentHash: "validhash123",
				Timestamp:   time.Now(),
			}, nil
		},
	}

	handler := NewAttestationHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/"+attID.String()+"/verify", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", attID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.VerifyAttestation(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["is_valid"].(bool) != true {
		t.Errorf("got is_valid %v, want true", response["is_valid"])
	}
}

func TestAttestationHandler_VerifyAttestation_Invalid(t *testing.T) {
	attID := uuid.New()
	mockService := &mockAttestationService{
		verifyFunc: func(ctx context.Context, attestationID uuid.UUID) (bool, error) {
			return false, nil
		},
		getByIDFunc: func(ctx context.Context, id uuid.UUID) (*attestation.Attestation, error) {
			return &attestation.Attestation{
				ID:          id,
				ContentHash: "tampered",
				Timestamp:   time.Now(),
			}, nil
		},
	}

	handler := NewAttestationHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/"+attID.String()+"/verify", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", attID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.VerifyAttestation(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["is_valid"].(bool) != false {
		t.Errorf("got is_valid %v, want false", response["is_valid"])
	}
}

func TestAttestationHandler_VerifyAttestation_InvalidID(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/invalid/verify", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.VerifyAttestation(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestAttestationHandler_GetAttestationsByActor_Success(t *testing.T) {
	actorID := uuid.New()
	mockService := &mockAttestationService{
		getByActorFunc: func(ctx context.Context, aID uuid.UUID) ([]attestation.Attestation, error) {
			return []attestation.Attestation{
				{
					ID:           uuid.New(),
					ActionType:   attestation.ActionTriage,
					ActorID:      aID,
					ActorName:    "Test User",
					ActorRole:    "DISPATCHER",
					Declaration:  "Test declaration 1",
					ResourceType: attestation.ResourceTicket,
					ResourceID:   uuid.New(),
					Timestamp:    time.Now(),
					ContentHash:  "hash1",
				},
				{
					ID:           uuid.New(),
					ActionType:   attestation.ActionAssign,
					ActorID:      aID,
					ActorName:    "Test User",
					ActorRole:    "DISPATCHER",
					Declaration:  "Test declaration 2",
					ResourceType: attestation.ResourceTicket,
					ResourceID:   uuid.New(),
					Timestamp:    time.Now(),
					ContentHash:  "hash2",
				},
			}, nil
		},
	}

	handler := NewAttestationHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/actor/"+actorID.String(), nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("actorId", actorID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAttestationsByActor(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["count"].(float64) != 2 {
		t.Errorf("got count %v, want 2", response["count"])
	}
}

func TestAttestationHandler_GetAttestationsByActor_InvalidID(t *testing.T) {
	handler := NewAttestationHandler(nil, testLogger(), nil, &mockAttestationService{})

	req := httptest.NewRequest(http.MethodGet, "/v1/attestations/actor/invalid", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("actorId", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetAttestationsByActor(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

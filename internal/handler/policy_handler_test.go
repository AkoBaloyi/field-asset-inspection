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

	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/policy"
)

// MockPolicyEngine is a mock implementation of PolicyEngineInterface for testing.
type MockPolicyEngine struct {
	config     *policy.PolicyConfig
	violations []policy.PolicyViolation
}

func NewMockPolicyEngine() *MockPolicyEngine {
	return &MockPolicyEngine{
		config: &policy.PolicyConfig{
			ID:                           uuid.New(),
			MinInspectionDurationMinutes: 5,
			MaxReworkCountThreshold:      3,
			ApprovalDeviationThreshold:   0.20,
			SLAOverrideThreshold:         5,
			EvidenceQualityThreshold:     60,
			GPSToleranceMeters:           50.0,
			MinRequiredPhotos:            3,
			IsActive:                     true,
			CreatedAt:                    time.Now(),
			UpdatedAt:                    time.Now(),
		},
		violations: []policy.PolicyViolation{},
	}
}

func (m *MockPolicyEngine) GetConfig(ctx context.Context, tenantID *uuid.UUID) (*policy.PolicyConfig, error) {
	return m.config, nil
}

func (m *MockPolicyEngine) CheckInspectionDuration(ctx context.Context, input policy.InspectionDurationInput, config *policy.PolicyConfig) *policy.CheckResult {
	return &policy.CheckResult{Passed: true}
}

func (m *MockPolicyEngine) CheckReworkThreshold(ctx context.Context, input policy.ReworkCheckInput, config *policy.PolicyConfig) *policy.CheckResult {
	return &policy.CheckResult{Passed: true}
}

func (m *MockPolicyEngine) CheckApprovalPattern(ctx context.Context, input policy.ApprovalPatternInput, config *policy.PolicyConfig) *policy.CheckResult {
	return &policy.CheckResult{Passed: true}
}

func (m *MockPolicyEngine) CheckSLAOverride(ctx context.Context, input policy.SLAOverrideInput, config *policy.PolicyConfig) *policy.CheckResult {
	return &policy.CheckResult{Passed: true}
}

func (m *MockPolicyEngine) ExecuteOutcome(ctx context.Context, result *policy.CheckResult, actorID uuid.UUID, resourceType string, resourceID uuid.UUID, justification string) (*policy.PolicyViolation, error) {
	if result.Passed {
		return nil, nil
	}
	v := &policy.PolicyViolation{
		ID:            uuid.New(),
		ViolationType: result.ViolationType,
		ActorID:       actorID,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		Details:       result.Details,
		Outcome:       result.Outcome,
		Justification: justification,
		CreatedAt:     time.Now(),
	}
	m.violations = append(m.violations, *v)
	return v, nil
}

func (m *MockPolicyEngine) GetViolationsByActor(ctx context.Context, actorID uuid.UUID) ([]policy.PolicyViolation, error) {
	var result []policy.PolicyViolation
	for _, v := range m.violations {
		if v.ActorID == actorID {
			result = append(result, v)
		}
	}
	return result, nil
}

func (m *MockPolicyEngine) GetViolationsByResource(ctx context.Context, resourceType string, resourceID uuid.UUID) ([]policy.PolicyViolation, error) {
	var result []policy.PolicyViolation
	for _, v := range m.violations {
		if v.ResourceType == resourceType && v.ResourceID == resourceID {
			result = append(result, v)
		}
	}
	return result, nil
}

func (m *MockPolicyEngine) GetViolationsByType(ctx context.Context, violationType policy.PolicyViolationType) ([]policy.PolicyViolation, error) {
	var result []policy.PolicyViolation
	for _, v := range m.violations {
		if v.ViolationType == violationType {
			result = append(result, v)
		}
	}
	return result, nil
}

func (m *MockPolicyEngine) GetRecentViolations(ctx context.Context, since time.Time, limit int) ([]policy.PolicyViolation, error) {
	return m.violations, nil
}

func (m *MockPolicyEngine) UpdateConfig(ctx context.Context, config *policy.PolicyConfig) error {
	m.config = config
	return nil
}

func (m *MockPolicyEngine) AddJustification(ctx context.Context, violationID uuid.UUID, justification string) error {
	for i := range m.violations {
		if m.violations[i].ID == violationID {
			m.violations[i].Justification = justification
			return nil
		}
	}
	return nil
}

func (m *MockPolicyEngine) GetViolationByID(ctx context.Context, id uuid.UUID) (*policy.PolicyViolation, error) {
	for _, v := range m.violations {
		if v.ID == id {
			return &v, nil
		}
	}
	return nil, nil
}

// Helper to add a violation to the mock
func (m *MockPolicyEngine) AddViolation(v policy.PolicyViolation) {
	m.violations = append(m.violations, v)
}


func TestPolicyHandler_GetConfig(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	req := httptest.NewRequest(http.MethodGet, "/v1/policy/config", nil)
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetConfig(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	var response PolicyConfigResponse
	if err := json.NewDecoder(rr.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response.MinInspectionDurationMinutes != 5 {
		t.Errorf("expected min_inspection_duration_minutes 5, got %d", response.MinInspectionDurationMinutes)
	}
	if response.MaxReworkCountThreshold != 3 {
		t.Errorf("expected max_rework_count_threshold 3, got %d", response.MaxReworkCountThreshold)
	}
}

func TestPolicyHandler_UpdateConfig(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	newMinDuration := 10
	reqBody := UpdatePolicyConfigRequest{
		MinInspectionDurationMinutes: &newMinDuration,
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPut, "/v1/policy/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.UpdateConfig(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d: %s", http.StatusOK, rr.Code, rr.Body.String())
	}

	var response PolicyConfigResponse
	if err := json.NewDecoder(rr.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response.MinInspectionDurationMinutes != 10 {
		t.Errorf("expected min_inspection_duration_minutes 10, got %d", response.MinInspectionDurationMinutes)
	}
}

func TestPolicyHandler_UpdateConfig_Validation(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	tests := []struct {
		name           string
		request        UpdatePolicyConfigRequest
		expectedStatus int
	}{
		{
			name: "invalid min_inspection_duration_minutes",
			request: UpdatePolicyConfigRequest{
				MinInspectionDurationMinutes: intPtr(0),
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "invalid max_rework_count_threshold",
			request: UpdatePolicyConfigRequest{
				MaxReworkCountThreshold: intPtr(-1),
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "invalid approval_deviation_threshold",
			request: UpdatePolicyConfigRequest{
				ApprovalDeviationThreshold: float64Ptr(1.5),
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "invalid evidence_quality_threshold",
			request: UpdatePolicyConfigRequest{
				EvidenceQualityThreshold: intPtr(150),
			},
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.request)
			req := httptest.NewRequest(http.MethodPut, "/v1/policy/config", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			userID := uuid.New()
			ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
			req = req.WithContext(ctx)

			rr := httptest.NewRecorder()
			handler.UpdateConfig(rr, req)

			if rr.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d: %s", tt.expectedStatus, rr.Code, rr.Body.String())
			}
		})
	}
}

func TestPolicyHandler_ListViolations(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	
	// Add some test violations
	violation := policy.PolicyViolation{
		ID:            uuid.New(),
		ViolationType: policy.ViolationTooFast,
		ActorID:       uuid.New(),
		ResourceType:  "inspection",
		ResourceID:    uuid.New(),
		Details:       map[string]interface{}{"test": "value"},
		Outcome:       policy.OutcomeForcedJustification,
		CreatedAt:     time.Now(),
	}
	mockEngine.AddViolation(violation)

	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	req := httptest.NewRequest(http.MethodGet, "/v1/policy/violations", nil)
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ListViolations(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	var response map[string]interface{}
	if err := json.NewDecoder(rr.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	violations, ok := response["violations"].([]interface{})
	if !ok {
		t.Fatal("expected violations array in response")
	}
	if len(violations) != 1 {
		t.Errorf("expected 1 violation, got %d", len(violations))
	}
}

func TestPolicyHandler_ListViolations_ByActor(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	actorID := uuid.New()
	
	violation := policy.PolicyViolation{
		ID:            uuid.New(),
		ViolationType: policy.ViolationTooFast,
		ActorID:       actorID,
		ResourceType:  "inspection",
		ResourceID:    uuid.New(),
		Details:       map[string]interface{}{},
		Outcome:       policy.OutcomeForcedJustification,
		CreatedAt:     time.Now(),
	}
	mockEngine.AddViolation(violation)

	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	req := httptest.NewRequest(http.MethodGet, "/v1/policy/violations?actor_id="+actorID.String(), nil)
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ListViolations(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rr.Code)
	}
}

func TestPolicyHandler_ProvideJustification(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	violationID := uuid.New()
	
	violation := policy.PolicyViolation{
		ID:            violationID,
		ViolationType: policy.ViolationTooFast,
		ActorID:       uuid.New(),
		ResourceType:  "inspection",
		ResourceID:    uuid.New(),
		Details:       map[string]interface{}{},
		Outcome:       policy.OutcomeForcedJustification,
		CreatedAt:     time.Now(),
	}
	mockEngine.AddViolation(violation)

	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	reqBody := JustificationRequest{
		Justification: "Emergency situation required quick inspection",
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/v1/policy/violations/"+violationID.String()+"/justify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	
	// Add chi URL params
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", violationID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ProvideJustification(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d: %s", http.StatusOK, rr.Code, rr.Body.String())
	}
}

func TestPolicyHandler_ProvideJustification_EmptyJustification(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	violationID := uuid.New()
	
	violation := policy.PolicyViolation{
		ID:            violationID,
		ViolationType: policy.ViolationTooFast,
		ActorID:       uuid.New(),
		ResourceType:  "inspection",
		ResourceID:    uuid.New(),
		Details:       map[string]interface{}{},
		Outcome:       policy.OutcomeForcedJustification,
		CreatedAt:     time.Now(),
	}
	mockEngine.AddViolation(violation)

	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	reqBody := JustificationRequest{
		Justification: "",
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/v1/policy/violations/"+violationID.String()+"/justify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", violationID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ProvideJustification(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, rr.Code)
	}
}

func TestPolicyHandler_ProvideJustification_NotFound(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	violationID := uuid.New()
	reqBody := JustificationRequest{
		Justification: "Test justification",
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/v1/policy/violations/"+violationID.String()+"/justify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", violationID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ProvideJustification(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, rr.Code)
	}
}

func TestPolicyHandler_GetViolation(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	violationID := uuid.New()
	
	violation := policy.PolicyViolation{
		ID:            violationID,
		ViolationType: policy.ViolationTooFast,
		ActorID:       uuid.New(),
		ResourceType:  "inspection",
		ResourceID:    uuid.New(),
		Details:       map[string]interface{}{"test": "value"},
		Outcome:       policy.OutcomeForcedJustification,
		CreatedAt:     time.Now(),
	}
	mockEngine.AddViolation(violation)

	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	req := httptest.NewRequest(http.MethodGet, "/v1/policy/violations/"+violationID.String(), nil)
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", violationID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetViolation(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rr.Code)
	}

	var response PolicyViolationResponse
	if err := json.NewDecoder(rr.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response.ID != violationID {
		t.Errorf("expected violation ID %s, got %s", violationID, response.ID)
	}
}

func TestPolicyHandler_GetViolation_NotFound(t *testing.T) {
	mockEngine := NewMockPolicyEngine()
	handler := NewPolicyHandler(nil, nil, nil, mockEngine)

	violationID := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/v1/policy/violations/"+violationID.String(), nil)
	userID := uuid.New()
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", violationID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetViolation(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, rr.Code)
	}
}

// Helper functions
func intPtr(i int) *int {
	return &i
}

// Note: float64Ptr is defined in sync_handler_test.go

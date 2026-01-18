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

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/evidence"
)

// mockEvidenceService is a mock implementation of evidence.ServiceInterface
type mockEvidenceService struct {
	scoreEvidenceFunc        func(ctx context.Context, req evidence.CreateScoreRequest) (*evidence.EvidenceQualityScore, error)
	flagPhotoFunc            func(ctx context.Context, req evidence.FlagPhotoRequest) (*evidence.PhotoFlag, error)
	getByInspectionFunc      func(ctx context.Context, inspectionID uuid.UUID) (*evidence.EvidenceQualityScore, error)
	checkThresholdFunc       func(ctx context.Context, inspectionID uuid.UUID, threshold int) (bool, *evidence.EvidenceQualityScore, error)
	getThresholdFromConfigFunc func(ctx context.Context, tenantID *uuid.UUID) (int, error)
}

func (m *mockEvidenceService) ScoreEvidence(ctx context.Context, req evidence.CreateScoreRequest) (*evidence.EvidenceQualityScore, error) {
	if m.scoreEvidenceFunc != nil {
		return m.scoreEvidenceFunc(ctx, req)
	}
	return nil, nil
}

func (m *mockEvidenceService) FlagPhoto(ctx context.Context, req evidence.FlagPhotoRequest) (*evidence.PhotoFlag, error) {
	if m.flagPhotoFunc != nil {
		return m.flagPhotoFunc(ctx, req)
	}
	return nil, nil
}

func (m *mockEvidenceService) GetByInspection(ctx context.Context, inspectionID uuid.UUID) (*evidence.EvidenceQualityScore, error) {
	if m.getByInspectionFunc != nil {
		return m.getByInspectionFunc(ctx, inspectionID)
	}
	return nil, nil
}

func (m *mockEvidenceService) CheckThreshold(ctx context.Context, inspectionID uuid.UUID, threshold int) (bool, *evidence.EvidenceQualityScore, error) {
	if m.checkThresholdFunc != nil {
		return m.checkThresholdFunc(ctx, inspectionID, threshold)
	}
	return false, nil, nil
}

func (m *mockEvidenceService) GetThresholdFromConfig(ctx context.Context, tenantID *uuid.UUID) (int, error) {
	if m.getThresholdFromConfigFunc != nil {
		return m.getThresholdFromConfigFunc(ctx, tenantID)
	}
	return 60, nil
}

// testAuditLogger returns a nil-safe audit logger for testing.
// Since audit.Logger requires a DB, we use nil and the handler should handle it gracefully.
func testAuditLogger() *audit.Logger {
	return audit.NewLogger(nil)
}


// ============================================================================
// ScoreEvidence Tests
// ============================================================================

func TestEvidenceHandler_ScoreEvidence_Success(t *testing.T) {
	inspectionID := uuid.New()
	reviewerID := uuid.New()

	mockService := &mockEvidenceService{
		scoreEvidenceFunc: func(ctx context.Context, req evidence.CreateScoreRequest) (*evidence.EvidenceQualityScore, error) {
			return &evidence.EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       req.InspectionID,
				ReviewerID:         req.ReviewerID,
				ClarityScore:       req.ClarityScore,
				RelevanceScore:     req.RelevanceScore,
				CompletenessScore:  req.CompletenessScore,
				VerifiabilityScore: req.VerifiabilityScore,
				AggregateScore:     evidence.CalculateAggregate(req.ClarityScore, req.RelevanceScore, req.CompletenessScore, req.VerifiabilityScore),
				PhotoFlags:         []evidence.PhotoFlag{},
				CreatedAt:          time.Now(),
			}, nil
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	body := CreateScoreHTTPRequest{
		ClarityScore:       80,
		RelevanceScore:     85,
		CompletenessScore:  90,
		VerifiabilityScore: 75,
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/evidence-quality", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, reviewerID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ScoreEvidence(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want %d. Body: %s", rr.Code, http.StatusCreated, rr.Body.String())
	}

	var response EvidenceQualityScoreResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if response.ClarityScore != 80 {
		t.Errorf("got clarity_score %d, want 80", response.ClarityScore)
	}
	if response.RelevanceScore != 85 {
		t.Errorf("got relevance_score %d, want 85", response.RelevanceScore)
	}
	if response.AggregateScore != 82 { // (80+85+90+75)/4 = 82.5 -> 82
		t.Errorf("got aggregate_score %d, want 82", response.AggregateScore)
	}
}

func TestEvidenceHandler_ScoreEvidence_WithPhotoFlags(t *testing.T) {
	inspectionID := uuid.New()
	reviewerID := uuid.New()

	mockService := &mockEvidenceService{
		scoreEvidenceFunc: func(ctx context.Context, req evidence.CreateScoreRequest) (*evidence.EvidenceQualityScore, error) {
			return &evidence.EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       req.InspectionID,
				ReviewerID:         req.ReviewerID,
				ClarityScore:       req.ClarityScore,
				RelevanceScore:     req.RelevanceScore,
				CompletenessScore:  req.CompletenessScore,
				VerifiabilityScore: req.VerifiabilityScore,
				AggregateScore:     evidence.CalculateAggregate(req.ClarityScore, req.RelevanceScore, req.CompletenessScore, req.VerifiabilityScore),
				PhotoFlags:         req.PhotoFlags,
				CreatedAt:          time.Now(),
			}, nil
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	body := CreateScoreHTTPRequest{
		ClarityScore:       60,
		RelevanceScore:     70,
		CompletenessScore:  65,
		VerifiabilityScore: 55,
		PhotoFlags: []PhotoFlagHTTPRequest{
			{PhotoURL: "photo1.jpg", Category: "BLURRY", Notes: "Image is out of focus"},
			{PhotoURL: "photo2.jpg", Category: "POOR_ANGLE", Notes: "Cannot see asset clearly"},
		},
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/evidence-quality", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, reviewerID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ScoreEvidence(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want %d. Body: %s", rr.Code, http.StatusCreated, rr.Body.String())
	}

	var response EvidenceQualityScoreResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if len(response.PhotoFlags) != 2 {
		t.Errorf("got %d photo flags, want 2", len(response.PhotoFlags))
	}
}

func TestEvidenceHandler_ScoreEvidence_InvalidInspectionID(t *testing.T) {
	handler := NewEvidenceHandler(nil, testLogger(), nil, &mockEvidenceService{})

	body := CreateScoreHTTPRequest{
		ClarityScore:       80,
		RelevanceScore:     85,
		CompletenessScore:  90,
		VerifiabilityScore: 75,
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/invalid/evidence-quality", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ScoreEvidence(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestEvidenceHandler_ScoreEvidence_InvalidScoreRange(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockEvidenceService{
		scoreEvidenceFunc: func(ctx context.Context, req evidence.CreateScoreRequest) (*evidence.EvidenceQualityScore, error) {
			return nil, fmt.Errorf("invalid score request: clarity_score must be between 0 and 100")
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	body := CreateScoreHTTPRequest{
		ClarityScore:       150, // Invalid: > 100
		RelevanceScore:     85,
		CompletenessScore:  90,
		VerifiabilityScore: 75,
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/evidence-quality", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ScoreEvidence(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestEvidenceHandler_ScoreEvidence_InspectionNotFound(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockEvidenceService{
		scoreEvidenceFunc: func(ctx context.Context, req evidence.CreateScoreRequest) (*evidence.EvidenceQualityScore, error) {
			return nil, fmt.Errorf("inspection not found: %s", req.InspectionID)
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	body := CreateScoreHTTPRequest{
		ClarityScore:       80,
		RelevanceScore:     85,
		CompletenessScore:  90,
		VerifiabilityScore: 75,
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/evidence-quality", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ScoreEvidence(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusNotFound)
	}
}


// ============================================================================
// FlagPhoto Tests
// ============================================================================

func TestEvidenceHandler_FlagPhoto_Success(t *testing.T) {
	inspectionID := uuid.New()
	reviewerID := uuid.New()
	photoID := "photo123.jpg"

	mockService := &mockEvidenceService{
		flagPhotoFunc: func(ctx context.Context, req evidence.FlagPhotoRequest) (*evidence.PhotoFlag, error) {
			return &evidence.PhotoFlag{
				PhotoURL: req.PhotoURL,
				Category: req.Category,
				Notes:    req.Notes,
			}, nil
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	body := FlagPhotoHTTPRequest{
		Category: "BLURRY",
		Notes:    "Image is out of focus",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/photos/"+photoID+"/flag", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, reviewerID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	rctx.URLParams.Add("photoId", photoID)
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.FlagPhoto(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("got status %d, want %d. Body: %s", rr.Code, http.StatusCreated, rr.Body.String())
	}

	var response PhotoFlagResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if response.Category != "BLURRY" {
		t.Errorf("got category %s, want BLURRY", response.Category)
	}
	if response.PhotoURL != photoID {
		t.Errorf("got photo_url %s, want %s", response.PhotoURL, photoID)
	}
}

func TestEvidenceHandler_FlagPhoto_AllCategories(t *testing.T) {
	categories := []string{"BLURRY", "WRONG_ASSET", "POOR_ANGLE", "INSUFFICIENT_CONTEXT"}

	for _, category := range categories {
		t.Run(category, func(t *testing.T) {
			inspectionID := uuid.New()
			reviewerID := uuid.New()

			mockService := &mockEvidenceService{
				flagPhotoFunc: func(ctx context.Context, req evidence.FlagPhotoRequest) (*evidence.PhotoFlag, error) {
					return &evidence.PhotoFlag{
						PhotoURL: req.PhotoURL,
						Category: req.Category,
						Notes:    req.Notes,
					}, nil
				},
			}

			handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

			body := FlagPhotoHTTPRequest{
				Category: category,
				Notes:    "Test note",
			}
			bodyBytes, _ := json.Marshal(body)

			req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/photos/photo.jpg/flag", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			ctx := context.WithValue(req.Context(), auth.UserIDKey, reviewerID)
			ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

			rctx := chi.NewRouteContext()
			rctx.URLParams.Add("id", inspectionID.String())
			rctx.URLParams.Add("photoId", "photo.jpg")
			ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
			req = req.WithContext(ctx)

			rr := httptest.NewRecorder()
			handler.FlagPhoto(rr, req)

			if rr.Code != http.StatusCreated {
				t.Errorf("got status %d, want %d for category %s", rr.Code, http.StatusCreated, category)
			}
		})
	}
}

func TestEvidenceHandler_FlagPhoto_InvalidCategory(t *testing.T) {
	inspectionID := uuid.New()

	handler := NewEvidenceHandler(nil, testLogger(), nil, &mockEvidenceService{})

	body := FlagPhotoHTTPRequest{
		Category: "INVALID_CATEGORY",
		Notes:    "Test note",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/photos/photo.jpg/flag", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	rctx.URLParams.Add("photoId", "photo.jpg")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.FlagPhoto(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestEvidenceHandler_FlagPhoto_InvalidInspectionID(t *testing.T) {
	handler := NewEvidenceHandler(nil, testLogger(), nil, &mockEvidenceService{})

	body := FlagPhotoHTTPRequest{
		Category: "BLURRY",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/invalid/photos/photo.jpg/flag", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	rctx.URLParams.Add("photoId", "photo.jpg")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.FlagPhoto(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestEvidenceHandler_FlagPhoto_MissingPhotoID(t *testing.T) {
	inspectionID := uuid.New()

	handler := NewEvidenceHandler(nil, testLogger(), nil, &mockEvidenceService{})

	body := FlagPhotoHTTPRequest{
		Category: "BLURRY",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/photos//flag", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	rctx.URLParams.Add("photoId", "")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.FlagPhoto(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestEvidenceHandler_FlagPhoto_NoQualityScore(t *testing.T) {
	inspectionID := uuid.New()
	reviewerID := uuid.New()

	mockService := &mockEvidenceService{
		flagPhotoFunc: func(ctx context.Context, req evidence.FlagPhotoRequest) (*evidence.PhotoFlag, error) {
			return nil, fmt.Errorf("no quality score found for inspection %s by reviewer %s", req.InspectionID, req.ReviewerID)
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	body := FlagPhotoHTTPRequest{
		Category: "BLURRY",
	}
	bodyBytes, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/v1/inspections/"+inspectionID.String()+"/photos/photo.jpg/flag", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), auth.UserIDKey, reviewerID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	rctx.URLParams.Add("photoId", "photo.jpg")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.FlagPhoto(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusNotFound)
	}
}


// ============================================================================
// GetEvidenceQuality Tests
// ============================================================================

func TestEvidenceHandler_GetEvidenceQuality_Success(t *testing.T) {
	inspectionID := uuid.New()
	reviewerID := uuid.New()

	mockService := &mockEvidenceService{
		getByInspectionFunc: func(ctx context.Context, insID uuid.UUID) (*evidence.EvidenceQualityScore, error) {
			return &evidence.EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       insID,
				ReviewerID:         reviewerID,
				ClarityScore:       80,
				RelevanceScore:     85,
				CompletenessScore:  90,
				VerifiabilityScore: 75,
				AggregateScore:     82,
				PhotoFlags: []evidence.PhotoFlag{
					{PhotoURL: "photo1.jpg", Category: evidence.FlagBlurry, Notes: "Blurry image"},
				},
				CreatedAt: time.Now(),
			}, nil
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/"+inspectionID.String()+"/evidence-quality", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetEvidenceQuality(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d. Body: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var response EvidenceQualityScoreResponse
	json.NewDecoder(rr.Body).Decode(&response)

	if response.ClarityScore != 80 {
		t.Errorf("got clarity_score %d, want 80", response.ClarityScore)
	}
	if response.AggregateScore != 82 {
		t.Errorf("got aggregate_score %d, want 82", response.AggregateScore)
	}
	if len(response.PhotoFlags) != 1 {
		t.Errorf("got %d photo flags, want 1", len(response.PhotoFlags))
	}
}

func TestEvidenceHandler_GetEvidenceQuality_NotFound(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockEvidenceService{
		getByInspectionFunc: func(ctx context.Context, insID uuid.UUID) (*evidence.EvidenceQualityScore, error) {
			return nil, nil // No score found
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/"+inspectionID.String()+"/evidence-quality", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetEvidenceQuality(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestEvidenceHandler_GetEvidenceQuality_InvalidInspectionID(t *testing.T) {
	handler := NewEvidenceHandler(nil, testLogger(), nil, &mockEvidenceService{})

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/invalid/evidence-quality", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.GetEvidenceQuality(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// ============================================================================
// CheckQualityThreshold Tests
// ============================================================================

func TestEvidenceHandler_CheckQualityThreshold_MeetsThreshold(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockEvidenceService{
		getThresholdFromConfigFunc: func(ctx context.Context, tenantID *uuid.UUID) (int, error) {
			return 60, nil
		},
		checkThresholdFunc: func(ctx context.Context, insID uuid.UUID, threshold int) (bool, *evidence.EvidenceQualityScore, error) {
			return true, &evidence.EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       insID,
				ClarityScore:       80,
				RelevanceScore:     85,
				CompletenessScore:  90,
				VerifiabilityScore: 75,
				AggregateScore:     82,
			}, nil
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/"+inspectionID.String()+"/evidence-quality/threshold", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CheckQualityThreshold(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d. Body: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["meets_threshold"].(bool) != true {
		t.Errorf("got meets_threshold %v, want true", response["meets_threshold"])
	}
	if response["can_approve"].(bool) != true {
		t.Errorf("got can_approve %v, want true", response["can_approve"])
	}
	if response["requires_rework"].(bool) != false {
		t.Errorf("got requires_rework %v, want false", response["requires_rework"])
	}
}

func TestEvidenceHandler_CheckQualityThreshold_BelowThreshold(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockEvidenceService{
		getThresholdFromConfigFunc: func(ctx context.Context, tenantID *uuid.UUID) (int, error) {
			return 70, nil
		},
		checkThresholdFunc: func(ctx context.Context, insID uuid.UUID, threshold int) (bool, *evidence.EvidenceQualityScore, error) {
			return false, &evidence.EvidenceQualityScore{
				ID:                 uuid.New(),
				InspectionID:       insID,
				ClarityScore:       50,
				RelevanceScore:     55,
				CompletenessScore:  60,
				VerifiabilityScore: 45,
				AggregateScore:     52,
			}, nil
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/"+inspectionID.String()+"/evidence-quality/threshold", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CheckQualityThreshold(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d. Body: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["meets_threshold"].(bool) != false {
		t.Errorf("got meets_threshold %v, want false", response["meets_threshold"])
	}
	if response["can_approve"].(bool) != false {
		t.Errorf("got can_approve %v, want false", response["can_approve"])
	}
	if response["requires_rework"].(bool) != true {
		t.Errorf("got requires_rework %v, want true", response["requires_rework"])
	}
	if response["aggregate_score"].(float64) != 52 {
		t.Errorf("got aggregate_score %v, want 52", response["aggregate_score"])
	}
}

func TestEvidenceHandler_CheckQualityThreshold_NoScore(t *testing.T) {
	inspectionID := uuid.New()

	mockService := &mockEvidenceService{
		getThresholdFromConfigFunc: func(ctx context.Context, tenantID *uuid.UUID) (int, error) {
			return 60, nil
		},
		checkThresholdFunc: func(ctx context.Context, insID uuid.UUID, threshold int) (bool, *evidence.EvidenceQualityScore, error) {
			return false, nil, fmt.Errorf("no quality score found for inspection %s", insID)
		},
	}

	handler := NewEvidenceHandler(nil, testLogger(), nil, mockService)

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/"+inspectionID.String()+"/evidence-quality/threshold", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", inspectionID.String())
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CheckQualityThreshold(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("got status %d, want %d. Body: %s", rr.Code, http.StatusOK, rr.Body.String())
	}

	var response map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&response)

	if response["meets_threshold"].(bool) != false {
		t.Errorf("got meets_threshold %v, want false", response["meets_threshold"])
	}
	if response["can_approve"].(bool) != false {
		t.Errorf("got can_approve %v, want false", response["can_approve"])
	}
}

func TestEvidenceHandler_CheckQualityThreshold_InvalidInspectionID(t *testing.T) {
	handler := NewEvidenceHandler(nil, testLogger(), nil, &mockEvidenceService{})

	req := httptest.NewRequest(http.MethodGet, "/v1/inspections/invalid/evidence-quality/threshold", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ENGINEER")

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "invalid")
	ctx = context.WithValue(ctx, chi.RouteCtxKey, rctx)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.CheckQualityThreshold(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("got status %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

// Package evidence provides evidence quality scoring and management.
package evidence

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// PhotoFlagCategory represents the category of a photo flag.
type PhotoFlagCategory string

const (
	FlagBlurry              PhotoFlagCategory = "BLURRY"
	FlagWrongAsset          PhotoFlagCategory = "WRONG_ASSET"
	FlagPoorAngle           PhotoFlagCategory = "POOR_ANGLE"
	FlagInsufficientContext PhotoFlagCategory = "INSUFFICIENT_CONTEXT"
)

// ValidPhotoFlagCategories returns all valid photo flag categories.
func ValidPhotoFlagCategories() []PhotoFlagCategory {
	return []PhotoFlagCategory{
		FlagBlurry,
		FlagWrongAsset,
		FlagPoorAngle,
		FlagInsufficientContext,
	}
}

// IsValid checks if the photo flag category is valid.
func (c PhotoFlagCategory) IsValid() bool {
	for _, valid := range ValidPhotoFlagCategories() {
		if c == valid {
			return true
		}
	}
	return false
}

// PhotoFlag represents a flag on a specific photo.
type PhotoFlag struct {
	PhotoURL string            `json:"photo_url"`
	Category PhotoFlagCategory `json:"category"`
	Notes    string            `json:"notes,omitempty"`
}

// EvidenceQualityScore represents the quality assessment of inspection evidence.
type EvidenceQualityScore struct {
	ID                 uuid.UUID   `json:"id"`
	InspectionID       uuid.UUID   `json:"inspection_id"`
	ReviewerID         uuid.UUID   `json:"reviewer_id"`
	ClarityScore       int         `json:"clarity_score"`       // 0-100
	RelevanceScore     int         `json:"relevance_score"`     // 0-100
	CompletenessScore  int         `json:"completeness_score"`  // 0-100
	VerifiabilityScore int         `json:"verifiability_score"` // 0-100
	AggregateScore     int         `json:"aggregate_score"`     // Weighted average
	PhotoFlags         []PhotoFlag `json:"photo_flags"`
	CreatedAt          time.Time   `json:"created_at"`
}

// Validate checks if the evidence quality score is valid.
func (s *EvidenceQualityScore) Validate() error {
	if s.InspectionID == uuid.Nil {
		return fmt.Errorf("inspection_id is required")
	}
	if s.ReviewerID == uuid.Nil {
		return fmt.Errorf("reviewer_id is required")
	}
	if s.ClarityScore < 0 || s.ClarityScore > 100 {
		return fmt.Errorf("clarity_score must be between 0 and 100")
	}
	if s.RelevanceScore < 0 || s.RelevanceScore > 100 {
		return fmt.Errorf("relevance_score must be between 0 and 100")
	}
	if s.CompletenessScore < 0 || s.CompletenessScore > 100 {
		return fmt.Errorf("completeness_score must be between 0 and 100")
	}
	if s.VerifiabilityScore < 0 || s.VerifiabilityScore > 100 {
		return fmt.Errorf("verifiability_score must be between 0 and 100")
	}
	return nil
}

// CreateScoreRequest represents a request to create an evidence quality score.
type CreateScoreRequest struct {
	InspectionID       uuid.UUID   `json:"inspection_id"`
	ReviewerID         uuid.UUID   `json:"reviewer_id"`
	ClarityScore       int         `json:"clarity_score"`
	RelevanceScore     int         `json:"relevance_score"`
	CompletenessScore  int         `json:"completeness_score"`
	VerifiabilityScore int         `json:"verifiability_score"`
	PhotoFlags         []PhotoFlag `json:"photo_flags,omitempty"`
}

// Validate checks if the create score request is valid.
func (r *CreateScoreRequest) Validate() error {
	if r.InspectionID == uuid.Nil {
		return fmt.Errorf("inspection_id is required")
	}
	if r.ReviewerID == uuid.Nil {
		return fmt.Errorf("reviewer_id is required")
	}
	if r.ClarityScore < 0 || r.ClarityScore > 100 {
		return fmt.Errorf("clarity_score must be between 0 and 100")
	}
	if r.RelevanceScore < 0 || r.RelevanceScore > 100 {
		return fmt.Errorf("relevance_score must be between 0 and 100")
	}
	if r.CompletenessScore < 0 || r.CompletenessScore > 100 {
		return fmt.Errorf("completeness_score must be between 0 and 100")
	}
	if r.VerifiabilityScore < 0 || r.VerifiabilityScore > 100 {
		return fmt.Errorf("verifiability_score must be between 0 and 100")
	}
	// Validate photo flags
	for _, flag := range r.PhotoFlags {
		if !flag.Category.IsValid() {
			return fmt.Errorf("invalid photo flag category: %s", flag.Category)
		}
		if flag.PhotoURL == "" {
			return fmt.Errorf("photo_url is required for each flag")
		}
	}
	return nil
}

// FlagPhotoRequest represents a request to flag a photo.
type FlagPhotoRequest struct {
	InspectionID uuid.UUID         `json:"inspection_id"`
	ReviewerID   uuid.UUID         `json:"reviewer_id"`
	PhotoURL     string            `json:"photo_url"`
	Category     PhotoFlagCategory `json:"category"`
	Notes        string            `json:"notes,omitempty"`
}

// Validate checks if the flag photo request is valid.
func (r *FlagPhotoRequest) Validate() error {
	if r.InspectionID == uuid.Nil {
		return fmt.Errorf("inspection_id is required")
	}
	if r.ReviewerID == uuid.Nil {
		return fmt.Errorf("reviewer_id is required")
	}
	if r.PhotoURL == "" {
		return fmt.Errorf("photo_url is required")
	}
	if !r.Category.IsValid() {
		return fmt.Errorf("invalid category: must be one of BLURRY, WRONG_ASSET, POOR_ANGLE, INSUFFICIENT_CONTEXT")
	}
	return nil
}


// Service provides evidence quality scoring operations.
// Implements: Requirements 3.1, 3.2, 3.3, 3.5
type Service struct {
	db *sql.DB
}

// NewService creates a new evidence quality service.
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// DefaultWeights for calculating aggregate score.
var DefaultWeights = struct {
	Clarity       float64
	Relevance     float64
	Completeness  float64
	Verifiability float64
}{
	Clarity:       0.25,
	Relevance:     0.25,
	Completeness:  0.25,
	Verifiability: 0.25,
}

// CalculateAggregate calculates the weighted average of the four dimension scores.
// Implements: Requirement 3.1
func CalculateAggregate(clarity, relevance, completeness, verifiability int) int {
	aggregate := float64(clarity)*DefaultWeights.Clarity +
		float64(relevance)*DefaultWeights.Relevance +
		float64(completeness)*DefaultWeights.Completeness +
		float64(verifiability)*DefaultWeights.Verifiability
	return int(aggregate)
}

// ScoreEvidence creates a new evidence quality score for an inspection.
// Implements: Requirement 3.1
func (s *Service) ScoreEvidence(ctx context.Context, req CreateScoreRequest) (*EvidenceQualityScore, error) {
	// Validate the request
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid score request: %w", err)
	}

	// Verify the inspection exists
	var inspectionExists bool
	err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM inspections WHERE id = $1)",
		req.InspectionID,
	).Scan(&inspectionExists)
	if err != nil {
		return nil, fmt.Errorf("failed to verify inspection: %w", err)
	}
	if !inspectionExists {
		return nil, fmt.Errorf("inspection not found: %s", req.InspectionID)
	}

	// Calculate aggregate score
	aggregateScore := CalculateAggregate(
		req.ClarityScore,
		req.RelevanceScore,
		req.CompletenessScore,
		req.VerifiabilityScore,
	)

	// Create the score
	score := &EvidenceQualityScore{
		ID:                 uuid.New(),
		InspectionID:       req.InspectionID,
		ReviewerID:         req.ReviewerID,
		ClarityScore:       req.ClarityScore,
		RelevanceScore:     req.RelevanceScore,
		CompletenessScore:  req.CompletenessScore,
		VerifiabilityScore: req.VerifiabilityScore,
		AggregateScore:     aggregateScore,
		PhotoFlags:         req.PhotoFlags,
		CreatedAt:          time.Now().UTC(),
	}

	if score.PhotoFlags == nil {
		score.PhotoFlags = []PhotoFlag{}
	}

	// Serialize photo flags to JSON
	flagsJSON, err := json.Marshal(score.PhotoFlags)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize photo flags: %w", err)
	}

	// Insert into database
	query := `
		INSERT INTO evidence_quality_scores (
			id, inspection_id, reviewer_id, clarity_score, relevance_score,
			completeness_score, verifiability_score, aggregate_score, photo_flags, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (inspection_id, reviewer_id) DO UPDATE SET
			clarity_score = EXCLUDED.clarity_score,
			relevance_score = EXCLUDED.relevance_score,
			completeness_score = EXCLUDED.completeness_score,
			verifiability_score = EXCLUDED.verifiability_score,
			aggregate_score = EXCLUDED.aggregate_score,
			photo_flags = EXCLUDED.photo_flags,
			created_at = EXCLUDED.created_at
	`
	_, err = s.db.ExecContext(ctx, query,
		score.ID,
		score.InspectionID,
		score.ReviewerID,
		score.ClarityScore,
		score.RelevanceScore,
		score.CompletenessScore,
		score.VerifiabilityScore,
		score.AggregateScore,
		flagsJSON,
		score.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert score: %w", err)
	}

	return score, nil
}

// FlagPhoto adds a flag to a photo in an existing quality score.
// Implements: Requirement 3.2
func (s *Service) FlagPhoto(ctx context.Context, req FlagPhotoRequest) (*PhotoFlag, error) {
	// Validate the request
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid flag request: %w", err)
	}

	// Get existing score for this inspection/reviewer
	var scoreID uuid.UUID
	var existingFlagsJSON []byte
	err := s.db.QueryRowContext(ctx,
		"SELECT id, photo_flags FROM evidence_quality_scores WHERE inspection_id = $1 AND reviewer_id = $2",
		req.InspectionID, req.ReviewerID,
	).Scan(&scoreID, &existingFlagsJSON)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("no quality score found for inspection %s by reviewer %s", req.InspectionID, req.ReviewerID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get existing score: %w", err)
	}

	// Parse existing flags
	var existingFlags []PhotoFlag
	if len(existingFlagsJSON) > 0 {
		if err := json.Unmarshal(existingFlagsJSON, &existingFlags); err != nil {
			return nil, fmt.Errorf("failed to parse existing flags: %w", err)
		}
	}

	// Create new flag
	newFlag := PhotoFlag{
		PhotoURL: req.PhotoURL,
		Category: req.Category,
		Notes:    req.Notes,
	}

	// Add to existing flags
	existingFlags = append(existingFlags, newFlag)

	// Serialize updated flags
	updatedFlagsJSON, err := json.Marshal(existingFlags)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize flags: %w", err)
	}

	// Update database
	_, err = s.db.ExecContext(ctx,
		"UPDATE evidence_quality_scores SET photo_flags = $1 WHERE id = $2",
		updatedFlagsJSON, scoreID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update flags: %w", err)
	}

	return &newFlag, nil
}

// GetByInspection retrieves the quality score for an inspection.
func (s *Service) GetByInspection(ctx context.Context, inspectionID uuid.UUID) (*EvidenceQualityScore, error) {
	query := `
		SELECT id, inspection_id, reviewer_id, clarity_score, relevance_score,
			   completeness_score, verifiability_score, aggregate_score, photo_flags, created_at
		FROM evidence_quality_scores
		WHERE inspection_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`

	var score EvidenceQualityScore
	var flagsJSON []byte

	err := s.db.QueryRowContext(ctx, query, inspectionID).Scan(
		&score.ID,
		&score.InspectionID,
		&score.ReviewerID,
		&score.ClarityScore,
		&score.RelevanceScore,
		&score.CompletenessScore,
		&score.VerifiabilityScore,
		&score.AggregateScore,
		&flagsJSON,
		&score.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get score: %w", err)
	}

	// Parse photo flags
	if len(flagsJSON) > 0 {
		if err := json.Unmarshal(flagsJSON, &score.PhotoFlags); err != nil {
			return nil, fmt.Errorf("failed to parse flags: %w", err)
		}
	}
	if score.PhotoFlags == nil {
		score.PhotoFlags = []PhotoFlag{}
	}

	return &score, nil
}

// CheckThreshold checks if an inspection's evidence quality meets the threshold.
// Returns true if quality is acceptable, false if it should block approval.
// Implements: Requirement 3.3
func (s *Service) CheckThreshold(ctx context.Context, inspectionID uuid.UUID, threshold int) (bool, *EvidenceQualityScore, error) {
	score, err := s.GetByInspection(ctx, inspectionID)
	if err != nil {
		return false, nil, err
	}
	if score == nil {
		// No score means quality hasn't been assessed yet
		return false, nil, fmt.Errorf("no quality score found for inspection %s", inspectionID)
	}

	return score.AggregateScore >= threshold, score, nil
}

// GetThresholdFromConfig retrieves the evidence quality threshold from policy config.
func (s *Service) GetThresholdFromConfig(ctx context.Context, tenantID *uuid.UUID) (int, error) {
	var threshold int
	var query string
	var args []interface{}

	if tenantID != nil {
		query = `
			SELECT evidence_quality_threshold FROM policy_config 
			WHERE (tenant_id = $1 OR tenant_id IS NULL) AND is_active = true
			ORDER BY tenant_id NULLS LAST
			LIMIT 1
		`
		args = []interface{}{tenantID}
	} else {
		query = `
			SELECT evidence_quality_threshold FROM policy_config 
			WHERE tenant_id IS NULL AND is_active = true
			LIMIT 1
		`
	}

	err := s.db.QueryRowContext(ctx, query, args...).Scan(&threshold)
	if err == sql.ErrNoRows {
		// Default threshold if no config found
		return 60, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get threshold: %w", err)
	}

	return threshold, nil
}

// ServiceInterface defines the interface for evidence quality service operations.
type ServiceInterface interface {
	ScoreEvidence(ctx context.Context, req CreateScoreRequest) (*EvidenceQualityScore, error)
	FlagPhoto(ctx context.Context, req FlagPhotoRequest) (*PhotoFlag, error)
	GetByInspection(ctx context.Context, inspectionID uuid.UUID) (*EvidenceQualityScore, error)
	CheckThreshold(ctx context.Context, inspectionID uuid.UUID, threshold int) (bool, *EvidenceQualityScore, error)
	GetThresholdFromConfig(ctx context.Context, tenantID *uuid.UUID) (int, error)
}

// Ensure Service implements ServiceInterface
var _ ServiceInterface = (*Service)(nil)

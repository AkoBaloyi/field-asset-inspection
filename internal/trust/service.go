// Package trust provides trust score management with proper logging.
// Implements: Requirements 7.1, 7.2, 7.3, 7.4
package trust

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// TrustScoreChange represents a logged trust score change.
// Implements: Requirement 7.4 (log before/after values and factors)
type TrustScoreChange struct {
	ID           uuid.UUID              `json:"id"`
	TechnicianID uuid.UUID              `json:"technician_id"`
	InspectionID *uuid.UUID             `json:"inspection_id,omitempty"`
	TicketID     *uuid.UUID             `json:"ticket_id,omitempty"`
	ScoreBefore  int                    `json:"score_before"`
	ScoreAfter   int                    `json:"score_after"`
	ScoreDelta   int                    `json:"score_delta"`
	Factors      map[string]interface{} `json:"factors"`
	ChangeReason string                 `json:"change_reason"`
	CreatedAt    time.Time              `json:"created_at"`
}

// TrustScoreFactors contains the factors that influence trust score calculation.
type TrustScoreFactors struct {
	SLAMet              bool    `json:"sla_met"`
	EvidenceQuality     int     `json:"evidence_quality"`
	ReworkCount         int     `json:"rework_count"`
	TimelinessScore     int     `json:"timeliness_score"`
	CompletenessScore   int     `json:"completeness_score"`
	AccuracyScore       int     `json:"accuracy_score"`
	ConsistencyScore    int     `json:"consistency_score"`
}

// UpdateTrustScoreInput contains the input for updating a trust score.
type UpdateTrustScoreInput struct {
	TechnicianID    uuid.UUID
	InspectionID    *uuid.UUID
	TicketID        *uuid.UUID
	SLAMet          bool
	EvidenceQuality int  // 0-100, from evidence quality score
	ReworkCount     int  // Number of rework requests for this inspection
	ChangeReason    string
}

// TrustService provides trust score management operations.
type TrustService struct {
	db *sql.DB
}

// NewTrustService creates a new trust service.
func NewTrustService(db *sql.DB) *TrustService {
	return &TrustService{db: db}
}


// GetCurrentScore retrieves the current trust score for a technician.
func (s *TrustService) GetCurrentScore(ctx context.Context, technicianID uuid.UUID) (int, error) {
	var score sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT overall_score FROM technician_trust_scores WHERE user_id = $1
	`, technicianID).Scan(&score)
	
	if err == sql.ErrNoRows {
		return 50, nil // Default score for new technicians
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get trust score: %w", err)
	}
	
	if !score.Valid {
		return 50, nil
	}
	return int(score.Int64), nil
}

// UpdateTrustScore updates a technician's trust score after final approval.
// Implements: Requirements 7.1, 7.2, 7.4
// - 7.1: Only called after final approval (CloseTicket)
// - 7.2: Incorporates evidence quality, timeliness, and rework history
// - 7.4: Logs before/after values and factors
func (s *TrustService) UpdateTrustScore(ctx context.Context, input UpdateTrustScoreInput) (*TrustScoreChange, error) {
	// Get current score
	scoreBefore, err := s.GetCurrentScore(ctx, input.TechnicianID)
	if err != nil {
		return nil, err
	}

	// Calculate new score based on factors
	scoreAfter := s.calculateNewScore(scoreBefore, input)
	scoreDelta := scoreAfter - scoreBefore

	// Build factors map for logging
	factors := map[string]interface{}{
		"sla_met":          input.SLAMet,
		"evidence_quality": input.EvidenceQuality,
		"rework_count":     input.ReworkCount,
	}

	// Create change record
	change := &TrustScoreChange{
		ID:           uuid.New(),
		TechnicianID: input.TechnicianID,
		InspectionID: input.InspectionID,
		TicketID:     input.TicketID,
		ScoreBefore:  scoreBefore,
		ScoreAfter:   scoreAfter,
		ScoreDelta:   scoreDelta,
		Factors:      factors,
		ChangeReason: input.ChangeReason,
		CreatedAt:    time.Now(),
	}

	// Start transaction
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Log the change
	factorsJSON, _ := json.Marshal(factors)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO trust_score_changes (
			id, technician_id, inspection_id, ticket_id,
			score_before, score_after, score_delta, factors, change_reason, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, change.ID, change.TechnicianID, change.InspectionID, change.TicketID,
		change.ScoreBefore, change.ScoreAfter, change.ScoreDelta, factorsJSON,
		change.ChangeReason, change.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to log trust score change: %w", err)
	}

	// Update the trust score
	_, err = tx.ExecContext(ctx, `
		INSERT INTO technician_trust_scores (user_id, overall_score, evidence_quality_score, last_calculated_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (user_id) DO UPDATE SET 
			overall_score = $2, 
			evidence_quality_score = $3,
			last_calculated_at = NOW()
	`, input.TechnicianID, scoreAfter, input.EvidenceQuality)
	if err != nil {
		return nil, fmt.Errorf("failed to update trust score: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return change, nil
}

// calculateNewScore calculates the new trust score based on factors.
// Implements: Requirement 7.2 (evidence quality, timeliness, rework history)
func (s *TrustService) calculateNewScore(currentScore int, input UpdateTrustScoreInput) int {
	delta := 0

	// Factor 1: SLA compliance (timeliness)
	if input.SLAMet {
		delta += 2 // Bonus for meeting SLA
	} else {
		delta -= 5 // Penalty for missing SLA
	}

	// Factor 2: Evidence quality (0-100)
	// High quality (>80) gives bonus, low quality (<50) gives penalty
	if input.EvidenceQuality >= 80 {
		delta += 3 // Excellent evidence quality bonus
	} else if input.EvidenceQuality >= 60 {
		delta += 1 // Good evidence quality bonus
	} else if input.EvidenceQuality < 50 {
		delta -= 3 // Poor evidence quality penalty
	}

	// Factor 3: Rework history
	// Each rework request reduces the score
	if input.ReworkCount > 0 {
		delta -= input.ReworkCount * 2 // -2 per rework request
	}

	// Apply delta with bounds
	newScore := currentScore + delta
	if newScore > 100 {
		newScore = 100
	}
	if newScore < 0 {
		newScore = 0
	}

	return newScore
}

// GetChangeHistory retrieves the trust score change history for a technician.
func (s *TrustService) GetChangeHistory(ctx context.Context, technicianID uuid.UUID, limit int) ([]TrustScoreChange, error) {
	if limit <= 0 {
		limit = 50
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, technician_id, inspection_id, ticket_id,
		       score_before, score_after, score_delta, factors, change_reason, created_at
		FROM trust_score_changes
		WHERE technician_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, technicianID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get change history: %w", err)
	}
	defer rows.Close()

	var changes []TrustScoreChange
	for rows.Next() {
		var c TrustScoreChange
		var inspID, ticketID sql.NullString
		var factorsJSON []byte

		err := rows.Scan(
			&c.ID, &c.TechnicianID, &inspID, &ticketID,
			&c.ScoreBefore, &c.ScoreAfter, &c.ScoreDelta, &factorsJSON,
			&c.ChangeReason, &c.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan change: %w", err)
		}

		if inspID.Valid {
			id, _ := uuid.Parse(inspID.String)
			c.InspectionID = &id
		}
		if ticketID.Valid {
			id, _ := uuid.Parse(ticketID.String)
			c.TicketID = &id
		}
		json.Unmarshal(factorsJSON, &c.Factors)

		changes = append(changes, c)
	}

	return changes, nil
}

// TrustServiceInterface defines the interface for trust service operations.
type TrustServiceInterface interface {
	GetCurrentScore(ctx context.Context, technicianID uuid.UUID) (int, error)
	UpdateTrustScore(ctx context.Context, input UpdateTrustScoreInput) (*TrustScoreChange, error)
	GetChangeHistory(ctx context.Context, technicianID uuid.UUID, limit int) ([]TrustScoreChange, error)
}

// Ensure TrustService implements TrustServiceInterface
var _ TrustServiceInterface = (*TrustService)(nil)

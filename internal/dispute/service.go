// Package dispute provides dispute management for inspection disagreements.
package dispute

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Service provides dispute management operations.
// Disputes allow Engineers to formally challenge inspection findings while
// preserving the original inspection data.
type Service struct {
	db *sql.DB
}

// NewService creates a new dispute service.
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// CreateDispute creates a new dispute linked to an inspection.
// The original inspection data is preserved and not modified.
// Implements: Requirements 2.1, 2.2
func (s *Service) CreateDispute(ctx context.Context, req CreateDisputeRequest) (*Dispute, error) {
	// Validate the request
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid dispute request: %w", err)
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

	// Create the dispute
	dispute, err := NewDispute(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create dispute: %w", err)
	}

	// Insert into database
	query := `
		INSERT INTO disputes (id, inspection_id, raised_by, category, reasoning, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err = s.db.ExecContext(ctx, query,
		dispute.ID,
		dispute.InspectionID,
		dispute.RaisedBy,
		dispute.Category,
		dispute.Reasoning,
		dispute.Status,
		dispute.CreatedAt,
		dispute.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert dispute: %w", err)
	}

	return dispute, nil
}

// AddRebuttal adds a rebuttal to a dispute without modifying the original inspection.
// Implements: Requirement 2.3
func (s *Service) AddRebuttal(ctx context.Context, req CreateRebuttalRequest) (*Rebuttal, error) {
	// Validate the request
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid rebuttal request: %w", err)
	}

	// Verify the dispute exists and is not already resolved
	var disputeStatus DisputeStatus
	err := s.db.QueryRowContext(ctx,
		"SELECT status FROM disputes WHERE id = $1",
		req.DisputeID,
	).Scan(&disputeStatus)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("dispute not found: %s", req.DisputeID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to verify dispute: %w", err)
	}
	if disputeStatus == StatusResolved || disputeStatus == StatusEscalated {
		return nil, fmt.Errorf("cannot add rebuttal to %s dispute", disputeStatus)
	}

	// Create the rebuttal
	rebuttal, err := NewRebuttal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create rebuttal: %w", err)
	}

	// Serialize additional evidence to JSON
	evidenceJSON, err := json.Marshal(rebuttal.AdditionalEvidence)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize evidence: %w", err)
	}

	// Insert into database (trigger will update dispute status)
	query := `
		INSERT INTO dispute_rebuttals (id, dispute_id, technician_id, rebuttal_text, additional_evidence, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err = s.db.ExecContext(ctx, query,
		rebuttal.ID,
		rebuttal.DisputeID,
		rebuttal.TechnicianID,
		rebuttal.RebuttalText,
		evidenceJSON,
		rebuttal.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert rebuttal: %w", err)
	}

	return rebuttal, nil
}


// ResolveDispute resolves a dispute with one of the valid resolution types.
// Implements: Requirement 2.4
func (s *Service) ResolveDispute(ctx context.Context, req CreateResolutionRequest) (*Resolution, error) {
	// Validate the request
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("invalid resolution request: %w", err)
	}

	// Verify the dispute exists and is not already resolved
	var disputeStatus DisputeStatus
	err := s.db.QueryRowContext(ctx,
		"SELECT status FROM disputes WHERE id = $1",
		req.DisputeID,
	).Scan(&disputeStatus)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("dispute not found: %s", req.DisputeID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to verify dispute: %w", err)
	}
	if disputeStatus == StatusResolved || disputeStatus == StatusEscalated {
		return nil, fmt.Errorf("dispute already %s", disputeStatus)
	}

	// Create the resolution
	resolution, err := NewResolution(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create resolution: %w", err)
	}

	// Insert into database (trigger will update dispute status)
	query := `
		INSERT INTO dispute_resolutions (id, dispute_id, resolved_by, resolution_type, justification, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err = s.db.ExecContext(ctx, query,
		resolution.ID,
		resolution.DisputeID,
		resolution.ResolvedBy,
		resolution.Type,
		resolution.Justification,
		resolution.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert resolution: %w", err)
	}

	return resolution, nil
}

// GetByID retrieves a dispute by its ID.
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*Dispute, error) {
	query := `
		SELECT id, inspection_id, raised_by, category, reasoning, status, created_at, updated_at
		FROM disputes
		WHERE id = $1
	`

	var d Dispute
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&d.ID,
		&d.InspectionID,
		&d.RaisedBy,
		&d.Category,
		&d.Reasoning,
		&d.Status,
		&d.CreatedAt,
		&d.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get dispute: %w", err)
	}

	return &d, nil
}

// GetByInspection retrieves all disputes for an inspection.
func (s *Service) GetByInspection(ctx context.Context, inspectionID uuid.UUID) ([]Dispute, error) {
	query := `
		SELECT id, inspection_id, raised_by, category, reasoning, status, created_at, updated_at
		FROM disputes
		WHERE inspection_id = $1
		ORDER BY created_at ASC
	`

	rows, err := s.db.QueryContext(ctx, query, inspectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query disputes: %w", err)
	}
	defer rows.Close()

	var disputes []Dispute
	for rows.Next() {
		var d Dispute
		err := rows.Scan(
			&d.ID,
			&d.InspectionID,
			&d.RaisedBy,
			&d.Category,
			&d.Reasoning,
			&d.Status,
			&d.CreatedAt,
			&d.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan dispute: %w", err)
		}
		disputes = append(disputes, d)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating disputes: %w", err)
	}

	return disputes, nil
}

// GetDisputeHistory retrieves the complete history of a dispute including rebuttals and resolution.
// Implements: Requirement 2.5
func (s *Service) GetDisputeHistory(ctx context.Context, disputeID uuid.UUID) (*DisputeHistory, error) {
	// Get the dispute
	dispute, err := s.GetByID(ctx, disputeID)
	if err != nil {
		return nil, err
	}
	if dispute == nil {
		return nil, fmt.Errorf("dispute not found: %s", disputeID)
	}

	// Get rebuttals
	rebuttals, err := s.getRebuttals(ctx, disputeID)
	if err != nil {
		return nil, err
	}
	dispute.Rebuttals = rebuttals

	// Get resolution
	resolution, err := s.getResolution(ctx, disputeID)
	if err != nil {
		return nil, err
	}
	dispute.Resolution = resolution

	// Build and return history
	return dispute.GetHistory(), nil
}

// getRebuttals retrieves all rebuttals for a dispute.
func (s *Service) getRebuttals(ctx context.Context, disputeID uuid.UUID) ([]Rebuttal, error) {
	query := `
		SELECT id, dispute_id, technician_id, rebuttal_text, additional_evidence, created_at
		FROM dispute_rebuttals
		WHERE dispute_id = $1
		ORDER BY created_at ASC
	`

	rows, err := s.db.QueryContext(ctx, query, disputeID)
	if err != nil {
		return nil, fmt.Errorf("failed to query rebuttals: %w", err)
	}
	defer rows.Close()

	var rebuttals []Rebuttal
	for rows.Next() {
		var r Rebuttal
		var evidenceJSON []byte
		err := rows.Scan(
			&r.ID,
			&r.DisputeID,
			&r.TechnicianID,
			&r.RebuttalText,
			&evidenceJSON,
			&r.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan rebuttal: %w", err)
		}

		// Parse additional evidence
		if len(evidenceJSON) > 0 {
			if err := json.Unmarshal(evidenceJSON, &r.AdditionalEvidence); err != nil {
				return nil, fmt.Errorf("failed to parse evidence: %w", err)
			}
		}
		if r.AdditionalEvidence == nil {
			r.AdditionalEvidence = []string{}
		}

		rebuttals = append(rebuttals, r)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rebuttals: %w", err)
	}

	return rebuttals, nil
}

// getResolution retrieves the resolution for a dispute.
func (s *Service) getResolution(ctx context.Context, disputeID uuid.UUID) (*Resolution, error) {
	query := `
		SELECT id, dispute_id, resolved_by, resolution_type, justification, created_at
		FROM dispute_resolutions
		WHERE dispute_id = $1
	`

	var r Resolution
	err := s.db.QueryRowContext(ctx, query, disputeID).Scan(
		&r.ID,
		&r.DisputeID,
		&r.ResolvedBy,
		&r.Type,
		&r.Justification,
		&r.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get resolution: %w", err)
	}

	return &r, nil
}

// GetInspectionSnapshot retrieves the original inspection data at the time of dispute.
// This ensures the original inspection is never modified by disputes.
// Implements: Requirement 2.2
func (s *Service) GetInspectionSnapshot(ctx context.Context, inspectionID uuid.UUID) (map[string]interface{}, error) {
	query := `
		SELECT id, asset_id, template_id, status, findings, created_at, updated_at
		FROM inspections
		WHERE id = $1
	`

	var id, assetID, templateID uuid.UUID
	var status string
	var findings []byte
	var createdAt, updatedAt time.Time

	err := s.db.QueryRowContext(ctx, query, inspectionID).Scan(
		&id, &assetID, &templateID, &status, &findings, &createdAt, &updatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("inspection not found: %s", inspectionID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get inspection: %w", err)
	}

	snapshot := map[string]interface{}{
		"id":          id.String(),
		"asset_id":    assetID.String(),
		"template_id": templateID.String(),
		"status":      status,
		"created_at":  createdAt,
		"updated_at":  updatedAt,
	}

	if len(findings) > 0 {
		var findingsData interface{}
		if err := json.Unmarshal(findings, &findingsData); err == nil {
			snapshot["findings"] = findingsData
		}
	}

	return snapshot, nil
}

// ServiceInterface defines the interface for dispute service operations.
type ServiceInterface interface {
	CreateDispute(ctx context.Context, req CreateDisputeRequest) (*Dispute, error)
	AddRebuttal(ctx context.Context, req CreateRebuttalRequest) (*Rebuttal, error)
	ResolveDispute(ctx context.Context, req CreateResolutionRequest) (*Resolution, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Dispute, error)
	GetByInspection(ctx context.Context, inspectionID uuid.UUID) ([]Dispute, error)
	GetDisputeHistory(ctx context.Context, disputeID uuid.UUID) (*DisputeHistory, error)
	GetInspectionSnapshot(ctx context.Context, inspectionID uuid.UUID) (map[string]interface{}, error)
}

// Ensure Service implements ServiceInterface
var _ ServiceInterface = (*Service)(nil)

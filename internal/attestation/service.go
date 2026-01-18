// Package attestation provides formal attestation management for critical workflow actions.
package attestation

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Service provides attestation management operations.
// Attestations are immutable once created - they cannot be modified or deleted.
type Service struct {
	db *sql.DB
}

// NewService creates a new attestation service.
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Create creates a new attestation and stores it in the database.
// The attestation is immutable once created.
// Implements: Requirements 1.1, 1.2, 1.3, 1.4, 1.5, 8.1
func (s *Service) Create(ctx context.Context, req CreateAttestationRequest) (*Attestation, error) {
	// Create the attestation with hash calculation
	attestation, err := NewAttestation(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create attestation: %w", err)
	}

	// Insert into database
	query := `
		INSERT INTO attestations (
			id, action_type, actor_id, actor_name, actor_role,
			declaration, resource_type, resource_id, timestamp,
			ip_address, device_id, data_hash, content_hash
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`

	_, err = s.db.ExecContext(ctx, query,
		attestation.ID,
		attestation.ActionType,
		attestation.ActorID,
		attestation.ActorName,
		attestation.ActorRole,
		attestation.Declaration,
		attestation.ResourceType,
		attestation.ResourceID,
		attestation.Timestamp,
		attestation.IPAddress,
		attestation.DeviceID,
		attestation.DataHash,
		attestation.ContentHash,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert attestation: %w", err)
	}

	return attestation, nil
}

// GetByID retrieves an attestation by its ID.
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*Attestation, error) {
	query := `
		SELECT id, action_type, actor_id, actor_name, actor_role,
			   declaration, resource_type, resource_id, timestamp,
			   ip_address, device_id, data_hash, content_hash
		FROM attestations
		WHERE id = $1
	`

	var a Attestation
	var ipAddress, deviceID sql.NullString

	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&a.ID,
		&a.ActionType,
		&a.ActorID,
		&a.ActorName,
		&a.ActorRole,
		&a.Declaration,
		&a.ResourceType,
		&a.ResourceID,
		&a.Timestamp,
		&ipAddress,
		&deviceID,
		&a.DataHash,
		&a.ContentHash,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get attestation: %w", err)
	}

	if ipAddress.Valid {
		a.IPAddress = ipAddress.String
	}
	if deviceID.Valid {
		a.DeviceID = deviceID.String
	}

	return &a, nil
}

// GetByResource retrieves all attestations for a specific resource.
// Implements: Requirement 1.7 (attestations included in outputs)
func (s *Service) GetByResource(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID) ([]Attestation, error) {
	query := `
		SELECT id, action_type, actor_id, actor_name, actor_role,
			   declaration, resource_type, resource_id, timestamp,
			   ip_address, device_id, data_hash, content_hash
		FROM attestations
		WHERE resource_type = $1 AND resource_id = $2
		ORDER BY timestamp ASC
	`

	rows, err := s.db.QueryContext(ctx, query, resourceType, resourceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query attestations: %w", err)
	}
	defer rows.Close()

	var attestations []Attestation
	for rows.Next() {
		var a Attestation
		var ipAddress, deviceID sql.NullString

		err := rows.Scan(
			&a.ID,
			&a.ActionType,
			&a.ActorID,
			&a.ActorName,
			&a.ActorRole,
			&a.Declaration,
			&a.ResourceType,
			&a.ResourceID,
			&a.Timestamp,
			&ipAddress,
			&deviceID,
			&a.DataHash,
			&a.ContentHash,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan attestation: %w", err)
		}

		if ipAddress.Valid {
			a.IPAddress = ipAddress.String
		}
		if deviceID.Valid {
			a.DeviceID = deviceID.String
		}

		attestations = append(attestations, a)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating attestations: %w", err)
	}

	return attestations, nil
}

// GetByActor retrieves all attestations made by a specific actor.
func (s *Service) GetByActor(ctx context.Context, actorID uuid.UUID) ([]Attestation, error) {
	query := `
		SELECT id, action_type, actor_id, actor_name, actor_role,
			   declaration, resource_type, resource_id, timestamp,
			   ip_address, device_id, data_hash, content_hash
		FROM attestations
		WHERE actor_id = $1
		ORDER BY timestamp DESC
	`

	rows, err := s.db.QueryContext(ctx, query, actorID)
	if err != nil {
		return nil, fmt.Errorf("failed to query attestations: %w", err)
	}
	defer rows.Close()

	var attestations []Attestation
	for rows.Next() {
		var a Attestation
		var ipAddress, deviceID sql.NullString

		err := rows.Scan(
			&a.ID,
			&a.ActionType,
			&a.ActorID,
			&a.ActorName,
			&a.ActorRole,
			&a.Declaration,
			&a.ResourceType,
			&a.ResourceID,
			&a.Timestamp,
			&ipAddress,
			&deviceID,
			&a.DataHash,
			&a.ContentHash,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan attestation: %w", err)
		}

		if ipAddress.Valid {
			a.IPAddress = ipAddress.String
		}
		if deviceID.Valid {
			a.DeviceID = deviceID.String
		}

		attestations = append(attestations, a)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating attestations: %w", err)
	}

	return attestations, nil
}

// Verify verifies the integrity of an attestation by recalculating its hash.
// Returns true if the attestation is valid, false if it has been tampered with.
func (s *Service) Verify(ctx context.Context, attestationID uuid.UUID) (bool, error) {
	attestation, err := s.GetByID(ctx, attestationID)
	if err != nil {
		return false, fmt.Errorf("failed to get attestation: %w", err)
	}
	if attestation == nil {
		return false, fmt.Errorf("attestation not found")
	}

	return attestation.Verify()
}

// GetByResourceAndAction retrieves attestations for a resource filtered by action type.
func (s *Service) GetByResourceAndAction(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID, actionType ActionType) ([]Attestation, error) {
	query := `
		SELECT id, action_type, actor_id, actor_name, actor_role,
			   declaration, resource_type, resource_id, timestamp,
			   ip_address, device_id, data_hash, content_hash
		FROM attestations
		WHERE resource_type = $1 AND resource_id = $2 AND action_type = $3
		ORDER BY timestamp ASC
	`

	rows, err := s.db.QueryContext(ctx, query, resourceType, resourceID, actionType)
	if err != nil {
		return nil, fmt.Errorf("failed to query attestations: %w", err)
	}
	defer rows.Close()

	var attestations []Attestation
	for rows.Next() {
		var a Attestation
		var ipAddress, deviceID sql.NullString

		err := rows.Scan(
			&a.ID,
			&a.ActionType,
			&a.ActorID,
			&a.ActorName,
			&a.ActorRole,
			&a.Declaration,
			&a.ResourceType,
			&a.ResourceID,
			&a.Timestamp,
			&ipAddress,
			&deviceID,
			&a.DataHash,
			&a.ContentHash,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan attestation: %w", err)
		}

		if ipAddress.Valid {
			a.IPAddress = ipAddress.String
		}
		if deviceID.Valid {
			a.DeviceID = deviceID.String
		}

		attestations = append(attestations, a)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating attestations: %w", err)
	}

	return attestations, nil
}

// HasAttestation checks if a resource has an attestation of a specific action type.
// This is used to enforce attestation requirements for workflow actions.
// Implements: Requirements 1.1, 1.2, 1.3, 1.4, 1.5
func (s *Service) HasAttestation(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID, actionType ActionType) (bool, error) {
	query := `
		SELECT EXISTS(
			SELECT 1 FROM attestations
			WHERE resource_type = $1 AND resource_id = $2 AND action_type = $3
		)
	`

	var exists bool
	err := s.db.QueryRowContext(ctx, query, resourceType, resourceID, actionType).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check attestation existence: %w", err)
	}

	return exists, nil
}

// GetLatestByResource retrieves the most recent attestation for a resource.
func (s *Service) GetLatestByResource(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID) (*Attestation, error) {
	query := `
		SELECT id, action_type, actor_id, actor_name, actor_role,
			   declaration, resource_type, resource_id, timestamp,
			   ip_address, device_id, data_hash, content_hash
		FROM attestations
		WHERE resource_type = $1 AND resource_id = $2
		ORDER BY timestamp DESC
		LIMIT 1
	`

	var a Attestation
	var ipAddress, deviceID sql.NullString

	err := s.db.QueryRowContext(ctx, query, resourceType, resourceID).Scan(
		&a.ID,
		&a.ActionType,
		&a.ActorID,
		&a.ActorName,
		&a.ActorRole,
		&a.Declaration,
		&a.ResourceType,
		&a.ResourceID,
		&a.Timestamp,
		&ipAddress,
		&deviceID,
		&a.DataHash,
		&a.ContentHash,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get latest attestation: %w", err)
	}

	if ipAddress.Valid {
		a.IPAddress = ipAddress.String
	}
	if deviceID.Valid {
		a.DeviceID = deviceID.String
	}

	return &a, nil
}

// GetByTimeRange retrieves attestations within a time range.
func (s *Service) GetByTimeRange(ctx context.Context, start, end time.Time) ([]Attestation, error) {
	query := `
		SELECT id, action_type, actor_id, actor_name, actor_role,
			   declaration, resource_type, resource_id, timestamp,
			   ip_address, device_id, data_hash, content_hash
		FROM attestations
		WHERE timestamp >= $1 AND timestamp <= $2
		ORDER BY timestamp ASC
	`

	rows, err := s.db.QueryContext(ctx, query, start, end)
	if err != nil {
		return nil, fmt.Errorf("failed to query attestations: %w", err)
	}
	defer rows.Close()

	var attestations []Attestation
	for rows.Next() {
		var a Attestation
		var ipAddress, deviceID sql.NullString

		err := rows.Scan(
			&a.ID,
			&a.ActionType,
			&a.ActorID,
			&a.ActorName,
			&a.ActorRole,
			&a.Declaration,
			&a.ResourceType,
			&a.ResourceID,
			&a.Timestamp,
			&ipAddress,
			&deviceID,
			&a.DataHash,
			&a.ContentHash,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan attestation: %w", err)
		}

		if ipAddress.Valid {
			a.IPAddress = ipAddress.String
		}
		if deviceID.Valid {
			a.DeviceID = deviceID.String
		}

		attestations = append(attestations, a)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating attestations: %w", err)
	}

	return attestations, nil
}

// RequireAttestation is a helper that creates an attestation and returns an error
// if the attestation cannot be created. This is used to enforce attestation
// requirements for critical workflow actions.
func (s *Service) RequireAttestation(ctx context.Context, req CreateAttestationRequest) (*Attestation, error) {
	attestation, err := s.Create(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("attestation required but failed to create: %w", err)
	}
	return attestation, nil
}

// FormatForDisplay formats an attestation for human-readable display.
// Implements: Requirement 8.3 (format attestation as human-readable text)
func (a *Attestation) FormatForDisplay() string {
	return fmt.Sprintf(
		"ATTESTATION\n"+
			"Action: %s\n"+
			"Actor: %s (%s)\n"+
			"Timestamp: %s\n"+
			"Declaration: %s\n"+
			"Resource: %s/%s\n"+
			"Data Hash: %s\n"+
			"Integrity Hash: %s",
		a.ActionType,
		a.ActorName,
		a.ActorRole,
		a.Timestamp.Format(time.RFC3339),
		a.Declaration,
		a.ResourceType,
		a.ResourceID,
		a.DataHash,
		a.ContentHash[:16]+"...",
	)
}

// ServiceInterface defines the interface for attestation service operations.
// This allows for mocking in tests.
type ServiceInterface interface {
	Create(ctx context.Context, req CreateAttestationRequest) (*Attestation, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Attestation, error)
	GetByResource(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID) ([]Attestation, error)
	GetByActor(ctx context.Context, actorID uuid.UUID) ([]Attestation, error)
	Verify(ctx context.Context, attestationID uuid.UUID) (bool, error)
	GetByResourceAndAction(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID, actionType ActionType) ([]Attestation, error)
	HasAttestation(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID, actionType ActionType) (bool, error)
	GetLatestByResource(ctx context.Context, resourceType ResourceType, resourceID uuid.UUID) (*Attestation, error)
	GetByTimeRange(ctx context.Context, start, end time.Time) ([]Attestation, error)
	RequireAttestation(ctx context.Context, req CreateAttestationRequest) (*Attestation, error)
}

// Ensure Service implements ServiceInterface
var _ ServiceInterface = (*Service)(nil)

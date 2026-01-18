// Package external provides external verification services including report hash management.
package external

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ReportHash represents a stored hash of a PDF report for integrity verification.
// Implements: Requirements 4.3, 4.4
type ReportHash struct {
	ID           uuid.UUID `json:"id"`
	InspectionID uuid.UUID `json:"inspection_id"`
	ReportHash   string    `json:"report_hash"`
	ReportURL    string    `json:"report_url,omitempty"`
	GeneratedAt  time.Time `json:"generated_at"`
	GeneratedBy  uuid.UUID `json:"generated_by"`
}

// ReportVerification contains the result of verifying a report hash.
type ReportVerification struct {
	ReportHash   string    `json:"report_hash"`
	IsValid      bool      `json:"is_valid"`
	GeneratedAt  time.Time `json:"generated_at,omitempty"`
	InspectionID uuid.UUID `json:"inspection_id,omitempty"`
	Message      string    `json:"message"`
}

// HashService provides report hash management operations.
type HashService struct {
	db *sql.DB
}

// NewHashService creates a new hash service.
func NewHashService(db *sql.DB) *HashService {
	return &HashService{db: db}
}

// GenerateHash computes a SHA-256 hash of the given content.
// Implements: Requirement 4.3 (compute SHA-256 hash of PDF reports)
func GenerateHash(content []byte) string {
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:])
}

// StoreHash stores a report hash in the database.
// Implements: Requirement 4.3 (store hash for later verification)
func (s *HashService) StoreHash(ctx context.Context, inspectionID, generatedBy uuid.UUID, content []byte, reportURL string) (*ReportHash, error) {
	hashValue := GenerateHash(content)

	reportHash := &ReportHash{
		ID:           uuid.New(),
		InspectionID: inspectionID,
		ReportHash:   hashValue,
		ReportURL:    reportURL,
		GeneratedAt:  time.Now(),
		GeneratedBy:  generatedBy,
	}

	query := `
		INSERT INTO report_hashes (id, inspection_id, report_hash, report_url, generated_at, generated_by)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := s.db.ExecContext(ctx, query,
		reportHash.ID,
		reportHash.InspectionID,
		reportHash.ReportHash,
		reportHash.ReportURL,
		reportHash.GeneratedAt,
		reportHash.GeneratedBy,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to store report hash: %w", err)
	}

	return reportHash, nil
}

// VerifyHash verifies a report hash against stored hashes.
// Implements: Requirement 4.4 (public endpoint to validate report hash)
func (s *HashService) VerifyHash(ctx context.Context, hashValue string) (*ReportVerification, error) {
	query := `
		SELECT id, inspection_id, report_hash, report_url, generated_at, generated_by
		FROM report_hashes
		WHERE report_hash = $1
	`

	var rh ReportHash
	var reportURL sql.NullString

	err := s.db.QueryRowContext(ctx, query, hashValue).Scan(
		&rh.ID,
		&rh.InspectionID,
		&rh.ReportHash,
		&reportURL,
		&rh.GeneratedAt,
		&rh.GeneratedBy,
	)

	if err == sql.ErrNoRows {
		return &ReportVerification{
			ReportHash: hashValue,
			IsValid:    false,
			Message:    "hash not found in system",
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to verify hash: %w", err)
	}

	if reportURL.Valid {
		rh.ReportURL = reportURL.String
	}

	return &ReportVerification{
		ReportHash:   hashValue,
		IsValid:      true,
		GeneratedAt:  rh.GeneratedAt,
		InspectionID: rh.InspectionID,
		Message:      "hash verified successfully",
	}, nil
}


// VerifyContent verifies that content matches a stored hash.
func (s *HashService) VerifyContent(ctx context.Context, content []byte) (*ReportVerification, error) {
	hashValue := GenerateHash(content)
	return s.VerifyHash(ctx, hashValue)
}

// GetByInspection retrieves all report hashes for an inspection.
func (s *HashService) GetByInspection(ctx context.Context, inspectionID uuid.UUID) ([]ReportHash, error) {
	query := `
		SELECT id, inspection_id, report_hash, report_url, generated_at, generated_by
		FROM report_hashes
		WHERE inspection_id = $1
		ORDER BY generated_at DESC
	`

	rows, err := s.db.QueryContext(ctx, query, inspectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query report hashes: %w", err)
	}
	defer rows.Close()

	var hashes []ReportHash
	for rows.Next() {
		var rh ReportHash
		var reportURL sql.NullString

		err := rows.Scan(
			&rh.ID,
			&rh.InspectionID,
			&rh.ReportHash,
			&reportURL,
			&rh.GeneratedAt,
			&rh.GeneratedBy,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan report hash: %w", err)
		}

		if reportURL.Valid {
			rh.ReportURL = reportURL.String
		}

		hashes = append(hashes, rh)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating report hashes: %w", err)
	}

	return hashes, nil
}

// GetByID retrieves a report hash by its ID.
func (s *HashService) GetByID(ctx context.Context, id uuid.UUID) (*ReportHash, error) {
	query := `
		SELECT id, inspection_id, report_hash, report_url, generated_at, generated_by
		FROM report_hashes
		WHERE id = $1
	`

	var rh ReportHash
	var reportURL sql.NullString

	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&rh.ID,
		&rh.InspectionID,
		&rh.ReportHash,
		&reportURL,
		&rh.GeneratedAt,
		&rh.GeneratedBy,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get report hash: %w", err)
	}

	if reportURL.Valid {
		rh.ReportURL = reportURL.String
	}

	return &rh, nil
}

// GetLatestByInspection retrieves the most recent report hash for an inspection.
func (s *HashService) GetLatestByInspection(ctx context.Context, inspectionID uuid.UUID) (*ReportHash, error) {
	query := `
		SELECT id, inspection_id, report_hash, report_url, generated_at, generated_by
		FROM report_hashes
		WHERE inspection_id = $1
		ORDER BY generated_at DESC
		LIMIT 1
	`

	var rh ReportHash
	var reportURL sql.NullString

	err := s.db.QueryRowContext(ctx, query, inspectionID).Scan(
		&rh.ID,
		&rh.InspectionID,
		&rh.ReportHash,
		&reportURL,
		&rh.GeneratedAt,
		&rh.GeneratedBy,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get latest report hash: %w", err)
	}

	if reportURL.Valid {
		rh.ReportURL = reportURL.String
	}

	return &rh, nil
}

// HashServiceInterface defines the interface for hash service operations.
// This allows for mocking in tests.
type HashServiceInterface interface {
	StoreHash(ctx context.Context, inspectionID, generatedBy uuid.UUID, content []byte, reportURL string) (*ReportHash, error)
	VerifyHash(ctx context.Context, hashValue string) (*ReportVerification, error)
	VerifyContent(ctx context.Context, content []byte) (*ReportVerification, error)
	GetByInspection(ctx context.Context, inspectionID uuid.UUID) ([]ReportHash, error)
	GetByID(ctx context.Context, id uuid.UUID) (*ReportHash, error)
	GetLatestByInspection(ctx context.Context, inspectionID uuid.UUID) (*ReportHash, error)
}

// Ensure HashService implements HashServiceInterface
var _ HashServiceInterface = (*HashService)(nil)

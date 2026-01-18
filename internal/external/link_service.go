// Package external provides external verification link management.
package external

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ExternalLink represents a time-limited, read-only shareable link.
// Implements: Requirements 4.1, 4.2, 4.6
type ExternalLink struct {
	ID           uuid.UUID `json:"id"`
	Token        string    `json:"token"`
	InspectionID uuid.UUID `json:"inspection_id"`
	CreatedBy    uuid.UUID `json:"created_by"`
	ExpiresAt    time.Time `json:"expires_at"`
	IsRevoked    bool      `json:"is_revoked"`
	AccessCount  int       `json:"access_count"`
	CreatedAt    time.Time `json:"created_at"`
}

// ExternalAccessLog records each access to an external link.
// Implements: Requirement 4.5
type ExternalAccessLog struct {
	ID         uuid.UUID `json:"id"`
	LinkID     uuid.UUID `json:"link_id"`
	IPAddress  string    `json:"ip_address"`
	UserAgent  string    `json:"user_agent"`
	AccessedAt time.Time `json:"accessed_at"`
}

// GenerateLinkRequest contains parameters for generating a new external link.
type GenerateLinkRequest struct {
	InspectionID uuid.UUID
	CreatedBy    uuid.UUID
	ExpiresIn    time.Duration // Duration until expiration
}

// LinkValidationResult contains the result of validating an external link.
type LinkValidationResult struct {
	Valid        bool
	Link         *ExternalLink
	ErrorMessage string
}

// LinkService provides external link management operations.
type LinkService struct {
	db *sql.DB
}

// NewLinkService creates a new external link service.
func NewLinkService(db *sql.DB) *LinkService {
	return &LinkService{db: db}
}

// generateSecureToken generates a cryptographically secure random token.
func generateSecureToken() (string, error) {
	bytes := make([]byte, 32) // 256 bits
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate secure token: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

// GenerateLink creates a new external link with a secure token and expiration.
// Implements: Requirement 4.1 (generate read-only, time-limited shareable links)
func (s *LinkService) GenerateLink(ctx context.Context, req GenerateLinkRequest) (*ExternalLink, error) {
	// Generate secure token
	token, err := generateSecureToken()
	if err != nil {
		return nil, err
	}

	// Calculate expiration time
	expiresAt := time.Now().Add(req.ExpiresIn)

	link := &ExternalLink{
		ID:           uuid.New(),
		Token:        token,
		InspectionID: req.InspectionID,
		CreatedBy:    req.CreatedBy,
		ExpiresAt:    expiresAt,
		IsRevoked:    false,
		AccessCount:  0,
		CreatedAt:    time.Now(),
	}

	// Insert into database
	query := `
		INSERT INTO external_links (
			id, token, inspection_id, created_by, expires_at, is_revoked, access_count, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	_, err = s.db.ExecContext(ctx, query,
		link.ID,
		link.Token,
		link.InspectionID,
		link.CreatedBy,
		link.ExpiresAt,
		link.IsRevoked,
		link.AccessCount,
		link.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert external link: %w", err)
	}

	return link, nil
}


// ValidateLink validates an external link for access.
// Returns validation result indicating if access is allowed.
// Implements: Requirements 4.1, 4.6 (time-limited, revocable)
func (s *LinkService) ValidateLink(ctx context.Context, token string) (*LinkValidationResult, error) {
	link, err := s.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	if link == nil {
		return &LinkValidationResult{
			Valid:        false,
			ErrorMessage: "link not found",
		}, nil
	}

	// Check if revoked
	if link.IsRevoked {
		return &LinkValidationResult{
			Valid:        false,
			Link:         link,
			ErrorMessage: "link has been revoked",
		}, nil
	}

	// Check if expired
	if time.Now().After(link.ExpiresAt) {
		return &LinkValidationResult{
			Valid:        false,
			Link:         link,
			ErrorMessage: fmt.Sprintf("link expired at %s", link.ExpiresAt.Format(time.RFC3339)),
		}, nil
	}

	return &LinkValidationResult{
		Valid: true,
		Link:  link,
	}, nil
}

// GetByToken retrieves an external link by its token.
func (s *LinkService) GetByToken(ctx context.Context, token string) (*ExternalLink, error) {
	query := `
		SELECT id, token, inspection_id, created_by, expires_at, is_revoked, access_count, created_at
		FROM external_links
		WHERE token = $1
	`

	var link ExternalLink
	err := s.db.QueryRowContext(ctx, query, token).Scan(
		&link.ID,
		&link.Token,
		&link.InspectionID,
		&link.CreatedBy,
		&link.ExpiresAt,
		&link.IsRevoked,
		&link.AccessCount,
		&link.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get external link: %w", err)
	}

	return &link, nil
}

// GetByID retrieves an external link by its ID.
func (s *LinkService) GetByID(ctx context.Context, id uuid.UUID) (*ExternalLink, error) {
	query := `
		SELECT id, token, inspection_id, created_by, expires_at, is_revoked, access_count, created_at
		FROM external_links
		WHERE id = $1
	`

	var link ExternalLink
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&link.ID,
		&link.Token,
		&link.InspectionID,
		&link.CreatedBy,
		&link.ExpiresAt,
		&link.IsRevoked,
		&link.AccessCount,
		&link.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get external link: %w", err)
	}

	return &link, nil
}

// RevokeLink immediately invalidates an external link.
// Implements: Requirement 4.6 (immediate revocation)
func (s *LinkService) RevokeLink(ctx context.Context, token string) error {
	query := `
		UPDATE external_links
		SET is_revoked = true
		WHERE token = $1
	`

	result, err := s.db.ExecContext(ctx, query, token)
	if err != nil {
		return fmt.Errorf("failed to revoke link: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("link not found")
	}

	return nil
}

// RevokeLinkByID immediately invalidates an external link by ID.
func (s *LinkService) RevokeLinkByID(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE external_links
		SET is_revoked = true
		WHERE id = $1
	`

	result, err := s.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to revoke link: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("link not found")
	}

	return nil
}


// LogAccess logs an access event for an external link.
// Implements: Requirement 4.5 (log access events with timestamp, IP, link identifier)
func (s *LinkService) LogAccess(ctx context.Context, linkID uuid.UUID, ipAddress, userAgent string) (*ExternalAccessLog, error) {
	log := &ExternalAccessLog{
		ID:         uuid.New(),
		LinkID:     linkID,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		AccessedAt: time.Now(),
	}

	query := `
		INSERT INTO external_access_logs (id, link_id, ip_address, user_agent, accessed_at)
		VALUES ($1, $2, $3, $4, $5)
	`

	_, err := s.db.ExecContext(ctx, query,
		log.ID,
		log.LinkID,
		log.IPAddress,
		log.UserAgent,
		log.AccessedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to log access: %w", err)
	}

	// Note: access_count is incremented by database trigger

	return log, nil
}

// GetAccessLogs retrieves all access logs for a link.
func (s *LinkService) GetAccessLogs(ctx context.Context, linkID uuid.UUID) ([]ExternalAccessLog, error) {
	query := `
		SELECT id, link_id, ip_address, user_agent, accessed_at
		FROM external_access_logs
		WHERE link_id = $1
		ORDER BY accessed_at DESC
	`

	rows, err := s.db.QueryContext(ctx, query, linkID)
	if err != nil {
		return nil, fmt.Errorf("failed to query access logs: %w", err)
	}
	defer rows.Close()

	var logs []ExternalAccessLog
	for rows.Next() {
		var log ExternalAccessLog
		var userAgent sql.NullString

		err := rows.Scan(
			&log.ID,
			&log.LinkID,
			&log.IPAddress,
			&userAgent,
			&log.AccessedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan access log: %w", err)
		}

		if userAgent.Valid {
			log.UserAgent = userAgent.String
		}

		logs = append(logs, log)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating access logs: %w", err)
	}

	return logs, nil
}

// GetLinksByInspection retrieves all external links for an inspection.
func (s *LinkService) GetLinksByInspection(ctx context.Context, inspectionID uuid.UUID) ([]ExternalLink, error) {
	query := `
		SELECT id, token, inspection_id, created_by, expires_at, is_revoked, access_count, created_at
		FROM external_links
		WHERE inspection_id = $1
		ORDER BY created_at DESC
	`

	rows, err := s.db.QueryContext(ctx, query, inspectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query external links: %w", err)
	}
	defer rows.Close()

	var links []ExternalLink
	for rows.Next() {
		var link ExternalLink
		err := rows.Scan(
			&link.ID,
			&link.Token,
			&link.InspectionID,
			&link.CreatedBy,
			&link.ExpiresAt,
			&link.IsRevoked,
			&link.AccessCount,
			&link.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan external link: %w", err)
		}
		links = append(links, link)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating external links: %w", err)
	}

	return links, nil
}

// GetActiveLinks retrieves all active (not expired, not revoked) links for an inspection.
func (s *LinkService) GetActiveLinks(ctx context.Context, inspectionID uuid.UUID) ([]ExternalLink, error) {
	query := `
		SELECT id, token, inspection_id, created_by, expires_at, is_revoked, access_count, created_at
		FROM external_links
		WHERE inspection_id = $1 AND is_revoked = false AND expires_at > NOW()
		ORDER BY created_at DESC
	`

	rows, err := s.db.QueryContext(ctx, query, inspectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query active links: %w", err)
	}
	defer rows.Close()

	var links []ExternalLink
	for rows.Next() {
		var link ExternalLink
		err := rows.Scan(
			&link.ID,
			&link.Token,
			&link.InspectionID,
			&link.CreatedBy,
			&link.ExpiresAt,
			&link.IsRevoked,
			&link.AccessCount,
			&link.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan external link: %w", err)
		}
		links = append(links, link)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating active links: %w", err)
	}

	return links, nil
}

// LinkServiceInterface defines the interface for external link service operations.
// This allows for mocking in tests.
type LinkServiceInterface interface {
	GenerateLink(ctx context.Context, req GenerateLinkRequest) (*ExternalLink, error)
	ValidateLink(ctx context.Context, token string) (*LinkValidationResult, error)
	GetByToken(ctx context.Context, token string) (*ExternalLink, error)
	GetByID(ctx context.Context, id uuid.UUID) (*ExternalLink, error)
	RevokeLink(ctx context.Context, token string) error
	RevokeLinkByID(ctx context.Context, id uuid.UUID) error
	LogAccess(ctx context.Context, linkID uuid.UUID, ipAddress, userAgent string) (*ExternalAccessLog, error)
	GetAccessLogs(ctx context.Context, linkID uuid.UUID) ([]ExternalAccessLog, error)
	GetLinksByInspection(ctx context.Context, inspectionID uuid.UUID) ([]ExternalLink, error)
	GetActiveLinks(ctx context.Context, inspectionID uuid.UUID) ([]ExternalLink, error)
}

// Ensure LinkService implements LinkServiceInterface
var _ LinkServiceInterface = (*LinkService)(nil)

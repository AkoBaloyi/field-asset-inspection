// Package policy provides policy enforcement for the field asset inspection system.
package policy

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// PolicyViolationType represents the type of policy violation.
type PolicyViolationType string

const (
	ViolationTooFast          PolicyViolationType = "INSPECTION_TOO_FAST"
	ViolationExcessiveRework  PolicyViolationType = "EXCESSIVE_REWORK"
	ViolationAbnormalApproval PolicyViolationType = "ABNORMAL_APPROVAL_PATTERN"
	ViolationSLAOverride      PolicyViolationType = "EXCESSIVE_SLA_OVERRIDE"
	ViolationSelfApproval     PolicyViolationType = "SELF_APPROVAL_ATTEMPT"
)

// PolicyOutcome represents the outcome of a policy violation.
type PolicyOutcome string

const (
	OutcomeHardBlock           PolicyOutcome = "HARD_BLOCK"
	OutcomeSoftWarning         PolicyOutcome = "SOFT_WARNING"
	OutcomeForcedJustification PolicyOutcome = "FORCED_JUSTIFICATION"
	OutcomeAutoEscalation      PolicyOutcome = "AUTO_ESCALATION"
)

// PolicyConfig holds configurable thresholds for policy enforcement.
// Implements: Requirements 5.1, 5.2, 5.3, 5.4
type PolicyConfig struct {
	ID                           uuid.UUID `json:"id"`
	TenantID                     *uuid.UUID `json:"tenant_id,omitempty"`
	MinInspectionDurationMinutes int       `json:"min_inspection_duration_minutes"`
	MaxReworkCountThreshold      int       `json:"max_rework_count_threshold"`
	ApprovalDeviationThreshold   float64   `json:"approval_deviation_threshold"`
	SLAOverrideThreshold         int       `json:"sla_override_threshold"`
	EvidenceQualityThreshold     int       `json:"evidence_quality_threshold"`
	GPSToleranceMeters           float64   `json:"gps_tolerance_meters"`
	MinRequiredPhotos            int       `json:"min_required_photos"`
	IsActive                     bool      `json:"is_active"`
	CreatedAt                    time.Time `json:"created_at"`
	UpdatedAt                    time.Time `json:"updated_at"`
}

// PolicyViolation represents a detected policy violation.
// Implements: Requirements 5.5, 5.6
type PolicyViolation struct {
	ID            uuid.UUID              `json:"id"`
	ViolationType PolicyViolationType    `json:"violation_type"`
	ActorID       uuid.UUID              `json:"actor_id"`
	ResourceType  string                 `json:"resource_type"`
	ResourceID    uuid.UUID              `json:"resource_id"`
	Details       map[string]interface{} `json:"details"`
	Outcome       PolicyOutcome          `json:"outcome"`
	Justification string                 `json:"justification,omitempty"`
	CreatedAt     time.Time              `json:"created_at"`
}

// CheckResult represents the result of a policy check.
type CheckResult struct {
	Passed        bool                   `json:"passed"`
	ViolationType PolicyViolationType    `json:"violation_type,omitempty"`
	Outcome       PolicyOutcome          `json:"outcome,omitempty"`
	Message       string                 `json:"message,omitempty"`
	Details       map[string]interface{} `json:"details,omitempty"`
}

// InspectionDurationInput contains data for checking inspection duration.
type InspectionDurationInput struct {
	InspectionID uuid.UUID
	TechnicianID uuid.UUID
	StartTime    time.Time
	EndTime      time.Time
}

// ReworkCheckInput contains data for checking rework threshold.
type ReworkCheckInput struct {
	TechnicianID uuid.UUID
	InspectionID uuid.UUID
	ReworkCount  int
}

// ApprovalPatternInput contains data for checking approval patterns.
type ApprovalPatternInput struct {
	ReviewerID       uuid.UUID
	ApprovalRate     float64 // Current approval rate (0-1)
	BaselineRate     float64 // Expected baseline rate (0-1)
	ReviewCount      int     // Number of reviews in period
}

// SLAOverrideInput contains data for checking SLA override threshold.
type SLAOverrideInput struct {
	UserID        uuid.UUID
	OverrideCount int
	PeriodDays    int
}


// PolicyEngine provides policy enforcement operations.
type PolicyEngine struct {
	db *sql.DB
}

// NewPolicyEngine creates a new policy engine.
func NewPolicyEngine(db *sql.DB) *PolicyEngine {
	return &PolicyEngine{db: db}
}

// GetConfig retrieves the active policy configuration.
// If tenantID is provided, returns tenant-specific config; otherwise returns global config.
func (e *PolicyEngine) GetConfig(ctx context.Context, tenantID *uuid.UUID) (*PolicyConfig, error) {
	var query string
	var args []interface{}

	if tenantID != nil {
		query = `
			SELECT id, tenant_id, min_inspection_duration_minutes, max_rework_count_threshold,
				   approval_deviation_threshold, sla_override_threshold, evidence_quality_threshold,
				   gps_tolerance_meters, min_required_photos, is_active, created_at, updated_at
			FROM policy_config
			WHERE tenant_id = $1 AND is_active = true
			ORDER BY created_at DESC
			LIMIT 1
		`
		args = []interface{}{tenantID}
	} else {
		query = `
			SELECT id, tenant_id, min_inspection_duration_minutes, max_rework_count_threshold,
				   approval_deviation_threshold, sla_override_threshold, evidence_quality_threshold,
				   gps_tolerance_meters, min_required_photos, is_active, created_at, updated_at
			FROM policy_config
			WHERE tenant_id IS NULL AND is_active = true
			ORDER BY created_at DESC
			LIMIT 1
		`
	}

	var config PolicyConfig
	var tid sql.NullString

	err := e.db.QueryRowContext(ctx, query, args...).Scan(
		&config.ID,
		&tid,
		&config.MinInspectionDurationMinutes,
		&config.MaxReworkCountThreshold,
		&config.ApprovalDeviationThreshold,
		&config.SLAOverrideThreshold,
		&config.EvidenceQualityThreshold,
		&config.GPSToleranceMeters,
		&config.MinRequiredPhotos,
		&config.IsActive,
		&config.CreatedAt,
		&config.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get policy config: %w", err)
	}

	if tid.Valid {
		parsedID, _ := uuid.Parse(tid.String)
		config.TenantID = &parsedID
	}

	return &config, nil
}

// CheckInspectionDuration checks if an inspection was completed too quickly.
// Implements: Requirement 5.1 (flag inspections completed faster than minimum duration)
func (e *PolicyEngine) CheckInspectionDuration(ctx context.Context, input InspectionDurationInput, config *PolicyConfig) *CheckResult {
	duration := input.EndTime.Sub(input.StartTime)
	minDuration := time.Duration(config.MinInspectionDurationMinutes) * time.Minute

	if duration < minDuration {
		return &CheckResult{
			Passed:        false,
			ViolationType: ViolationTooFast,
			Outcome:       OutcomeForcedJustification,
			Message:       fmt.Sprintf("inspection completed in %v, minimum required is %v", duration.Round(time.Second), minDuration),
			Details: map[string]interface{}{
				"actual_duration_seconds":   duration.Seconds(),
				"minimum_duration_seconds":  minDuration.Seconds(),
				"inspection_id":             input.InspectionID,
				"technician_id":             input.TechnicianID,
			},
		}
	}

	return &CheckResult{
		Passed:  true,
		Message: "inspection duration is acceptable",
	}
}

// CheckReworkThreshold checks if a technician has exceeded the rework threshold.
// Implements: Requirement 5.2 (alert when technician exceeds rework threshold)
func (e *PolicyEngine) CheckReworkThreshold(ctx context.Context, input ReworkCheckInput, config *PolicyConfig) *CheckResult {
	if input.ReworkCount > config.MaxReworkCountThreshold {
		return &CheckResult{
			Passed:        false,
			ViolationType: ViolationExcessiveRework,
			Outcome:       OutcomeAutoEscalation,
			Message:       fmt.Sprintf("rework count %d exceeds threshold %d", input.ReworkCount, config.MaxReworkCountThreshold),
			Details: map[string]interface{}{
				"rework_count":   input.ReworkCount,
				"threshold":      config.MaxReworkCountThreshold,
				"technician_id":  input.TechnicianID,
				"inspection_id":  input.InspectionID,
			},
		}
	}

	return &CheckResult{
		Passed:  true,
		Message: "rework count is within threshold",
	}
}

// CheckApprovalPattern checks for abnormal approval patterns.
// Implements: Requirement 5.3 (detect abnormal approval patterns)
func (e *PolicyEngine) CheckApprovalPattern(ctx context.Context, input ApprovalPatternInput, config *PolicyConfig) *CheckResult {
	// Calculate deviation from baseline
	deviation := input.ApprovalRate - input.BaselineRate
	if deviation < 0 {
		deviation = -deviation
	}

	if deviation > config.ApprovalDeviationThreshold && input.ReviewCount >= 10 {
		return &CheckResult{
			Passed:        false,
			ViolationType: ViolationAbnormalApproval,
			Outcome:       OutcomeSoftWarning,
			Message:       fmt.Sprintf("approval rate %.1f%% deviates %.1f%% from baseline %.1f%%", input.ApprovalRate*100, deviation*100, input.BaselineRate*100),
			Details: map[string]interface{}{
				"approval_rate":   input.ApprovalRate,
				"baseline_rate":   input.BaselineRate,
				"deviation":       deviation,
				"threshold":       config.ApprovalDeviationThreshold,
				"reviewer_id":     input.ReviewerID,
				"review_count":    input.ReviewCount,
			},
		}
	}

	return &CheckResult{
		Passed:  true,
		Message: "approval pattern is within normal range",
	}
}

// CheckSLAOverride checks for excessive SLA overrides.
// Implements: Requirement 5.4 (detect excessive SLA overrides)
func (e *PolicyEngine) CheckSLAOverride(ctx context.Context, input SLAOverrideInput, config *PolicyConfig) *CheckResult {
	if input.OverrideCount > config.SLAOverrideThreshold {
		return &CheckResult{
			Passed:        false,
			ViolationType: ViolationSLAOverride,
			Outcome:       OutcomeForcedJustification,
			Message:       fmt.Sprintf("SLA override count %d exceeds threshold %d in %d days", input.OverrideCount, config.SLAOverrideThreshold, input.PeriodDays),
			Details: map[string]interface{}{
				"override_count": input.OverrideCount,
				"threshold":      config.SLAOverrideThreshold,
				"period_days":    input.PeriodDays,
				"user_id":        input.UserID,
			},
		}
	}

	return &CheckResult{
		Passed:  true,
		Message: "SLA override count is within threshold",
	}
}


// ExecuteOutcome records a policy violation and executes the appropriate outcome.
// Implements: Requirements 5.5, 5.6 (execute outcomes and log violations)
func (e *PolicyEngine) ExecuteOutcome(ctx context.Context, result *CheckResult, actorID uuid.UUID, resourceType string, resourceID uuid.UUID, justification string) (*PolicyViolation, error) {
	if result.Passed {
		return nil, nil
	}

	violation := &PolicyViolation{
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

	// Serialize details to JSON
	detailsJSON, err := json.Marshal(violation.Details)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal violation details: %w", err)
	}

	query := `
		INSERT INTO policy_violations (
			id, violation_type, actor_id, resource_type, resource_id, details, outcome, justification, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err = e.db.ExecContext(ctx, query,
		violation.ID,
		violation.ViolationType,
		violation.ActorID,
		violation.ResourceType,
		violation.ResourceID,
		detailsJSON,
		violation.Outcome,
		sql.NullString{String: violation.Justification, Valid: violation.Justification != ""},
		violation.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert policy violation: %w", err)
	}

	return violation, nil
}

// GetViolationsByActor retrieves all policy violations for a specific actor.
func (e *PolicyEngine) GetViolationsByActor(ctx context.Context, actorID uuid.UUID) ([]PolicyViolation, error) {
	query := `
		SELECT id, violation_type, actor_id, resource_type, resource_id, details, outcome, justification, created_at
		FROM policy_violations
		WHERE actor_id = $1
		ORDER BY created_at DESC
	`

	return e.queryViolations(ctx, query, actorID)
}

// GetViolationsByResource retrieves all policy violations for a specific resource.
func (e *PolicyEngine) GetViolationsByResource(ctx context.Context, resourceType string, resourceID uuid.UUID) ([]PolicyViolation, error) {
	query := `
		SELECT id, violation_type, actor_id, resource_type, resource_id, details, outcome, justification, created_at
		FROM policy_violations
		WHERE resource_type = $1 AND resource_id = $2
		ORDER BY created_at DESC
	`

	return e.queryViolations(ctx, query, resourceType, resourceID)
}

// GetViolationsByType retrieves all policy violations of a specific type.
func (e *PolicyEngine) GetViolationsByType(ctx context.Context, violationType PolicyViolationType) ([]PolicyViolation, error) {
	query := `
		SELECT id, violation_type, actor_id, resource_type, resource_id, details, outcome, justification, created_at
		FROM policy_violations
		WHERE violation_type = $1
		ORDER BY created_at DESC
	`

	return e.queryViolations(ctx, query, violationType)
}

// GetRecentViolations retrieves recent policy violations within a time period.
func (e *PolicyEngine) GetRecentViolations(ctx context.Context, since time.Time, limit int) ([]PolicyViolation, error) {
	query := `
		SELECT id, violation_type, actor_id, resource_type, resource_id, details, outcome, justification, created_at
		FROM policy_violations
		WHERE created_at >= $1
		ORDER BY created_at DESC
		LIMIT $2
	`

	return e.queryViolations(ctx, query, since, limit)
}

// queryViolations is a helper function to query and scan policy violations.
func (e *PolicyEngine) queryViolations(ctx context.Context, query string, args ...interface{}) ([]PolicyViolation, error) {
	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query policy violations: %w", err)
	}
	defer rows.Close()

	var violations []PolicyViolation
	for rows.Next() {
		var v PolicyViolation
		var detailsJSON []byte
		var justification sql.NullString

		err := rows.Scan(
			&v.ID,
			&v.ViolationType,
			&v.ActorID,
			&v.ResourceType,
			&v.ResourceID,
			&detailsJSON,
			&v.Outcome,
			&justification,
			&v.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan policy violation: %w", err)
		}

		if err := json.Unmarshal(detailsJSON, &v.Details); err != nil {
			v.Details = make(map[string]interface{})
		}

		if justification.Valid {
			v.Justification = justification.String
		}

		violations = append(violations, v)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating policy violations: %w", err)
	}

	return violations, nil
}

// UpdateConfig updates the policy configuration.
func (e *PolicyEngine) UpdateConfig(ctx context.Context, config *PolicyConfig) error {
	query := `
		UPDATE policy_config
		SET min_inspection_duration_minutes = $1,
			max_rework_count_threshold = $2,
			approval_deviation_threshold = $3,
			sla_override_threshold = $4,
			evidence_quality_threshold = $5,
			gps_tolerance_meters = $6,
			min_required_photos = $7,
			updated_at = NOW()
		WHERE id = $8
	`

	result, err := e.db.ExecContext(ctx, query,
		config.MinInspectionDurationMinutes,
		config.MaxReworkCountThreshold,
		config.ApprovalDeviationThreshold,
		config.SLAOverrideThreshold,
		config.EvidenceQualityThreshold,
		config.GPSToleranceMeters,
		config.MinRequiredPhotos,
		config.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update policy config: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("policy config not found")
	}

	return nil
}

// AddJustification adds a justification to an existing policy violation.
func (e *PolicyEngine) AddJustification(ctx context.Context, violationID uuid.UUID, justification string) error {
	query := `
		UPDATE policy_violations
		SET justification = $1
		WHERE id = $2
	`

	result, err := e.db.ExecContext(ctx, query, justification, violationID)
	if err != nil {
		return fmt.Errorf("failed to add justification: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("policy violation not found")
	}

	return nil
}

// GetViolationByID retrieves a policy violation by its ID.
func (e *PolicyEngine) GetViolationByID(ctx context.Context, id uuid.UUID) (*PolicyViolation, error) {
	query := `
		SELECT id, violation_type, actor_id, resource_type, resource_id, details, outcome, justification, created_at
		FROM policy_violations
		WHERE id = $1
	`

	var v PolicyViolation
	var detailsJSON []byte
	var justification sql.NullString

	err := e.db.QueryRowContext(ctx, query, id).Scan(
		&v.ID,
		&v.ViolationType,
		&v.ActorID,
		&v.ResourceType,
		&v.ResourceID,
		&detailsJSON,
		&v.Outcome,
		&justification,
		&v.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get policy violation: %w", err)
	}

	if err := json.Unmarshal(detailsJSON, &v.Details); err != nil {
		v.Details = make(map[string]interface{})
	}

	if justification.Valid {
		v.Justification = justification.String
	}

	return &v, nil
}

// PolicyEngineInterface defines the interface for policy engine operations.
type PolicyEngineInterface interface {
	GetConfig(ctx context.Context, tenantID *uuid.UUID) (*PolicyConfig, error)
	CheckInspectionDuration(ctx context.Context, input InspectionDurationInput, config *PolicyConfig) *CheckResult
	CheckReworkThreshold(ctx context.Context, input ReworkCheckInput, config *PolicyConfig) *CheckResult
	CheckApprovalPattern(ctx context.Context, input ApprovalPatternInput, config *PolicyConfig) *CheckResult
	CheckSLAOverride(ctx context.Context, input SLAOverrideInput, config *PolicyConfig) *CheckResult
	ExecuteOutcome(ctx context.Context, result *CheckResult, actorID uuid.UUID, resourceType string, resourceID uuid.UUID, justification string) (*PolicyViolation, error)
	GetViolationsByActor(ctx context.Context, actorID uuid.UUID) ([]PolicyViolation, error)
	GetViolationsByResource(ctx context.Context, resourceType string, resourceID uuid.UUID) ([]PolicyViolation, error)
	GetViolationsByType(ctx context.Context, violationType PolicyViolationType) ([]PolicyViolation, error)
	GetRecentViolations(ctx context.Context, since time.Time, limit int) ([]PolicyViolation, error)
	UpdateConfig(ctx context.Context, config *PolicyConfig) error
	AddJustification(ctx context.Context, violationID uuid.UUID, justification string) error
	GetViolationByID(ctx context.Context, id uuid.UUID) (*PolicyViolation, error)
}

// Ensure PolicyEngine implements PolicyEngineInterface
var _ PolicyEngineInterface = (*PolicyEngine)(nil)

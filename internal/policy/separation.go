// Package policy provides policy enforcement including separation of duties.
package policy

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
)

// SeparationService provides separation of duties enforcement.
// Implements: Requirements 6.1, 6.2, 6.3
type SeparationService struct {
	db *sql.DB
}

// NewSeparationService creates a new separation service.
func NewSeparationService(db *sql.DB) *SeparationService {
	return &SeparationService{db: db}
}

// SelfApprovalCheckInput contains data for checking self-approval.
type SelfApprovalCheckInput struct {
	ApproverID   uuid.UUID
	InspectionID uuid.UUID
	SubmitterID  uuid.UUID
}

// SelfClosureCheckInput contains data for checking self-closure.
type SelfClosureCheckInput struct {
	CloserID  uuid.UUID
	TicketID  uuid.UUID
	CreatorID uuid.UUID
}

// RoleConflictCheckInput contains data for checking role conflicts.
type RoleConflictCheckInput struct {
	ApproverID   uuid.UUID
	InspectionID uuid.UUID
	TicketID     uuid.UUID
}

// PriorWork represents prior work done by a user on a ticket.
type PriorWork struct {
	UserID       uuid.UUID `json:"user_id"`
	Role         string    `json:"role"`
	ActionType   string    `json:"action_type"`
	ResourceType string    `json:"resource_type"`
	ResourceID   uuid.UUID `json:"resource_id"`
}

// CheckSelfApproval checks if a user is attempting to approve their own work.
// Implements: Requirement 6.1 (prevent approving own work)
func (s *SeparationService) CheckSelfApproval(ctx context.Context, input SelfApprovalCheckInput) *CheckResult {
	if input.ApproverID == input.SubmitterID {
		return &CheckResult{
			Passed:        false,
			ViolationType: ViolationSelfApproval,
			Outcome:       OutcomeHardBlock,
			Message:       "cannot approve own work",
			Details: map[string]interface{}{
				"approver_id":   input.ApproverID,
				"submitter_id":  input.SubmitterID,
				"inspection_id": input.InspectionID,
			},
		}
	}

	return &CheckResult{
		Passed:  true,
		Message: "approver is different from submitter",
	}
}

// CheckSelfClosure checks if a user is attempting to close their own ticket.
// Implements: Requirement 6.2 (prevent closing own tickets)
func (s *SeparationService) CheckSelfClosure(ctx context.Context, input SelfClosureCheckInput) *CheckResult {
	if input.CloserID == input.CreatorID {
		return &CheckResult{
			Passed:        false,
			ViolationType: ViolationSelfApproval, // Reuse same violation type
			Outcome:       OutcomeHardBlock,
			Message:       "cannot close own ticket",
			Details: map[string]interface{}{
				"closer_id":  input.CloserID,
				"creator_id": input.CreatorID,
				"ticket_id":  input.TicketID,
			},
		}
	}

	return &CheckResult{
		Passed:  true,
		Message: "closer is different from creator",
	}
}

// CheckRoleConflict checks if a user has performed prior work on a ticket in a conflicting role.
// Implements: Requirement 6.3 (detect conflicting prior work)
func (s *SeparationService) CheckRoleConflict(ctx context.Context, input RoleConflictCheckInput) (*CheckResult, error) {
	// Query for prior work by this user on this ticket
	priorWork, err := s.getPriorWork(ctx, input.ApproverID, input.TicketID)
	if err != nil {
		return nil, err
	}

	// Check for conflicting roles
	conflictingRoles := map[string]bool{
		"TECHNICIAN": true, // Technician who did the work cannot approve
		"SUBMITTER":  true, // Person who submitted cannot approve
	}

	for _, work := range priorWork {
		if conflictingRoles[work.Role] {
			return &CheckResult{
				Passed:        false,
				ViolationType: ViolationSelfApproval,
				Outcome:       OutcomeHardBlock,
				Message:       fmt.Sprintf("user has conflicting prior work as %s", work.Role),
				Details: map[string]interface{}{
					"approver_id":     input.ApproverID,
					"inspection_id":   input.InspectionID,
					"ticket_id":       input.TicketID,
					"conflicting_role": work.Role,
					"prior_action":    work.ActionType,
				},
			}, nil
		}
	}

	return &CheckResult{
		Passed:  true,
		Message: "no conflicting prior work found",
	}, nil
}

// getPriorWork retrieves prior work done by a user on a ticket.
func (s *SeparationService) getPriorWork(ctx context.Context, userID, ticketID uuid.UUID) ([]PriorWork, error) {
	if s.db == nil {
		return nil, nil
	}

	// Query attestations for prior work
	query := `
		SELECT actor_id, actor_role, action_type, resource_type, resource_id
		FROM attestations
		WHERE actor_id = $1 AND (
			(resource_type = 'ticket' AND resource_id = $2) OR
			resource_id IN (
				SELECT id FROM inspections WHERE ticket_id = $2
			)
		)
	`

	rows, err := s.db.QueryContext(ctx, query, userID, ticketID)
	if err != nil {
		return nil, fmt.Errorf("failed to query prior work: %w", err)
	}
	defer rows.Close()

	var priorWork []PriorWork
	for rows.Next() {
		var pw PriorWork
		err := rows.Scan(
			&pw.UserID,
			&pw.Role,
			&pw.ActionType,
			&pw.ResourceType,
			&pw.ResourceID,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan prior work: %w", err)
		}
		priorWork = append(priorWork, pw)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating prior work: %w", err)
	}

	return priorWork, nil
}

// CheckSelfApprovalSimple is a simplified check that doesn't require database access.
// Useful for quick validation before more expensive checks.
func CheckSelfApprovalSimple(approverID, submitterID uuid.UUID) bool {
	return approverID != submitterID
}

// CheckSelfClosureSimple is a simplified check that doesn't require database access.
func CheckSelfClosureSimple(closerID, creatorID uuid.UUID) bool {
	return closerID != creatorID
}

// SeparationServiceInterface defines the interface for separation service operations.
type SeparationServiceInterface interface {
	CheckSelfApproval(ctx context.Context, input SelfApprovalCheckInput) *CheckResult
	CheckSelfClosure(ctx context.Context, input SelfClosureCheckInput) *CheckResult
	CheckRoleConflict(ctx context.Context, input RoleConflictCheckInput) (*CheckResult, error)
}

// Ensure SeparationService implements SeparationServiceInterface
var _ SeparationServiceInterface = (*SeparationService)(nil)

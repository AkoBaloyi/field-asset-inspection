package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// USER HANDLER - Admin user management
// ============================================================================

type UserHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
}

func NewUserHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger) *UserHandler {
	return &UserHandler{db: db, logger: logger, auditLogger: auditLogger}
}

// ============================================================================
// DTOs
// ============================================================================

type UserDTO struct {
	ID                  uuid.UUID  `json:"id"`
	Email               string     `json:"email"`
	Role                string     `json:"role"`
	IsActive            bool       `json:"is_active"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	LastLoginAt         *time.Time `json:"last_login_at,omitempty"`
	DeactivatedAt       *time.Time `json:"deactivated_at,omitempty"`
	DeactivatedByEmail  *string    `json:"deactivated_by_email,omitempty"`
	FailedLoginAttempts int        `json:"failed_login_attempts"`
	LockedUntil         *time.Time `json:"locked_until,omitempty"`
}

type CreateUserRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type UpdateUserRequest struct {
	Email    *string `json:"email,omitempty"`
	Role     *string `json:"role,omitempty"`
	IsActive *bool   `json:"is_active,omitempty"`
}

type UserListResponse struct {
	Users      []UserDTO `json:"users"`
	Total      int       `json:"total"`
	NextCursor *string   `json:"next_cursor,omitempty"`
}

type PasswordResetRequest struct {
	Email string `json:"email"`
}

type PasswordResetConfirm struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// ============================================================================
// LIST USERS - GET /v1/users
// ============================================================================

func (h *UserHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	query := r.URL.Query()
	
	// Filters
	roleFilter := query.Get("role")
	activeFilter := query.Get("active")
	limit := 50

	sqlQuery := `
		SELECT u.id, u.email, u.role, u.is_active, u.created_at, u.updated_at,
		       u.last_login_at, u.deactivated_at, d.email as deactivated_by_email,
		       u.failed_login_attempts, u.locked_until
		FROM users u
		LEFT JOIN users d ON u.deactivated_by = d.id
		WHERE 1=1
	`
	args := []interface{}{}
	argIdx := 1

	if roleFilter != "" {
		sqlQuery += fmt.Sprintf(" AND u.role = $%d", argIdx)
		args = append(args, strings.ToUpper(roleFilter))
		argIdx++
	}

	if activeFilter == "true" {
		sqlQuery += " AND u.is_active = true"
	} else if activeFilter == "false" {
		sqlQuery += " AND u.is_active = false"
	}

	sqlQuery += fmt.Sprintf(" ORDER BY u.created_at DESC LIMIT $%d", argIdx)
	args = append(args, limit+1) // Fetch one extra to detect if there's more

	rows, err := h.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		h.logger.Error("failed to query users", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	users := []UserDTO{}
	for rows.Next() {
		var u UserDTO
		var deactivatedByEmail sql.NullString
		err := rows.Scan(
			&u.ID, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
			&u.LastLoginAt, &u.DeactivatedAt, &deactivatedByEmail,
			&u.FailedLoginAttempts, &u.LockedUntil,
		)
		if err != nil {
			h.logger.Error("failed to scan user", "error", err)
			continue
		}
		if deactivatedByEmail.Valid {
			u.DeactivatedByEmail = &deactivatedByEmail.String
		}
		users = append(users, u)
	}

	// Check if there are more results
	var nextCursor *string
	if len(users) > limit {
		users = users[:limit]
		cursor := users[limit-1].CreatedAt.Format(time.RFC3339Nano)
		nextCursor = &cursor
	}

	h.respondJSON(w, http.StatusOK, UserListResponse{
		Users:      users,
		Total:      len(users),
		NextCursor: nextCursor,
	})
}

// ============================================================================
// GET USER - GET /v1/users/{id}
// ============================================================================

func (h *UserHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	idStr := r.PathValue("id")
	userID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	var u UserDTO
	var deactivatedByEmail sql.NullString
	err = h.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.role, u.is_active, u.created_at, u.updated_at,
		       u.last_login_at, u.deactivated_at, d.email as deactivated_by_email,
		       u.failed_login_attempts, u.locked_until
		FROM users u
		LEFT JOIN users d ON u.deactivated_by = d.id
		WHERE u.id = $1
	`, userID).Scan(
		&u.ID, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
		&u.LastLoginAt, &u.DeactivatedAt, &deactivatedByEmail,
		&u.FailedLoginAttempts, &u.LockedUntil,
	)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		h.logger.Error("failed to get user", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	if deactivatedByEmail.Valid {
		u.DeactivatedByEmail = &deactivatedByEmail.String
	}

	h.respondJSON(w, http.StatusOK, u)
}

// ============================================================================
// CREATE USER - POST /v1/users
// ============================================================================

func (h *UserHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	adminID, _ := auth.GetUserID(ctx)

	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validation
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || !strings.Contains(req.Email, "@") {
		h.respondError(w, http.StatusBadRequest, "valid email required")
		return
	}
	if len(req.Password) < 8 {
		h.respondError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	validRoles := map[string]bool{"ADMIN": true, "TECHNICIAN": true, "DISPATCHER": true, "ENGINEER": true}
	req.Role = strings.ToUpper(req.Role)
	if !validRoles[req.Role] {
		h.respondError(w, http.StatusBadRequest, "role must be ADMIN, TECHNICIAN, DISPATCHER, or ENGINEER")
		return
	}

	// Hash password
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	// Insert user
	userID := uuid.New()
	_, err = h.db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, role, is_active)
		VALUES ($1, $2, $3, $4, true)
	`, userID, req.Email, string(passwordHash), req.Role)

	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			h.respondError(w, http.StatusConflict, "email already exists")
			return
		}
		h.logger.Error("failed to create user", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &adminID,
		Action:       audit.ActionUserCreate,
		ResourceType: "user",
		ResourceID:   &userID,
		NewValues:    map[string]interface{}{"email": req.Email, "role": req.Role},
	})

	h.logger.Info("user created", "user_id", userID, "email", req.Email, "by", adminID)

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"id":      userID,
		"email":   req.Email,
		"role":    req.Role,
		"message": "user created",
	})
}


// ============================================================================
// UPDATE USER - PATCH /v1/users/{id}
// ============================================================================

func (h *UserHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	adminID, _ := auth.GetUserID(ctx)

	idStr := r.PathValue("id")
	userID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	var req UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get current state for audit
	var oldEmail, oldRole string
	var oldIsActive bool
	err = h.db.QueryRowContext(ctx, 
		"SELECT email, role, is_active FROM users WHERE id = $1", userID,
	).Scan(&oldEmail, &oldRole, &oldIsActive)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Build update
	updates := []string{}
	args := []interface{}{}
	argIdx := 1
	changes := map[string]interface{}{}

	if req.Email != nil {
		email := strings.TrimSpace(strings.ToLower(*req.Email))
		if email != "" && strings.Contains(email, "@") {
			updates = append(updates, fmt.Sprintf("email = $%d", argIdx))
			args = append(args, email)
			argIdx++
			changes["email"] = map[string]string{"old": oldEmail, "new": email}
		}
	}

	if req.Role != nil {
		role := strings.ToUpper(*req.Role)
		validRoles := map[string]bool{"ADMIN": true, "TECHNICIAN": true}
		if validRoles[role] {
			updates = append(updates, fmt.Sprintf("role = $%d", argIdx))
			args = append(args, role)
			argIdx++
			changes["role"] = map[string]string{"old": oldRole, "new": role}
		}
	}

	if req.IsActive != nil {
		updates = append(updates, fmt.Sprintf("is_active = $%d", argIdx))
		args = append(args, *req.IsActive)
		argIdx++

		if *req.IsActive && !oldIsActive {
			// Reactivating
			updates = append(updates, "deactivated_at = NULL", "deactivated_by = NULL")
			changes["reactivated"] = true
		} else if !*req.IsActive && oldIsActive {
			// Deactivating
			updates = append(updates, fmt.Sprintf("deactivated_at = NOW(), deactivated_by = $%d", argIdx))
			args = append(args, adminID)
			argIdx++
			changes["deactivated"] = true
		}
	}

	if len(updates) == 0 {
		h.respondError(w, http.StatusBadRequest, "no valid fields to update")
		return
	}

	updates = append(updates, "updated_at = NOW()")
	args = append(args, userID)

	query := fmt.Sprintf("UPDATE users SET %s WHERE id = $%d", strings.Join(updates, ", "), argIdx)
	result, err := h.db.ExecContext(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") {
			h.respondError(w, http.StatusConflict, "email already exists")
			return
		}
		h.logger.Error("failed to update user", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to update user")
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		h.respondError(w, http.StatusNotFound, "user not found")
		return
	}

	// Audit log
	action := audit.ActionUserUpdate
	if changes["deactivated"] == true {
		action = audit.Action("USER_DEACTIVATE")
	} else if changes["reactivated"] == true {
		action = audit.Action("USER_REACTIVATE")
	}

	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &adminID,
		Action:       action,
		ResourceType: "user",
		ResourceID:   &userID,
		OldValues:    map[string]interface{}{"email": oldEmail, "role": oldRole, "is_active": oldIsActive},
		NewValues:    changes,
	})

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "user updated"})
}

// ============================================================================
// DELETE USER - DELETE /v1/users/{id} (Soft Delete)
// ============================================================================

func (h *UserHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdmin(w, r) {
		return
	}

	ctx := r.Context()
	adminID, _ := auth.GetUserID(ctx)

	idStr := r.PathValue("id")
	userID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid user id")
		return
	}

	// Prevent self-deactivation
	if userID == adminID {
		h.respondError(w, http.StatusBadRequest, "cannot deactivate yourself")
		return
	}

	// Soft delete
	result, err := h.db.ExecContext(ctx, `
		UPDATE users 
		SET is_active = false, deactivated_at = NOW(), deactivated_by = $1, updated_at = NOW()
		WHERE id = $2 AND is_active = true
	`, adminID, userID)
	if err != nil {
		h.logger.Error("failed to deactivate user", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to deactivate user")
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		h.respondError(w, http.StatusNotFound, "user not found or already deactivated")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &adminID,
		Action:       audit.Action("USER_DEACTIVATE"),
		ResourceType: "user",
		ResourceID:   &userID,
	})

	h.logger.Info("user deactivated", "user_id", userID, "by", adminID)

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "user deactivated"})
}

// ============================================================================
// PASSWORD RESET - POST /v1/users/password-reset/request
// ============================================================================

func (h *UserHandler) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req PasswordResetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" {
		h.respondError(w, http.StatusBadRequest, "email required")
		return
	}

	// Always return success to prevent email enumeration
	defer func() {
		h.respondJSON(w, http.StatusOK, map[string]string{
			"message": "if the email exists, a reset link has been sent",
		})
	}()

	// Check if user exists and is active
	var userID uuid.UUID
	err := h.db.QueryRowContext(ctx,
		"SELECT id FROM users WHERE email = $1 AND is_active = true", req.Email,
	).Scan(&userID)
	if err != nil {
		return // Silent fail - don't reveal if email exists
	}

	// Generate secure token
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		h.logger.Error("failed to generate token", "error", err)
		return
	}
	rawToken := hex.EncodeToString(tokenBytes)
	tokenHash := sha256.Sum256([]byte(rawToken))
	tokenHashStr := hex.EncodeToString(tokenHash[:])

	// Store hashed token (expires in 1 hour)
	_, err = h.db.ExecContext(ctx, `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, NOW() + INTERVAL '1 hour')
	`, userID, tokenHashStr)
	if err != nil {
		h.logger.Error("failed to store reset token", "error", err)
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		Action:       audit.Action("PASSWORD_RESET_REQUEST"),
		ResourceType: "user",
		ResourceID:   &userID,
		Metadata:     map[string]interface{}{"email": req.Email},
	})

	// TODO: Send email with rawToken
	// In production, integrate with email service
	h.logger.Info("password reset requested", "user_id", userID, "token", rawToken)
}

// ============================================================================
// PASSWORD RESET CONFIRM - POST /v1/users/password-reset/confirm
// ============================================================================

func (h *UserHandler) ConfirmPasswordReset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req PasswordResetConfirm
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Token == "" || len(req.NewPassword) < 8 {
		h.respondError(w, http.StatusBadRequest, "valid token and password (min 8 chars) required")
		return
	}

	// Hash the provided token
	tokenHash := sha256.Sum256([]byte(req.Token))
	tokenHashStr := hex.EncodeToString(tokenHash[:])

	// Find valid token
	var tokenID, userID uuid.UUID
	err := h.db.QueryRowContext(ctx, `
		SELECT id, user_id FROM password_reset_tokens
		WHERE token_hash = $1 AND expires_at > NOW() AND used_at IS NULL
	`, tokenHashStr).Scan(&tokenID, &userID)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusBadRequest, "invalid or expired token")
		return
	}
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Hash new password
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	// Transaction: update password + mark token used
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		"UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2",
		string(passwordHash), userID,
	)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to update password")
		return
	}

	_, err = tx.ExecContext(ctx,
		"UPDATE password_reset_tokens SET used_at = NOW() WHERE id = $1",
		tokenID,
	)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to invalidate token")
		return
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		Action:       audit.Action("PASSWORD_RESET_COMPLETE"),
		ResourceType: "user",
		ResourceID:   &userID,
	})

	h.logger.Info("password reset completed", "user_id", userID)

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "password updated"})
}

// ============================================================================
// HELPERS
// ============================================================================

func (h *UserHandler) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	role, ok := auth.GetUserRole(r.Context())
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return false
	}
	return true
}

func (h *UserHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *UserHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// LOGIN HANDLER - POST /auth/login
// ============================================================================

// LoginRequest represents the login payload
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse represents the successful login response
type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresIn int       `json:"expires_in"` // seconds
	UserID    uuid.UUID `json:"user_id"`
	Role      string    `json:"role"`
}

// User represents a user record from the database
type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	Role         string
	IsActive     bool
}

// AuthHandler handles authentication endpoints
type AuthHandler struct {
	db         *sql.DB
	jwtService *auth.JWTService
	logger     *slog.Logger
}

// NewAuthHandler creates a new auth handler
func NewAuthHandler(db *sql.DB, jwtService *auth.JWTService, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{
		db:         db,
		jwtService: jwtService,
		logger:     logger,
	}
}

// Login handles POST /auth/login
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	defer r.Body.Close()

	// Validate input
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		h.respondError(w, http.StatusBadRequest, "email and password required")
		return
	}

	// Fetch user from database
	user, err := h.getUserByEmail(r.Context(), req.Email)
	if err != nil {
		if err == sql.ErrNoRows {
			// Don't reveal whether email exists
			h.respondError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		h.logger.Error("database error during login", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Check if user is active
	if !user.IsActive {
		h.respondError(w, http.StatusUnauthorized, "account disabled")
		return
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		h.respondError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	// Generate JWT
	token, err := h.jwtService.GenerateToken(user.ID, user.Role)
	if err != nil {
		h.logger.Error("failed to generate token", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.logger.Info("user logged in", "user_id", user.ID, "role", user.Role)

	h.respondJSON(w, http.StatusOK, LoginResponse{
		Token:     token,
		ExpiresIn: 86400, // 24 hours in seconds
		UserID:    user.ID,
		Role:      user.Role,
	})
}

func (h *AuthHandler) getUserByEmail(ctx context.Context, email string) (*User, error) {
	var user User
	err := h.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, role, is_active
		FROM users
		WHERE email = $1
	`, email).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.Role, &user.IsActive)

	if err != nil {
		return nil, err
	}
	return &user, nil
}

// ============================================================================
// REFRESH TOKEN (Optional - for mobile apps)
// ============================================================================

// Refresh handles POST /auth/refresh - extends token expiration
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Get user from context (set by auth middleware)
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	role, ok := auth.GetUserRole(r.Context())
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// Generate new token
	token, err := h.jwtService.GenerateToken(userID, role)
	if err != nil {
		h.logger.Error("failed to generate token", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.respondJSON(w, http.StatusOK, LoginResponse{
		Token:     token,
		ExpiresIn: 86400,
		UserID:    userID,
		Role:      role,
	})
}

// ============================================================================
// HTTP HELPERS
// ============================================================================

func (h *AuthHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *AuthHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

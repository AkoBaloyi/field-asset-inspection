package auth

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// ============================================================================
// CONTEXT KEYS - Type-safe context value storage
// ============================================================================

type contextKey string

const (
	UserIDKey   contextKey = "user_id"
	UserRoleKey contextKey = "user_role"
)

// GetUserID extracts user ID from context
func GetUserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(UserIDKey).(uuid.UUID)
	return id, ok
}

// GetUserRole extracts user role from context
func GetUserRole(ctx context.Context) (string, bool) {
	role, ok := ctx.Value(UserRoleKey).(string)
	return role, ok
}

// ============================================================================
// AUTH MIDDLEWARE - JWT validation + RLS context propagation
// ============================================================================

// AuthMiddleware validates JWT and propagates user context to PostgreSQL RLS
type AuthMiddleware struct {
	jwtService *JWTService
	logger     *slog.Logger
}

// NewAuthMiddleware creates a new auth middleware
func NewAuthMiddleware(jwtService *JWTService, logger *slog.Logger) *AuthMiddleware {
	return &AuthMiddleware{
		jwtService: jwtService,
		logger:     logger,
	}
}

// Authenticate is the HTTP middleware that validates tokens
func (m *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract token from Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			m.unauthorized(w, "missing authorization header")
			return
		}

		// Expect "Bearer <token>"
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			m.unauthorized(w, "invalid authorization format")
			return
		}

		tokenString := parts[1]

		// Validate JWT
		claims, err := m.jwtService.ValidateToken(tokenString)
		if err != nil {
			m.logger.Warn("token validation failed", "error", err)
			m.unauthorized(w, "invalid or expired token")
			return
		}

		// Inject claims into request context for downstream handlers
		ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
		ctx = context.WithValue(ctx, UserRoleKey, claims.Role)

		// Continue with enriched context
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *AuthMiddleware) unauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	w.Write([]byte(`{"error":"` + message + `"}`))
}

// ============================================================================
// RLS CONTEXT PROPAGATION - The Critical Link
// ============================================================================

// RLSConfig holds the PostgreSQL session variables for RLS
type RLSConfig struct {
	UserID   uuid.UUID
	UserRole string
}

// SetRLSContext configures PostgreSQL session variables for Row Level Security.
// This MUST be called at the start of every transaction that touches RLS-protected tables.
//
// Uses set_config() instead of SET LOCAL because:
// - set_config() supports parameterized queries (prevents SQL injection)
// - Third parameter 'true' = local to transaction (same as SET LOCAL)
// - Automatically reverts when transaction ends (commit or rollback)
// - No risk of session variable leakage between requests
// - Works with connection pooling (pgbouncer, etc.)
func SetRLSContext(ctx context.Context, tx *sql.Tx, config RLSConfig) error {
	// Set user ID for RLS policies using set_config(name, value, is_local)
	if _, err := tx.ExecContext(ctx,
		"SELECT set_config('app.current_user_id', $1, true)",
		config.UserID.String(),
	); err != nil {
		return err
	}

	// Set user role for RLS policies
	if _, err := tx.ExecContext(ctx,
		"SELECT set_config('app.current_user_role', $1, true)",
		config.UserRole,
	); err != nil {
		return err
	}

	return nil
}

// WithRLSTransaction wraps a function in a transaction with RLS context set.
// This is the recommended pattern for all database operations.
//
// Usage:
//
//	err := auth.WithRLSTransaction(ctx, db, auth.RLSConfig{
//	    UserID:   userID,
//	    UserRole: role,
//	}, func(tx *sql.Tx) error {
//	    // All queries here respect RLS policies
//	    return tx.QueryRowContext(ctx, "SELECT * FROM inspections").Scan(...)
//	})
func WithRLSTransaction(
	ctx context.Context,
	db *sql.DB,
	config RLSConfig,
	fn func(tx *sql.Tx) error,
) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	// Set RLS context FIRST, before any queries
	if err := SetRLSContext(ctx, tx, config); err != nil {
		tx.Rollback()
		return err
	}

	// Execute the wrapped function
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

// ExtractRLSConfig extracts RLS configuration from HTTP request context.
// Use this in handlers to get the authenticated user's info.
func ExtractRLSConfig(ctx context.Context) (RLSConfig, bool) {
	userID, ok := GetUserID(ctx)
	if !ok {
		return RLSConfig{}, false
	}

	role, ok := GetUserRole(ctx)
	if !ok {
		return RLSConfig{}, false
	}

	return RLSConfig{
		UserID:   userID,
		UserRole: role,
	}, true
}

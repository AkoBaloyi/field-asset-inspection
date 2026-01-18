package auth

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAuthMiddleware_ValidToken(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := NewJWTService("test-secret", 24*time.Hour)
	middleware := NewAuthMiddleware(jwtSvc, logger)

	userID := uuid.New()
	role := "TECHNICIAN"
	token, _ := jwtSvc.GenerateToken(userID, role)

	// Create a test handler that checks context values
	var capturedUserID uuid.UUID
	var capturedRole string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID, _ = GetUserID(r.Context())
		capturedRole, _ = GetUserRole(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	// Wrap with middleware
	wrapped := middleware.Authenticate(handler)

	// Create request with valid token
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}

	if capturedUserID != userID {
		t.Errorf("expected user_id %s, got %s", userID, capturedUserID)
	}

	if capturedRole != role {
		t.Errorf("expected role %s, got %s", role, capturedRole)
	}
}

func TestAuthMiddleware_MissingHeader(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := NewJWTService("test-secret", 24*time.Hour)
	middleware := NewAuthMiddleware(jwtSvc, logger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	})

	wrapped := middleware.Authenticate(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	// No Authorization header
	rec := httptest.NewRecorder()

	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestAuthMiddleware_InvalidFormat(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := NewJWTService("test-secret", 24*time.Hour)
	middleware := NewAuthMiddleware(jwtSvc, logger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	})

	wrapped := middleware.Authenticate(handler)

	tests := []struct {
		name   string
		header string
	}{
		{"no bearer prefix", "some-token"},
		{"basic auth", "Basic dXNlcjpwYXNz"},
		{"empty bearer", "Bearer "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/test", nil)
			req.Header.Set("Authorization", tt.header)
			rec := httptest.NewRecorder()

			wrapped.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("expected status 401, got %d", rec.Code)
			}
		})
	}
}

func TestAuthMiddleware_InvalidToken(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := NewJWTService("test-secret", 24*time.Hour)
	middleware := NewAuthMiddleware(jwtSvc, logger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called")
	})

	wrapped := middleware.Authenticate(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer invalid.token.here")
	rec := httptest.NewRecorder()

	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestExtractRLSConfig(t *testing.T) {
	userID := uuid.New()
	role := "ADMIN"

	ctx := context.Background()
	ctx = context.WithValue(ctx, UserIDKey, userID)
	ctx = context.WithValue(ctx, UserRoleKey, role)

	config, ok := ExtractRLSConfig(ctx)
	if !ok {
		t.Fatal("expected to extract RLS config")
	}

	if config.UserID != userID {
		t.Errorf("expected user_id %s, got %s", userID, config.UserID)
	}

	if config.UserRole != role {
		t.Errorf("expected role %s, got %s", role, config.UserRole)
	}
}

func TestExtractRLSConfig_Missing(t *testing.T) {
	ctx := context.Background()

	_, ok := ExtractRLSConfig(ctx)
	if ok {
		t.Error("expected extraction to fail with empty context")
	}
}

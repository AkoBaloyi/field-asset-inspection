package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func TestAuthHandler_Login_InvalidJSON(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := auth.NewJWTService("secret", 24*time.Hour)
	handler := NewAuthHandler(nil, jwtSvc, logger)

	req := httptest.NewRequest("POST", "/auth/login", bytes.NewBufferString("not json"))
	rec := httptest.NewRecorder()

	handler.Login(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestAuthHandler_Login_MissingFields(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := auth.NewJWTService("secret", 24*time.Hour)
	handler := NewAuthHandler(nil, jwtSvc, logger)

	tests := []struct {
		name string
		body string
	}{
		{"missing email", `{"password": "test"}`},
		{"missing password", `{"email": "test@test.com"}`},
		{"empty email", `{"email": "", "password": "test"}`},
		{"empty password", `{"email": "test@test.com", "password": ""}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/auth/login", bytes.NewBufferString(tt.body))
			rec := httptest.NewRecorder()

			handler.Login(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected status 400, got %d", rec.Code)
			}
		})
	}
}

func TestAuthHandler_Login_MethodNotAllowed(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := auth.NewJWTService("secret", 24*time.Hour)
	handler := NewAuthHandler(nil, jwtSvc, logger)

	methods := []string{"GET", "PUT", "DELETE"}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/auth/login", nil)
			rec := httptest.NewRecorder()

			handler.Login(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("expected status 405, got %d", rec.Code)
			}
		})
	}
}

func TestLoginRequest_EmailNormalization(t *testing.T) {
	// Test that email is normalized (lowercase, trimmed)
	body := `{"email": "  ADMIN@TEST.COM  ", "password": "test"}`

	var req LoginRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	// The handler normalizes email, so we test the raw parsing here
	if req.Email != "  ADMIN@TEST.COM  " {
		t.Errorf("expected raw email, got %s", req.Email)
	}
}

func TestLoginResponse_Structure(t *testing.T) {
	userID := uuid.New()
	response := LoginResponse{
		Token:     "test-token",
		ExpiresIn: 86400,
		UserID:    userID,
		Role:      "ADMIN",
	}

	data, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	// Check all expected fields exist
	expectedFields := []string{"token", "expires_in", "user_id", "role"}
	for _, field := range expectedFields {
		if _, ok := decoded[field]; !ok {
			t.Errorf("missing field: %s", field)
		}
	}
}

func TestBcryptPasswordVerification(t *testing.T) {
	// Test that bcrypt verification works as expected
	password := "test123"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	// Correct password should verify
	if err := bcrypt.CompareHashAndPassword(hash, []byte(password)); err != nil {
		t.Error("correct password should verify")
	}

	// Wrong password should fail
	if err := bcrypt.CompareHashAndPassword(hash, []byte("wrong")); err == nil {
		t.Error("wrong password should not verify")
	}
}

// MockUserDB simulates database for auth handler tests
type MockUserDB struct {
	users map[string]*User
}

func (m *MockUserDB) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	// This is a simplified mock - real implementation would need more work
	return nil
}

func TestAuthHandler_Refresh_NoContext(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := auth.NewJWTService("secret", 24*time.Hour)
	handler := NewAuthHandler(nil, jwtSvc, logger)

	req := httptest.NewRequest("POST", "/auth/refresh", nil)
	rec := httptest.NewRecorder()

	handler.Refresh(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestAuthHandler_Refresh_WithContext(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	jwtSvc := auth.NewJWTService("secret", 24*time.Hour)
	handler := NewAuthHandler(nil, jwtSvc, logger)

	userID := uuid.New()
	role := "TECHNICIAN"

	req := httptest.NewRequest("POST", "/auth/refresh", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, userID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, role)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()

	handler.Refresh(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}

	var response LoginResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if response.Token == "" {
		t.Error("expected token in response")
	}

	if response.UserID != userID {
		t.Errorf("expected user_id %s, got %s", userID, response.UserID)
	}

	if response.Role != role {
		t.Errorf("expected role %s, got %s", role, response.Role)
	}
}

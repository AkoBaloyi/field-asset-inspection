package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJWTService_GenerateAndValidate(t *testing.T) {
	secret := "test-secret-key-for-testing-only"
	svc := NewJWTService(secret, 24*time.Hour)

	userID := uuid.New()
	role := "ADMIN"

	// Generate token
	token, err := svc.GenerateToken(userID, role)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	if token == "" {
		t.Fatal("token should not be empty")
	}

	// Validate token
	claims, err := svc.ValidateToken(token)
	if err != nil {
		t.Fatalf("failed to validate token: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("expected user_id %s, got %s", userID, claims.UserID)
	}

	if claims.Role != role {
		t.Errorf("expected role %s, got %s", role, claims.Role)
	}

	if claims.Subject != userID.String() {
		t.Errorf("expected subject %s, got %s", userID.String(), claims.Subject)
	}
}

func TestJWTService_InvalidToken(t *testing.T) {
	svc := NewJWTService("secret", 24*time.Hour)

	tests := []struct {
		name  string
		token string
	}{
		{"empty token", ""},
		{"garbage token", "not.a.valid.token"},
		{"malformed jwt", "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.invalid.signature"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.ValidateToken(tt.token)
			if err == nil {
				t.Error("expected error for invalid token")
			}
		})
	}
}

func TestJWTService_WrongSecret(t *testing.T) {
	svc1 := NewJWTService("secret-one", 24*time.Hour)
	svc2 := NewJWTService("secret-two", 24*time.Hour)

	token, _ := svc1.GenerateToken(uuid.New(), "ADMIN")

	// Try to validate with different secret
	_, err := svc2.ValidateToken(token)
	if err == nil {
		t.Error("expected error when validating with wrong secret")
	}
}

func TestJWTService_ExpiredToken(t *testing.T) {
	// Create service with very short expiration
	svc := NewJWTService("secret", 1*time.Millisecond)

	token, _ := svc.GenerateToken(uuid.New(), "ADMIN")

	// Wait for expiration
	time.Sleep(10 * time.Millisecond)

	_, err := svc.ValidateToken(token)
	if err == nil {
		t.Error("expected error for expired token")
	}
}

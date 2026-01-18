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

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

func newTestUserHandler(db *sql.DB) *UserHandler {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	auditLogger := audit.NewLogger(db)
	return NewUserHandler(db, logger, auditLogger)
}

func TestUserHandler_ListUsers_AdminOnly(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestUserHandler(db)

	// Test without admin role
	req := httptest.NewRequest(http.MethodGet, "/v1/users", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "TECHNICIAN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ListUsers(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for non-admin, got %d", w.Code)
	}
}

func TestUserHandler_ListUsers_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestUserHandler(db)

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "email", "role", "is_active", "created_at", "updated_at",
		"last_login_at", "deactivated_at", "deactivated_by_email",
		"failed_login_attempts", "locked_until",
	}).AddRow(
		"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", "admin@test.com", "ADMIN",
		true, now, now, nil, nil, nil, 0, nil,
	)

	mock.ExpectQuery("SELECT u.id, u.email").WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/v1/users", nil)
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.ListUsers(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp UserListResponse
	json.NewDecoder(w.Body).Decode(&resp)
	if len(resp.Users) != 1 {
		t.Errorf("expected 1 user, got %d", len(resp.Users))
	}
}

func TestUserHandler_CreateUser_Validation(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestUserHandler(db)

	tests := []struct {
		name string
		body string
		want int
	}{
		{"missing email", `{"password": "test1234", "role": "TECHNICIAN"}`, http.StatusBadRequest},
		{"invalid email", `{"email": "notanemail", "password": "test1234", "role": "TECHNICIAN"}`, http.StatusBadRequest},
		{"short password", `{"email": "test@test.com", "password": "short", "role": "TECHNICIAN"}`, http.StatusBadRequest},
		{"invalid role", `{"email": "test@test.com", "password": "test1234", "role": "SUPERUSER"}`, http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/users", bytes.NewBufferString(tt.body))
			ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
			ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
			req = req.WithContext(ctx)

			w := httptest.NewRecorder()
			handler.CreateUser(w, req)

			if w.Code != tt.want {
				t.Errorf("expected %d, got %d: %s", tt.want, w.Code, w.Body.String())
			}
		})
	}
}

func TestUserHandler_CreateUser_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestUserHandler(db)

	mock.ExpectExec("INSERT INTO users").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO audit_log").WillReturnResult(sqlmock.NewResult(1, 1))

	body := `{"email": "newuser@test.com", "password": "securepass123", "role": "TECHNICIAN"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/users", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), auth.UserIDKey, uuid.New())
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.CreateUser(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUserHandler_DeleteUser_CannotSelfDelete(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestUserHandler(db)

	adminID := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/users/"+adminID.String(), nil)
	req.SetPathValue("id", adminID.String())
	ctx := context.WithValue(req.Context(), auth.UserIDKey, adminID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.DeleteUser(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for self-delete, got %d", w.Code)
	}
}

func TestUserHandler_DeleteUser_SoftDelete(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestUserHandler(db)

	adminID := uuid.New()
	targetID := uuid.New()

	mock.ExpectExec("UPDATE users").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_log").WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest(http.MethodDelete, "/v1/users/"+targetID.String(), nil)
	req.SetPathValue("id", targetID.String())
	ctx := context.WithValue(req.Context(), auth.UserIDKey, adminID)
	ctx = context.WithValue(ctx, auth.UserRoleKey, "ADMIN")
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.DeleteUser(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUserHandler_PasswordReset_NoEmailEnumeration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	handler := newTestUserHandler(db)

	// User doesn't exist
	mock.ExpectQuery("SELECT id FROM users").WillReturnError(sql.ErrNoRows)

	body := `{"email": "nonexistent@test.com"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/users/password-reset/request", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.RequestPasswordReset(w, req)

	// Should still return 200 to prevent email enumeration
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 even for non-existent email, got %d", w.Code)
	}
}

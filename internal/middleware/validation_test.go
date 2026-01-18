package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidator_ValidateJSON_EmptyBody(t *testing.T) {
	v := NewValidator()

	req := httptest.NewRequest("POST", "/test", nil)
	req.Header.Set("Content-Type", "application/json")

	var target struct{}
	errors := v.ValidateJSON(req, &target)

	if len(errors) == 0 {
		t.Error("expected error for empty body")
	}
	if errors[0].Code != "empty_body" {
		t.Errorf("expected empty_body code, got %s", errors[0].Code)
	}
}

func TestValidator_ValidateJSON_InvalidJSON(t *testing.T) {
	v := NewValidator()

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString("not json"))
	req.Header.Set("Content-Type", "application/json")

	var target struct{}
	errors := v.ValidateJSON(req, &target)

	if len(errors) == 0 {
		t.Error("expected error for invalid JSON")
	}
	if errors[0].Code != "invalid_json" {
		t.Errorf("expected invalid_json code, got %s", errors[0].Code)
	}
}

func TestValidator_ValidateJSON_WrongContentType(t *testing.T) {
	v := NewValidator()

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(`{"name": "test"}`))
	req.Header.Set("Content-Type", "text/plain")

	var target struct{}
	errors := v.ValidateJSON(req, &target)

	if len(errors) == 0 {
		t.Error("expected error for wrong content type")
	}
	if errors[0].Code != "invalid_content_type" {
		t.Errorf("expected invalid_content_type code, got %s", errors[0].Code)
	}
}

func TestValidator_ValidateJSON_UnknownField(t *testing.T) {
	v := NewValidator().WithStrictMode(true)

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(`{"unknown_field": "value"}`))
	req.Header.Set("Content-Type", "application/json")

	var target struct {
		Name string `json:"name"`
	}
	errors := v.ValidateJSON(req, &target)

	if len(errors) == 0 {
		t.Error("expected error for unknown field")
	}
	if errors[0].Code != "unknown_field" {
		t.Errorf("expected unknown_field code, got %s", errors[0].Code)
	}
}

func TestValidator_ValidateJSON_Required(t *testing.T) {
	v := NewValidator()

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")

	var target struct {
		Name string `json:"name" validate:"required"`
	}
	errors := v.ValidateJSON(req, &target)

	if len(errors) == 0 {
		t.Error("expected error for required field")
	}
	if errors[0].Field != "name" {
		t.Errorf("expected field 'name', got %s", errors[0].Field)
	}
	if errors[0].Code != "required" {
		t.Errorf("expected required code, got %s", errors[0].Code)
	}
}

func TestValidator_ValidateJSON_MinLength(t *testing.T) {
	v := NewValidator()

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(`{"password": "short"}`))
	req.Header.Set("Content-Type", "application/json")

	var target struct {
		Password string `json:"password" validate:"min=8"`
	}
	errors := v.ValidateJSON(req, &target)

	if len(errors) == 0 {
		t.Error("expected error for min length")
	}
	if errors[0].Code != "min_length" {
		t.Errorf("expected min_length code, got %s", errors[0].Code)
	}
}

func TestValidator_ValidateJSON_MaxLength(t *testing.T) {
	v := NewValidator()

	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(`{"name": "this is a very long name that exceeds the limit"}`))
	req.Header.Set("Content-Type", "application/json")

	var target struct {
		Name string `json:"name" validate:"max=10"`
	}
	errors := v.ValidateJSON(req, &target)

	if len(errors) == 0 {
		t.Error("expected error for max length")
	}
	if errors[0].Code != "max_length" {
		t.Errorf("expected max_length code, got %s", errors[0].Code)
	}
}

func TestValidator_ValidateJSON_Email(t *testing.T) {
	v := NewValidator()

	tests := []struct {
		email   string
		isValid bool
	}{
		{"test@example.com", true},
		{"user.name@domain.org", true},
		{"invalid", false},
		{"@nodomain.com", false},
		{"noat.com", false},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			body := `{"email": "` + tt.email + `"}`
			req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")

			var target struct {
				Email string `json:"email" validate:"email"`
			}
			errors := v.ValidateJSON(req, &target)

			if tt.isValid && len(errors) > 0 {
				t.Errorf("expected %s to be valid", tt.email)
			}
			if !tt.isValid && len(errors) == 0 {
				t.Errorf("expected %s to be invalid", tt.email)
			}
		})
	}
}

func TestValidator_ValidateJSON_UUID(t *testing.T) {
	v := NewValidator()

	tests := []struct {
		uuid    string
		isValid bool
	}{
		{"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", true},
		{"A0EEBC99-9C0B-4EF8-BB6D-6BB9BD380A11", true},
		{"not-a-uuid", false},
		{"a0eebc99-9c0b-4ef8-bb6d", false},
	}

	for _, tt := range tests {
		t.Run(tt.uuid, func(t *testing.T) {
			body := `{"id": "` + tt.uuid + `"}`
			req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")

			var target struct {
				ID string `json:"id" validate:"uuid"`
			}
			errors := v.ValidateJSON(req, &target)

			if tt.isValid && len(errors) > 0 {
				t.Errorf("expected %s to be valid", tt.uuid)
			}
			if !tt.isValid && len(errors) == 0 {
				t.Errorf("expected %s to be invalid", tt.uuid)
			}
		})
	}
}

func TestValidator_ValidateJSON_OneOf(t *testing.T) {
	v := NewValidator()

	tests := []struct {
		role    string
		isValid bool
	}{
		{"ADMIN", true},
		{"TECHNICIAN", true},
		{"SUPERUSER", false},
		{"admin", false}, // Case sensitive
	}

	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			body := `{"role": "` + tt.role + `"}`
			req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(body))
			req.Header.Set("Content-Type", "application/json")

			var target struct {
				Role string `json:"role" validate:"oneof=ADMIN TECHNICIAN"`
			}
			errors := v.ValidateJSON(req, &target)

			if tt.isValid && len(errors) > 0 {
				t.Errorf("expected %s to be valid", tt.role)
			}
			if !tt.isValid && len(errors) == 0 {
				t.Errorf("expected %s to be invalid", tt.role)
			}
		})
	}
}

func TestValidator_ValidateJSON_Success(t *testing.T) {
	v := NewValidator()

	body := `{
		"email": "test@example.com",
		"password": "securepassword123",
		"role": "TECHNICIAN"
	}`
	req := httptest.NewRequest("POST", "/test", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	var target struct {
		Email    string `json:"email" validate:"required,email"`
		Password string `json:"password" validate:"required,min=8"`
		Role     string `json:"role" validate:"required,oneof=ADMIN TECHNICIAN"`
	}
	errors := v.ValidateJSON(req, &target)

	if len(errors) > 0 {
		t.Errorf("expected no errors, got %v", errors)
	}

	if target.Email != "test@example.com" {
		t.Errorf("expected email to be parsed")
	}
}

func TestRespondValidationError(t *testing.T) {
	rec := httptest.NewRecorder()

	errors := ValidationErrors{
		{Field: "email", Message: "invalid email", Code: "invalid_email"},
		{Field: "password", Message: "too short", Code: "min_length"},
	}

	RespondValidationError(rec, errors)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}

	if rec.Header().Get("Content-Type") != "application/json" {
		t.Error("expected JSON content type")
	}
}

package middleware

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"
)

// ============================================================================
// REQUEST VALIDATION MIDDLEWARE
// Schema-driven validation with struct tags
// ============================================================================

// ValidationError represents a validation failure
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

// ValidationErrors is a collection of validation errors
type ValidationErrors []ValidationError

func (ve ValidationErrors) Error() string {
	if len(ve) == 0 {
		return "validation failed"
	}
	return fmt.Sprintf("validation failed: %s - %s", ve[0].Field, ve[0].Message)
}

// Validator validates request bodies
type Validator struct {
	maxBodySize int64
	strictMode  bool // Reject unknown fields
}

// NewValidator creates a new validator
func NewValidator() *Validator {
	return &Validator{
		maxBodySize: 1 << 20, // 1MB default
		strictMode:  true,
	}
}

// WithMaxBodySize sets the maximum body size
func (v *Validator) WithMaxBodySize(size int64) *Validator {
	v.maxBodySize = size
	return v
}

// WithStrictMode enables/disables strict mode (reject unknown fields)
func (v *Validator) WithStrictMode(strict bool) *Validator {
	v.strictMode = strict
	return v
}

// ValidateJSON validates and decodes a JSON request body into the target struct
func (v *Validator) ValidateJSON(r *http.Request, target interface{}) ValidationErrors {
	// Check content type
	contentType := r.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "application/json") {
		return ValidationErrors{{
			Field:   "Content-Type",
			Message: "expected application/json",
			Code:    "invalid_content_type",
		}}
	}

	// Limit body size
	r.Body = http.MaxBytesReader(nil, r.Body, v.maxBodySize)

	// Decode JSON
	decoder := json.NewDecoder(r.Body)
	if v.strictMode {
		decoder.DisallowUnknownFields()
	}

	if err := decoder.Decode(target); err != nil {
		return v.parseDecodeError(err)
	}

	// Check for extra data
	if decoder.More() {
		return ValidationErrors{{
			Field:   "body",
			Message: "unexpected data after JSON object",
			Code:    "invalid_json",
		}}
	}

	// Validate struct fields
	return v.validateStruct(target)
}

// parseDecodeError converts JSON decode errors to validation errors
func (v *Validator) parseDecodeError(err error) ValidationErrors {
	if err == io.EOF {
		return ValidationErrors{{
			Field:   "body",
			Message: "request body is empty",
			Code:    "empty_body",
		}}
	}

	// Check for syntax errors
	if syntaxErr, ok := err.(*json.SyntaxError); ok {
		return ValidationErrors{{
			Field:   "body",
			Message: fmt.Sprintf("invalid JSON at position %d", syntaxErr.Offset),
			Code:    "invalid_json",
		}}
	}

	// Check for type errors
	if typeErr, ok := err.(*json.UnmarshalTypeError); ok {
		return ValidationErrors{{
			Field:   typeErr.Field,
			Message: fmt.Sprintf("expected %s, got %s", typeErr.Type.String(), typeErr.Value),
			Code:    "invalid_type",
		}}
	}

	// Check for unknown field (strict mode)
	errStr := err.Error()
	if strings.Contains(errStr, "unknown field") {
		// Extract field name from error
		re := regexp.MustCompile(`unknown field "([^"]+)"`)
		if matches := re.FindStringSubmatch(errStr); len(matches) > 1 {
			return ValidationErrors{{
				Field:   matches[1],
				Message: "unknown field",
				Code:    "unknown_field",
			}}
		}
	}

	// Check for body too large
	if strings.Contains(errStr, "http: request body too large") {
		return ValidationErrors{{
			Field:   "body",
			Message: "request body too large",
			Code:    "body_too_large",
		}}
	}

	// Generic error
	return ValidationErrors{{
		Field:   "body",
		Message: err.Error(),
		Code:    "invalid_json",
	}}
}

// validateStruct validates struct fields using tags
// Supported tags:
//   - validate:"required" - field must not be zero value
//   - validate:"min=N" - minimum length/value
//   - validate:"max=N" - maximum length/value
//   - validate:"email" - must be valid email format
//   - validate:"uuid" - must be valid UUID format
//   - validate:"oneof=a b c" - must be one of the values
func (v *Validator) validateStruct(target interface{}) ValidationErrors {
	var errors ValidationErrors

	val := reflect.ValueOf(target)
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}

	if val.Kind() != reflect.Struct {
		return errors
	}

	typ := val.Type()

	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		fieldVal := val.Field(i)

		// Get JSON field name
		jsonTag := field.Tag.Get("json")
		fieldName := strings.Split(jsonTag, ",")[0]
		if fieldName == "" || fieldName == "-" {
			fieldName = field.Name
		}

		// Get validation rules
		validateTag := field.Tag.Get("validate")
		if validateTag == "" {
			continue
		}

		rules := strings.Split(validateTag, ",")
		for _, rule := range rules {
			if err := v.validateRule(fieldName, fieldVal, rule); err != nil {
				errors = append(errors, *err)
			}
		}
	}

	return errors
}

func (v *Validator) validateRule(fieldName string, val reflect.Value, rule string) *ValidationError {
	rule = strings.TrimSpace(rule)

	// Handle pointer types
	if val.Kind() == reflect.Ptr {
		if val.IsNil() {
			if rule == "required" {
				return &ValidationError{
					Field:   fieldName,
					Message: "field is required",
					Code:    "required",
				}
			}
			return nil // Optional field, skip other validations
		}
		val = val.Elem()
	}

	switch {
	case rule == "required":
		if isZero(val) {
			return &ValidationError{
				Field:   fieldName,
				Message: "field is required",
				Code:    "required",
			}
		}

	case strings.HasPrefix(rule, "min="):
		minStr := strings.TrimPrefix(rule, "min=")
		if err := validateMin(fieldName, val, minStr); err != nil {
			return err
		}

	case strings.HasPrefix(rule, "max="):
		maxStr := strings.TrimPrefix(rule, "max=")
		if err := validateMax(fieldName, val, maxStr); err != nil {
			return err
		}

	case rule == "email":
		if val.Kind() == reflect.String {
			email := val.String()
			if email != "" && !isValidEmail(email) {
				return &ValidationError{
					Field:   fieldName,
					Message: "invalid email format",
					Code:    "invalid_email",
				}
			}
		}

	case rule == "uuid":
		if val.Kind() == reflect.String {
			uuid := val.String()
			if uuid != "" && !isValidUUID(uuid) {
				return &ValidationError{
					Field:   fieldName,
					Message: "invalid UUID format",
					Code:    "invalid_uuid",
				}
			}
		}

	case strings.HasPrefix(rule, "oneof="):
		allowed := strings.Split(strings.TrimPrefix(rule, "oneof="), " ")
		if val.Kind() == reflect.String {
			strVal := val.String()
			if strVal != "" {
				found := false
				for _, a := range allowed {
					if strVal == a {
						found = true
						break
					}
				}
				if !found {
					return &ValidationError{
						Field:   fieldName,
						Message: fmt.Sprintf("must be one of: %s", strings.Join(allowed, ", ")),
						Code:    "invalid_value",
					}
				}
			}
		}
	}

	return nil
}

func isZero(val reflect.Value) bool {
	switch val.Kind() {
	case reflect.String:
		return val.String() == ""
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return val.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return val.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return val.Float() == 0
	case reflect.Bool:
		return !val.Bool()
	case reflect.Slice, reflect.Map:
		return val.Len() == 0
	case reflect.Interface, reflect.Ptr:
		return val.IsNil()
	default:
		return false
	}
}

func validateMin(fieldName string, val reflect.Value, minStr string) *ValidationError {
	switch val.Kind() {
	case reflect.String:
		min := parseInt(minStr)
		if len(val.String()) < min {
			return &ValidationError{
				Field:   fieldName,
				Message: fmt.Sprintf("must be at least %d characters", min),
				Code:    "min_length",
			}
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		min := parseInt(minStr)
		if val.Int() < int64(min) {
			return &ValidationError{
				Field:   fieldName,
				Message: fmt.Sprintf("must be at least %d", min),
				Code:    "min_value",
			}
		}
	case reflect.Slice:
		min := parseInt(minStr)
		if val.Len() < min {
			return &ValidationError{
				Field:   fieldName,
				Message: fmt.Sprintf("must have at least %d items", min),
				Code:    "min_items",
			}
		}
	}
	return nil
}

func validateMax(fieldName string, val reflect.Value, maxStr string) *ValidationError {
	switch val.Kind() {
	case reflect.String:
		max := parseInt(maxStr)
		if len(val.String()) > max {
			return &ValidationError{
				Field:   fieldName,
				Message: fmt.Sprintf("must be at most %d characters", max),
				Code:    "max_length",
			}
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		max := parseInt(maxStr)
		if val.Int() > int64(max) {
			return &ValidationError{
				Field:   fieldName,
				Message: fmt.Sprintf("must be at most %d", max),
				Code:    "max_value",
			}
		}
	case reflect.Slice:
		max := parseInt(maxStr)
		if val.Len() > max {
			return &ValidationError{
				Field:   fieldName,
				Message: fmt.Sprintf("must have at most %d items", max),
				Code:    "max_items",
			}
		}
	}
	return nil
}

func parseInt(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)

func isValidEmail(email string) bool {
	return emailRegex.MatchString(email)
}

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isValidUUID(uuid string) bool {
	return uuidRegex.MatchString(uuid)
}

// ============================================================================
// HTTP RESPONSE HELPERS
// ============================================================================

// RespondValidationError writes validation errors as JSON response
func RespondValidationError(w http.ResponseWriter, errors ValidationErrors) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error":  "validation failed",
		"errors": errors,
	})
}

package audit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
)

func TestLogger_Log(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := NewLogger(db)

	userID := uuid.New()
	resourceID := uuid.New()

	mock.ExpectExec("INSERT INTO audit_log").WillReturnResult(sqlmock.NewResult(1, 1))

	entry := Entry{
		UserID:        &userID,
		Action:        ActionLogin,
		ResourceType:  "user",
		ResourceID:    &resourceID,
		OldValues:     nil,
		NewValues:     map[string]string{"email": "test@test.com"},
		IPAddress:     "192.168.1.1",
		UserAgent:     "TestAgent/1.0",
		CorrelationID: "test-correlation-id",
		Metadata:      map[string]interface{}{"source": "test"},
	}

	err = logger.Log(context.Background(), entry)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestLogger_LogFromRequest(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	logger := NewLogger(db)

	mock.ExpectExec("INSERT INTO audit_log").WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest(http.MethodPost, "/test", nil)
	req.Header.Set("X-Forwarded-For", "10.0.0.1, 192.168.1.1")
	req.Header.Set("User-Agent", "TestBrowser/1.0")
	req.Header.Set("X-Correlation-ID", "req-123")

	resourceID := uuid.New()
	err = logger.LogFromRequest(req, ActionAssetCreate, "asset", &resourceID, nil, map[string]string{"name": "Test Asset"})
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestGetClientIP(t *testing.T) {
	tests := []struct {
		name     string
		headers  map[string]string
		remoteAddr string
		expected string
	}{
		{
			name:     "X-Forwarded-For single",
			headers:  map[string]string{"X-Forwarded-For": "10.0.0.1"},
			expected: "10.0.0.1",
		},
		{
			name:     "X-Forwarded-For multiple",
			headers:  map[string]string{"X-Forwarded-For": "10.0.0.1, 192.168.1.1"},
			expected: "10.0.0.1",
		},
		{
			name:     "X-Real-IP",
			headers:  map[string]string{"X-Real-IP": "172.16.0.1"},
			expected: "172.16.0.1",
		},
		{
			name:       "RemoteAddr with port",
			headers:    map[string]string{},
			remoteAddr: "192.168.1.100:54321",
			expected:   "192.168.1.100",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			if tt.remoteAddr != "" {
				req.RemoteAddr = tt.remoteAddr
			}

			ip := getClientIP(req)
			if ip != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, ip)
			}
		})
	}
}

func TestCorrelationMiddleware(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cid := GetCorrelationID(r.Context())
		if cid == "" {
			t.Error("expected correlation ID in context")
		}
		w.WriteHeader(http.StatusOK)
	})

	wrapped := CorrelationMiddleware(handler)

	// Test with existing correlation ID
	t.Run("existing correlation ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("X-Correlation-ID", "existing-id")
		rec := httptest.NewRecorder()

		wrapped.ServeHTTP(rec, req)

		if rec.Header().Get("X-Correlation-ID") != "existing-id" {
			t.Error("expected existing correlation ID to be preserved")
		}
	})

	// Test without correlation ID (should generate one)
	t.Run("generate correlation ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()

		wrapped.ServeHTTP(rec, req)

		cid := rec.Header().Get("X-Correlation-ID")
		if cid == "" {
			t.Error("expected correlation ID to be generated")
		}
		// Should be a valid UUID
		if _, err := uuid.Parse(cid); err != nil {
			t.Errorf("expected valid UUID, got %s", cid)
		}
	})
}

func TestGetCorrelationID_Empty(t *testing.T) {
	ctx := context.Background()
	cid := GetCorrelationID(ctx)
	if cid != "" {
		t.Errorf("expected empty string, got %s", cid)
	}
}

package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// ============================================================================
// AUDIT LOGGER - Immutable audit trail
// ============================================================================

type Action string

const (
	ActionLogin            Action = "LOGIN"
	ActionLogout           Action = "LOGOUT"
	ActionTokenRefresh     Action = "TOKEN_REFRESH"
	ActionInspectionCreate Action = "INSPECTION_CREATE"
	ActionInspectionUpdate Action = "INSPECTION_UPDATE"
	ActionInspectionSync   Action = "INSPECTION_SYNC"
	ActionTemplateCreate   Action = "TEMPLATE_CREATE"
	ActionTemplateUpdate   Action = "TEMPLATE_UPDATE"
	ActionTemplateArchive  Action = "TEMPLATE_ARCHIVE"
	ActionUserCreate       Action = "USER_CREATE"
	ActionUserUpdate       Action = "USER_UPDATE"
	ActionUserDeactivate   Action = "USER_DEACTIVATE"
	ActionAssetCreate      Action = "ASSET_CREATE"
	ActionAssetUpdate      Action = "ASSET_UPDATE"
)

type Entry struct {
	UserID        *uuid.UUID
	Action        Action
	ResourceType  string
	ResourceID    *uuid.UUID
	OldValues     interface{}
	NewValues     interface{}
	IPAddress     string
	UserAgent     string
	CorrelationID string
	Metadata      map[string]interface{}
}

type Logger struct {
	db *sql.DB
}

func NewLogger(db *sql.DB) *Logger {
	return &Logger{db: db}
}

// Log writes an audit entry to the database
func (l *Logger) Log(ctx context.Context, entry Entry) error {
	// Handle nil db gracefully (for testing)
	if l == nil || l.db == nil {
		return nil
	}

	var oldJSON, newJSON, metaJSON []byte
	var err error

	if entry.OldValues != nil {
		oldJSON, err = json.Marshal(entry.OldValues)
		if err != nil {
			return err
		}
	}

	if entry.NewValues != nil {
		newJSON, err = json.Marshal(entry.NewValues)
		if err != nil {
			return err
		}
	}

	if entry.Metadata != nil {
		metaJSON, err = json.Marshal(entry.Metadata)
		if err != nil {
			return err
		}
	}

	_, err = l.db.ExecContext(ctx, `
		INSERT INTO audit_log (
			user_id, action, resource_type, resource_id,
			old_values, new_values, ip_address, user_agent,
			correlation_id, metadata
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`,
		entry.UserID,
		entry.Action,
		entry.ResourceType,
		entry.ResourceID,
		oldJSON,
		newJSON,
		entry.IPAddress,
		entry.UserAgent,
		entry.CorrelationID,
		metaJSON,
	)

	return err
}

// LogFromRequest creates an audit entry with request context
func (l *Logger) LogFromRequest(r *http.Request, action Action, resourceType string, resourceID *uuid.UUID, oldValues, newValues interface{}) error {
	entry := Entry{
		Action:        action,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		OldValues:     oldValues,
		NewValues:     newValues,
		IPAddress:     getClientIP(r),
		UserAgent:     r.UserAgent(),
		CorrelationID: getCorrelationID(r),
	}

	// Extract user ID from context if available
	if userID, ok := r.Context().Value("user_id").(uuid.UUID); ok {
		entry.UserID = &userID
	}

	return l.Log(r.Context(), entry)
}

// ============================================================================
// HELPERS
// ============================================================================

func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header (for proxies)
	xff := r.Header.Get("X-Forwarded-For")
	if xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}

	// Check X-Real-IP header
	xri := r.Header.Get("X-Real-IP")
	if xri != "" {
		return xri
	}

	// Fall back to RemoteAddr
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func getCorrelationID(r *http.Request) string {
	// Check for existing correlation ID
	if cid := r.Header.Get("X-Correlation-ID"); cid != "" {
		return cid
	}
	if cid := r.Header.Get("X-Request-ID"); cid != "" {
		return cid
	}
	return ""
}

// ============================================================================
// CONTEXT KEY FOR CORRELATION ID
// ============================================================================

type contextKey string

const CorrelationIDKey contextKey = "correlation_id"

// CorrelationMiddleware adds a correlation ID to each request
func CorrelationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		correlationID := r.Header.Get("X-Correlation-ID")
		if correlationID == "" {
			correlationID = uuid.New().String()
		}

		// Add to response header
		w.Header().Set("X-Correlation-ID", correlationID)

		// Add to context
		ctx := context.WithValue(r.Context(), CorrelationIDKey, correlationID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetCorrelationID extracts correlation ID from context
func GetCorrelationID(ctx context.Context) string {
	if cid, ok := ctx.Value(CorrelationIDKey).(string); ok {
		return cid
	}
	return ""
}

package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// SLA ALERT HANDLER
// Detects SLA breaches and triggers notifications (email, webhook)
// ============================================================================

type AlertHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
	config      AlertConfig
}

type AlertConfig struct {
	WebhookURL    string
	EmailEndpoint string // External email service endpoint
	EmailAPIKey   string
	FromEmail     string
}

func NewAlertHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger, config AlertConfig) *AlertHandler {
	return &AlertHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
		config:      config,
	}
}

// SLAViolation represents an SLA breach
type SLAViolation struct {
	ID                 uuid.UUID `json:"id"`
	AssetID            uuid.UUID `json:"asset_id"`
	AssetName          string    `json:"asset_name"`
	AssetLocation      string    `json:"asset_location"`
	Criticality        string    `json:"criticality"`
	InspectionInterval int       `json:"inspection_interval_days"`
	LastInspection     *time.Time `json:"last_inspection"`
	DueDate            time.Time `json:"due_date"`
	DaysOverdue        int       `json:"days_overdue"`
	Severity           string    `json:"severity"` // WARNING, CRITICAL, SEVERE
}

// AlertSubscription represents a notification subscription
type AlertSubscription struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	AlertType   string    `json:"alert_type"` // SLA_VIOLATION, INSPECTION_FAILED, etc.
	Channel     string    `json:"channel"`    // EMAIL, WEBHOOK
	Destination string    `json:"destination"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

// ============================================================================
// GET /v1/alerts/sla-violations - List current SLA violations
// ============================================================================

func (h *AlertHandler) ListSLAViolations(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	// Query parameters
	severity := r.URL.Query().Get("severity") // WARNING, CRITICAL, SEVERE
	criticality := r.URL.Query().Get("criticality")

	violations, err := h.getSLAViolations(r.Context(), severity, criticality)
	if err != nil {
		h.logger.Error("failed to get SLA violations", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"violations": violations,
		"count":      len(violations),
		"generated":  time.Now().UTC(),
	})
}

func (h *AlertHandler) getSLAViolations(ctx context.Context, severity, criticality string) ([]SLAViolation, error) {
	query := `
		SELECT 
			a.id,
			a.name,
			COALESCE(CONCAT(a.location_lat::text, ', ', a.location_lng::text), 'N/A') as location,
			a.criticality,
			a.inspection_interval_days,
			MAX(i.completed_at) as last_inspection,
			COALESCE(MAX(i.completed_at), a.created_at) + (a.inspection_interval_days || ' days')::interval as due_date,
			EXTRACT(DAY FROM NOW() - (COALESCE(MAX(i.completed_at), a.created_at) + (a.inspection_interval_days || ' days')::interval))::int as days_overdue
		FROM assets a
		LEFT JOIN inspections i ON i.asset_id = a.id AND i.status = 'SYNCED'
		WHERE a.is_active = true
		GROUP BY a.id, a.name, a.location_lat, a.location_lng, a.criticality, a.inspection_interval_days, a.created_at
		HAVING COALESCE(MAX(i.completed_at), a.created_at) + (a.inspection_interval_days || ' days')::interval < NOW()
		ORDER BY days_overdue DESC
	`

	rows, err := h.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var violations []SLAViolation
	for rows.Next() {
		var v SLAViolation
		if err := rows.Scan(
			&v.AssetID, &v.AssetName, &v.AssetLocation, &v.Criticality,
			&v.InspectionInterval, &v.LastInspection, &v.DueDate, &v.DaysOverdue,
		); err != nil {
			return nil, err
		}

		v.ID = uuid.New() // Generate ID for this violation instance
		v.Severity = h.calculateSeverity(v.DaysOverdue, v.Criticality)

		// Apply filters
		if severity != "" && v.Severity != severity {
			continue
		}
		if criticality != "" && v.Criticality != criticality {
			continue
		}

		violations = append(violations, v)
	}

	return violations, rows.Err()
}

func (h *AlertHandler) calculateSeverity(daysOverdue int, criticality string) string {
	// Severity based on days overdue and asset criticality
	multiplier := 1
	switch criticality {
	case "CRITICAL":
		multiplier = 4
	case "HIGH":
		multiplier = 2
	case "MEDIUM":
		multiplier = 1
	case "LOW":
		multiplier = 1
	}

	score := daysOverdue * multiplier
	switch {
	case score >= 14:
		return "SEVERE"
	case score >= 7:
		return "CRITICAL"
	default:
		return "WARNING"
	}
}

// ============================================================================
// POST /v1/alerts/trigger - Manually trigger SLA alert check
// ============================================================================

type TriggerAlertRequest struct {
	Channel string `json:"channel"` // EMAIL, WEBHOOK, ALL
}

func (h *AlertHandler) TriggerAlerts(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	var req TriggerAlertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req.Channel = "ALL"
	}

	violations, err := h.getSLAViolations(r.Context(), "", "")
	if err != nil {
		h.logger.Error("failed to get SLA violations", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if len(violations) == 0 {
		h.respondJSON(w, http.StatusOK, map[string]interface{}{
			"message":    "no SLA violations found",
			"sent":       0,
			"violations": 0,
		})
		return
	}

	var webhookSent, emailSent int

	// Send webhook if configured
	if (req.Channel == "WEBHOOK" || req.Channel == "ALL") && h.config.WebhookURL != "" {
		if err := h.sendWebhook(violations); err != nil {
			h.logger.Error("webhook send failed", "error", err)
		} else {
			webhookSent = len(violations)
		}
	}

	// Send email if configured
	if (req.Channel == "EMAIL" || req.Channel == "ALL") && h.config.EmailEndpoint != "" {
		if err := h.sendEmailAlert(violations); err != nil {
			h.logger.Error("email send failed", "error", err)
		} else {
			emailSent = len(violations)
		}
	}

	// Audit the alert trigger
	userID, _ := auth.GetUserID(r.Context())
	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "ALERT_TRIGGERED",
		UserID:       &userID,
		ResourceType: "alert",
		Metadata: map[string]interface{}{
			"violations":   len(violations),
			"webhook_sent": webhookSent,
			"email_sent":   emailSent,
			"channel":      req.Channel,
		},
	})

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":      "alerts triggered",
		"violations":   len(violations),
		"webhook_sent": webhookSent,
		"email_sent":   emailSent,
	})
}

func (h *AlertHandler) sendWebhook(violations []SLAViolation) error {
	payload := map[string]interface{}{
		"event":      "sla_violations",
		"timestamp":  time.Now().UTC(),
		"count":      len(violations),
		"violations": violations,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, h.config.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}

	h.logger.Info("webhook sent", "violations", len(violations), "status", resp.StatusCode)
	return nil
}

func (h *AlertHandler) sendEmailAlert(violations []SLAViolation) error {
	// Build email content
	var severeCount, criticalCount, warningCount int
	for _, v := range violations {
		switch v.Severity {
		case "SEVERE":
			severeCount++
		case "CRITICAL":
			criticalCount++
		case "WARNING":
			warningCount++
		}
	}

	subject := fmt.Sprintf("SLA Alert: %d Violations Detected", len(violations))
	body := fmt.Sprintf(`
SLA Violation Alert

Summary:
- Severe: %d
- Critical: %d  
- Warning: %d
- Total: %d

Top Violations:
`, severeCount, criticalCount, warningCount, len(violations))

	// Add top 10 violations
	limit := 10
	if len(violations) < limit {
		limit = len(violations)
	}
	for i := 0; i < limit; i++ {
		v := violations[i]
		body += fmt.Sprintf("\n%d. %s (%s) - %d days overdue [%s]",
			i+1, v.AssetName, v.AssetLocation, v.DaysOverdue, v.Severity)
	}

	// Send via external email service (placeholder - implement based on your email provider)
	payload := map[string]interface{}{
		"from":    h.config.FromEmail,
		"to":      "alerts@company.com", // Would come from subscriptions
		"subject": subject,
		"text":    body,
	}

	payloadBytes, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, h.config.EmailEndpoint, bytes.NewReader(payloadBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+h.config.EmailAPIKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("email service returned status %d", resp.StatusCode)
	}

	h.logger.Info("email alert sent", "violations", len(violations))
	return nil
}

// ============================================================================
// GET /v1/alerts/subscriptions - List alert subscriptions
// ============================================================================

func (h *AlertHandler) ListSubscriptions(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, user_id, alert_type, channel, destination, is_active, created_at
		FROM alert_subscriptions
		WHERE is_active = true
		ORDER BY created_at DESC
	`)
	if err != nil {
		h.logger.Error("failed to list subscriptions", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	var subs []AlertSubscription
	for rows.Next() {
		var s AlertSubscription
		if err := rows.Scan(&s.ID, &s.UserID, &s.AlertType, &s.Channel, &s.Destination, &s.IsActive, &s.CreatedAt); err != nil {
			h.logger.Error("failed to scan subscription", "error", err)
			continue
		}
		subs = append(subs, s)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"subscriptions": subs,
		"count":         len(subs),
	})
}

// ============================================================================
// POST /v1/alerts/subscriptions - Create alert subscription
// ============================================================================

type CreateSubscriptionRequest struct {
	AlertType   string `json:"alert_type"`
	Channel     string `json:"channel"`
	Destination string `json:"destination"`
}

func (h *AlertHandler) CreateSubscription(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	var req CreateSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate
	if req.AlertType == "" || req.Channel == "" || req.Destination == "" {
		h.respondError(w, http.StatusBadRequest, "alert_type, channel, and destination required")
		return
	}

	validTypes := map[string]bool{"SLA_VIOLATION": true, "INSPECTION_FAILED": true, "SYSTEM_ERROR": true}
	if !validTypes[req.AlertType] {
		h.respondError(w, http.StatusBadRequest, "invalid alert_type")
		return
	}

	validChannels := map[string]bool{"EMAIL": true, "WEBHOOK": true}
	if !validChannels[req.Channel] {
		h.respondError(w, http.StatusBadRequest, "invalid channel")
		return
	}

	userID, _ := auth.GetUserID(r.Context())
	subID := uuid.New()

	_, err := h.db.ExecContext(r.Context(), `
		INSERT INTO alert_subscriptions (id, user_id, alert_type, channel, destination, is_active, created_at)
		VALUES ($1, $2, $3, $4, $5, true, NOW())
	`, subID, userID, req.AlertType, req.Channel, req.Destination)
	if err != nil {
		h.logger.Error("failed to create subscription", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "SUBSCRIPTION_CREATED",
		UserID:       &userID,
		ResourceType: "alert_subscription",
		ResourceID:   &subID,
		Metadata: map[string]interface{}{
			"alert_type":  req.AlertType,
			"channel":     req.Channel,
			"destination": req.Destination,
		},
	})

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"id":          subID,
		"alert_type":  req.AlertType,
		"channel":     req.Channel,
		"destination": req.Destination,
	})
}

// ============================================================================
// DELETE /v1/alerts/subscriptions/{id} - Delete subscription
// ============================================================================

func (h *AlertHandler) DeleteSubscription(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	idStr := chi.URLParam(r, "id")
	subID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid subscription ID")
		return
	}

	// Soft delete
	result, err := h.db.ExecContext(r.Context(), `
		UPDATE alert_subscriptions SET is_active = false WHERE id = $1
	`, subID)
	if err != nil {
		h.logger.Error("failed to delete subscription", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		h.respondError(w, http.StatusNotFound, "subscription not found")
		return
	}

	userID, _ := auth.GetUserID(r.Context())
	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "SUBSCRIPTION_DELETED",
		UserID:       &userID,
		ResourceType: "alert_subscription",
		ResourceID:   &subID,
	})

	w.WriteHeader(http.StatusNoContent)
}

// ============================================================================
// HELPERS
// ============================================================================

func (h *AlertHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *AlertHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

// LoadAlertConfigFromEnv loads alert configuration from environment
func LoadAlertConfigFromEnv() AlertConfig {
	return AlertConfig{
		WebhookURL:    os.Getenv("ALERT_WEBHOOK_URL"),
		EmailEndpoint: os.Getenv("ALERT_EMAIL_ENDPOINT"),
		EmailAPIKey:   os.Getenv("ALERT_EMAIL_API_KEY"),
		FromEmail:     getEnvDefault("ALERT_FROM_EMAIL", "alerts@field-inspection.local"),
	}
}

func getEnvDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

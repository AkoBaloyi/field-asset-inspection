package handler

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// TEMPLATE HANDLER - Inspection template management
// ============================================================================

type TemplateHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewTemplateHandler(db *sql.DB, logger *slog.Logger) *TemplateHandler {
	return &TemplateHandler{db: db, logger: logger}
}

// ============================================================================
// DTOs
// ============================================================================

type TemplateDTO struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name"`
	Description *string           `json:"description"`
	AssetType   *string           `json:"asset_type"`
	Criticality string            `json:"criticality"`
	Status      string            `json:"status"`
	Version     int               `json:"version"`
	Items       []TemplateItemDTO `json:"items"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type TemplateItemDTO struct {
	ID            uuid.UUID `json:"id"`
	CheckName     string    `json:"check_name"`
	Description   *string   `json:"description"`
	IsRequired    bool      `json:"is_required"`
	RequiresPhoto bool      `json:"requires_photo"`
	SortOrder     int       `json:"sort_order"`
}

type CreateTemplateRequest struct {
	Name        string            `json:"name"`
	Description *string           `json:"description"`
	AssetType   *string           `json:"asset_type"`
	Criticality string            `json:"criticality"`
	Items       []TemplateItemDTO `json:"items"`
}

// ============================================================================
// ENDPOINTS
// ============================================================================

// ListTemplates returns all active templates
// GET /templates
func (h *TemplateHandler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Filter by status (default: ACTIVE)
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "ACTIVE"
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT id, name, description, asset_type, criticality, status, version, created_at, updated_at
		FROM inspection_templates
		WHERE status = $1
		ORDER BY name ASC
	`, status)
	if err != nil {
		h.logger.Error("failed to query templates", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	var templates []TemplateDTO
	for rows.Next() {
		var t TemplateDTO
		if err := rows.Scan(
			&t.ID, &t.Name, &t.Description, &t.AssetType,
			&t.Criticality, &t.Status, &t.Version, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			continue
		}
		templates = append(templates, t)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"templates": templates,
		"count":     len(templates),
	})
}

// GetTemplate returns a single template with items
// GET /templates/{id}
func (h *TemplateHandler) GetTemplate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Extract ID from URL (assumes Chi router)
	idStr := r.PathValue("id")
	if idStr == "" {
		h.respondError(w, http.StatusBadRequest, "missing template id")
		return
	}

	templateID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid template id")
		return
	}

	// Get template
	var t TemplateDTO
	err = h.db.QueryRowContext(ctx, `
		SELECT id, name, description, asset_type, criticality, status, version, created_at, updated_at
		FROM inspection_templates
		WHERE id = $1
	`, templateID).Scan(
		&t.ID, &t.Name, &t.Description, &t.AssetType,
		&t.Criticality, &t.Status, &t.Version, &t.CreatedAt, &t.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "template not found")
		return
	}
	if err != nil {
		h.logger.Error("failed to query template", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Get items
	rows, err := h.db.QueryContext(ctx, `
		SELECT id, check_name, description, is_required, requires_photo, sort_order
		FROM template_items
		WHERE template_id = $1
		ORDER BY sort_order ASC
	`, templateID)
	if err != nil {
		h.logger.Error("failed to query template items", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	for rows.Next() {
		var item TemplateItemDTO
		if err := rows.Scan(
			&item.ID, &item.CheckName, &item.Description,
			&item.IsRequired, &item.RequiresPhoto, &item.SortOrder,
		); err != nil {
			continue
		}
		t.Items = append(t.Items, item)
	}

	h.respondJSON(w, http.StatusOK, t)
}

// CreateTemplate creates a new template (Admin only)
// POST /templates
func (h *TemplateHandler) CreateTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireRole(w, r, "ADMIN") {
		return
	}

	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)

	var req CreateTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" {
		h.respondError(w, http.StatusBadRequest, "name is required")
		return
	}

	if req.Criticality == "" {
		req.Criticality = "MEDIUM"
	}

	// Start transaction
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Insert template
	templateID := uuid.New()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO inspection_templates (id, name, description, asset_type, criticality, status, created_by)
		VALUES ($1, $2, $3, $4, $5, 'DRAFT', $6)
	`, templateID, req.Name, req.Description, req.AssetType, req.Criticality, userID)
	if err != nil {
		h.logger.Error("failed to create template", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create template")
		return
	}

	// Insert items
	for i, item := range req.Items {
		itemID := uuid.New()
		if item.ID != uuid.Nil {
			itemID = item.ID
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO template_items (id, template_id, check_name, description, is_required, requires_photo, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, itemID, templateID, item.CheckName, item.Description, item.IsRequired, item.RequiresPhoto, i)
		if err != nil {
			h.logger.Error("failed to create template item", "error", err)
			h.respondError(w, http.StatusInternalServerError, "failed to create template items")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"id":      templateID,
		"message": "template created",
	})
}

// ActivateTemplate activates a draft template (Admin only)
// POST /templates/{id}/activate
func (h *TemplateHandler) ActivateTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireRole(w, r, "ADMIN") {
		return
	}

	ctx := r.Context()

	idStr := r.PathValue("id")
	templateID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid template id")
		return
	}

	result, err := h.db.ExecContext(ctx, `
		UPDATE inspection_templates 
		SET status = 'ACTIVE', updated_at = NOW()
		WHERE id = $1 AND status = 'DRAFT'
	`, templateID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		h.respondError(w, http.StatusNotFound, "template not found or not in DRAFT status")
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "template activated"})
}

// ArchiveTemplate archives a template (Admin only)
// POST /templates/{id}/archive
func (h *TemplateHandler) ArchiveTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireRole(w, r, "ADMIN") {
		return
	}

	ctx := r.Context()

	idStr := r.PathValue("id")
	templateID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid template id")
		return
	}

	result, err := h.db.ExecContext(ctx, `
		UPDATE inspection_templates 
		SET status = 'ARCHIVED', updated_at = NOW()
		WHERE id = $1 AND status != 'ARCHIVED'
	`, templateID)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		h.respondError(w, http.StatusNotFound, "template not found or already archived")
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "template archived"})
}

// ============================================================================
// HELPERS
// ============================================================================

func (h *TemplateHandler) requireRole(w http.ResponseWriter, r *http.Request, roles ...string) bool {
	role, ok := auth.GetUserRole(r.Context())
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}

	for _, allowed := range roles {
		if role == allowed {
			return true
		}
	}

	h.respondError(w, http.StatusForbidden, "insufficient permissions")
	return false
}

func (h *TemplateHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *TemplateHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

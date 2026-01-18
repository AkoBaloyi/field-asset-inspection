package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// INSPECTION HANDLER - Individual inspection CRUD operations
// ============================================================================

type InspectionHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
}

func NewInspectionHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger) *InspectionHandler {
	return &InspectionHandler{db: db, logger: logger, auditLogger: auditLogger}
}

// Inspection DTOs
type InspectionResponse struct {
	ID                   uuid.UUID              `json:"id"`
	AssetID              uuid.UUID              `json:"asset_id"`
	TechnicianID         uuid.UUID              `json:"technician_id"`
	StartedAt            time.Time              `json:"started_at"`
	CompletedAt          *time.Time             `json:"completed_at,omitempty"`
	SyncedAt             *time.Time             `json:"synced_at,omitempty"`
	Status               string                 `json:"status"`
	SubmittedLocationLat *float64               `json:"submitted_location_lat,omitempty"`
	SubmittedLocationLng *float64               `json:"submitted_location_lng,omitempty"`
	TemplateID           *uuid.UUID             `json:"template_id,omitempty"`
	TemplateVersion      *int                   `json:"template_version,omitempty"`
	Items                []InspectionItemResponse `json:"items"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            time.Time              `json:"updated_at"`
}

type InspectionItemResponse struct {
	ID        uuid.UUID `json:"id"`
	CheckName string    `json:"check_name"`
	IsPass    *bool     `json:"is_pass"`
	Notes     *string   `json:"notes,omitempty"`
	PhotoURL  *string   `json:"photo_url,omitempty"`
	SortOrder int       `json:"sort_order"`
}

type InspectionListResponse struct {
	Inspections []InspectionResponse `json:"inspections"`
	Total       int                  `json:"total"`
	Page        int                  `json:"page"`
	PageSize    int                  `json:"page_size"`
}

// ListInspections handles GET /inspections
func (h *InspectionHandler) ListInspections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	// Parse query params
	query := r.URL.Query()
	status := query.Get("status")
	assetID := query.Get("asset_id")

	// Build query - RLS handles technician filtering at DB level
	sqlQuery := `
		SELECT i.id, i.asset_id, i.technician_id, i.started_at, i.completed_at,
		       i.synced_at, i.status, i.submitted_location_lat, i.submitted_location_lng,
		       i.template_id, i.template_version, i.created_at, i.updated_at
		FROM inspections i
		WHERE 1=1
	`
	args := []interface{}{}
	argIdx := 1

	// Technicians only see their own inspections
	if role == "TECHNICIAN" {
		sqlQuery += fmt.Sprintf(" AND i.technician_id = $%d", argIdx)
		args = append(args, userID)
		argIdx++
	}

	if status != "" {
		sqlQuery += fmt.Sprintf(" AND i.status = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}

	if assetID != "" {
		sqlQuery += fmt.Sprintf(" AND i.asset_id = $%d", argIdx)
		args = append(args, assetID)
		argIdx++
	}

	sqlQuery += " ORDER BY i.started_at DESC LIMIT 100"

	rows, err := h.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		h.logger.Error("failed to query inspections", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	inspections := []InspectionResponse{}
	for rows.Next() {
		var insp InspectionResponse
		err := rows.Scan(
			&insp.ID, &insp.AssetID, &insp.TechnicianID, &insp.StartedAt, &insp.CompletedAt,
			&insp.SyncedAt, &insp.Status, &insp.SubmittedLocationLat, &insp.SubmittedLocationLng,
			&insp.TemplateID, &insp.TemplateVersion, &insp.CreatedAt, &insp.UpdatedAt,
		)
		if err != nil {
			h.logger.Error("failed to scan inspection", "error", err)
			continue
		}
		inspections = append(inspections, insp)
	}

	h.respondJSON(w, http.StatusOK, InspectionListResponse{
		Inspections: inspections,
		Total:       len(inspections),
		Page:        1,
		PageSize:    100,
	})
}

// GetInspection handles GET /inspections/{id}
func (h *InspectionHandler) GetInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	idStr := chi.URLParam(r, "id")
	if idStr == "" {
		h.respondError(w, http.StatusBadRequest, "missing inspection id")
		return
	}

	inspectionID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Get inspection
	var insp InspectionResponse
	err = h.db.QueryRowContext(ctx, `
		SELECT id, asset_id, technician_id, started_at, completed_at,
		       synced_at, status, submitted_location_lat, submitted_location_lng,
		       template_id, template_version, created_at, updated_at
		FROM inspections WHERE id = $1
	`, inspectionID).Scan(
		&insp.ID, &insp.AssetID, &insp.TechnicianID, &insp.StartedAt, &insp.CompletedAt,
		&insp.SyncedAt, &insp.Status, &insp.SubmittedLocationLat, &insp.SubmittedLocationLng,
		&insp.TemplateID, &insp.TemplateVersion, &insp.CreatedAt, &insp.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "inspection not found")
		return
	}
	if err != nil {
		h.logger.Error("failed to get inspection", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Authorization check - technicians can only see their own
	if role == "TECHNICIAN" && insp.TechnicianID != userID {
		h.respondError(w, http.StatusForbidden, "access denied")
		return
	}

	// Get items
	rows, err := h.db.QueryContext(ctx, `
		SELECT id, check_name, is_pass, notes, photo_url, sort_order
		FROM inspection_items
		WHERE inspection_id = $1
		ORDER BY sort_order ASC
	`, inspectionID)
	if err != nil {
		h.logger.Error("failed to get inspection items", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	for rows.Next() {
		var item InspectionItemResponse
		if err := rows.Scan(&item.ID, &item.CheckName, &item.IsPass, &item.Notes, &item.PhotoURL, &item.SortOrder); err != nil {
			continue
		}
		insp.Items = append(insp.Items, item)
	}

	h.respondJSON(w, http.StatusOK, insp)
}


// GetInspectionsByAsset handles GET /assets/{id}/inspections
func (h *InspectionHandler) GetInspectionsByAsset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := chi.URLParam(r, "id")
	assetID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid asset id")
		return
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT i.id, i.asset_id, i.technician_id, i.started_at, i.completed_at,
		       i.synced_at, i.status, i.submitted_location_lat, i.submitted_location_lng,
		       i.template_id, i.template_version, i.created_at, i.updated_at,
		       u.email as technician_email
		FROM inspections i
		JOIN users u ON i.technician_id = u.id
		WHERE i.asset_id = $1
		ORDER BY i.started_at DESC
		LIMIT 50
	`, assetID)
	if err != nil {
		h.logger.Error("failed to query inspections", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type InspectionWithTech struct {
		InspectionResponse
		TechnicianEmail string `json:"technician_email"`
	}

	inspections := []InspectionWithTech{}
	for rows.Next() {
		var insp InspectionWithTech
		err := rows.Scan(
			&insp.ID, &insp.AssetID, &insp.TechnicianID, &insp.StartedAt, &insp.CompletedAt,
			&insp.SyncedAt, &insp.Status, &insp.SubmittedLocationLat, &insp.SubmittedLocationLng,
			&insp.TemplateID, &insp.TemplateVersion, &insp.CreatedAt, &insp.UpdatedAt,
			&insp.TechnicianEmail,
		)
		if err != nil {
			continue
		}
		inspections = append(inspections, insp)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"inspections": inspections,
		"asset_id":    assetID,
		"count":       len(inspections),
	})
}

func (h *InspectionHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *InspectionHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

// ============================================================================
// CREATE INSPECTION - POST /v1/inspections
// ============================================================================

type CreateInspectionRequest struct {
	ID                   *uuid.UUID                   `json:"id,omitempty"` // Client can provide UUID
	AssetID              uuid.UUID                    `json:"asset_id"`
	TechnicianID         *uuid.UUID                   `json:"technician_id,omitempty"` // Admin can assign
	TemplateID           *uuid.UUID                   `json:"template_id,omitempty"`
	StartedAt            *time.Time                   `json:"started_at,omitempty"`
	SubmittedLocationLat *float64                     `json:"submitted_location_lat,omitempty"`
	SubmittedLocationLng *float64                     `json:"submitted_location_lng,omitempty"`
	Items                []CreateInspectionItemRequest `json:"items,omitempty"`
}

type CreateInspectionItemRequest struct {
	ID        *uuid.UUID `json:"id,omitempty"`
	CheckName string     `json:"check_name"`
	IsPass    *bool      `json:"is_pass,omitempty"`
	Notes     *string    `json:"notes,omitempty"`
	SortOrder int        `json:"sort_order"`
}

func (h *InspectionHandler) CreateInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	var req CreateInspectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate asset exists
	var assetExists bool
	h.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM assets WHERE id = $1 AND is_active = true)", req.AssetID).Scan(&assetExists)
	if !assetExists {
		h.respondError(w, http.StatusBadRequest, "asset not found or inactive")
		return
	}

	// Determine technician
	technicianID := userID
	if req.TechnicianID != nil {
		if role != "ADMIN" {
			h.respondError(w, http.StatusForbidden, "only admins can assign inspections to other technicians")
			return
		}
		// Verify technician exists
		var techExists bool
		h.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE id = $1 AND is_active = true)", req.TechnicianID).Scan(&techExists)
		if !techExists {
			h.respondError(w, http.StatusBadRequest, "technician not found or inactive")
			return
		}
		technicianID = *req.TechnicianID
	}

	// Generate or use provided ID
	inspectionID := uuid.New()
	if req.ID != nil {
		inspectionID = *req.ID
	}

	// Default started_at to now
	startedAt := time.Now()
	if req.StartedAt != nil {
		startedAt = *req.StartedAt
	}

	// Get template version if template specified
	var templateVersion *int
	if req.TemplateID != nil {
		var version int
		err := h.db.QueryRowContext(ctx,
			"SELECT version FROM inspection_templates WHERE id = $1 AND status = 'ACTIVE'",
			req.TemplateID,
		).Scan(&version)
		if err == sql.ErrNoRows {
			h.respondError(w, http.StatusBadRequest, "template not found or not active")
			return
		}
		if err != nil {
			h.respondError(w, http.StatusInternalServerError, "database error")
			return
		}
		templateVersion = &version
	}

	// Validate coordinates
	if req.SubmittedLocationLat != nil {
		if *req.SubmittedLocationLat < -90 || *req.SubmittedLocationLat > 90 {
			h.respondError(w, http.StatusBadRequest, "invalid latitude")
			return
		}
	}
	if req.SubmittedLocationLng != nil {
		if *req.SubmittedLocationLng < -180 || *req.SubmittedLocationLng > 180 {
			h.respondError(w, http.StatusBadRequest, "invalid longitude")
			return
		}
	}

	// Start transaction
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Insert inspection
	_, err = tx.ExecContext(ctx, `
		INSERT INTO inspections (
			id, asset_id, technician_id, started_at, status,
			submitted_location_lat, submitted_location_lng,
			template_id, template_version, created_by, version
		) VALUES ($1, $2, $3, $4, 'DRAFT', $5, $6, $7, $8, $9, 1)
	`,
		inspectionID, req.AssetID, technicianID, startedAt,
		req.SubmittedLocationLat, req.SubmittedLocationLng,
		req.TemplateID, templateVersion, userID,
	)
	if err != nil {
		h.logger.Error("failed to create inspection", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create inspection")
		return
	}

	// Insert items if provided
	for i, item := range req.Items {
		itemID := uuid.New()
		if item.ID != nil {
			itemID = *item.ID
		}
		sortOrder := item.SortOrder
		if sortOrder == 0 {
			sortOrder = i
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO inspection_items (id, inspection_id, check_name, is_pass, notes, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, itemID, inspectionID, item.CheckName, item.IsPass, item.Notes, sortOrder)
		if err != nil {
			h.logger.Error("failed to create inspection item", "error", err)
			h.respondError(w, http.StatusInternalServerError, "failed to create inspection items")
			return
		}
	}

	// If template specified but no items provided, copy from template
	if req.TemplateID != nil && len(req.Items) == 0 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO inspection_items (id, inspection_id, check_name, notes, sort_order)
			SELECT gen_random_uuid(), $1, check_name, description, sort_order
			FROM template_items WHERE template_id = $2
			ORDER BY sort_order
		`, inspectionID, req.TemplateID)
		if err != nil {
			h.logger.Error("failed to copy template items", "error", err)
		}
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	// Audit log
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       audit.ActionInspectionCreate,
			ResourceType: "inspection",
			ResourceID:   &inspectionID,
			NewValues: map[string]interface{}{
				"asset_id":      req.AssetID,
				"technician_id": technicianID,
				"template_id":   req.TemplateID,
			},
		})
	}

	h.logger.Info("inspection created", "id", inspectionID, "by", userID)

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"id":      inspectionID,
		"message": "inspection created",
	})
}

// ============================================================================
// UPDATE INSPECTION - PATCH /v1/inspections/{id}
// ============================================================================

type UpdateInspectionRequest struct {
	Status               *string    `json:"status,omitempty"`
	CompletedAt          *time.Time `json:"completed_at,omitempty"`
	SubmittedLocationLat *float64   `json:"submitted_location_lat,omitempty"`
	SubmittedLocationLng *float64   `json:"submitted_location_lng,omitempty"`
	Items                []UpdateInspectionItemRequest `json:"items,omitempty"`
}

type UpdateInspectionItemRequest struct {
	ID     uuid.UUID `json:"id"`
	IsPass *bool     `json:"is_pass,omitempty"`
	Notes  *string   `json:"notes,omitempty"`
}

func (h *InspectionHandler) UpdateInspection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	idStr := chi.URLParam(r, "id")
	inspectionID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection id")
		return
	}

	// Get current inspection
	var technicianID uuid.UUID
	var currentStatus string
	var currentVersion int
	err = h.db.QueryRowContext(ctx, `
		SELECT technician_id, status, version FROM inspections WHERE id = $1
	`, inspectionID).Scan(&technicianID, &currentStatus, &currentVersion)
	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "inspection not found")
		return
	}
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Authorization: technicians can only edit their own, admins can edit any
	if role == "TECHNICIAN" && technicianID != userID {
		h.respondError(w, http.StatusForbidden, "cannot edit another technician's inspection")
		return
	}

	// Cannot edit SYNCED inspections
	if currentStatus == "SYNCED" {
		h.respondError(w, http.StatusConflict, "cannot edit synced inspection")
		return
	}

	var req UpdateInspectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Start transaction
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback()

	// Build update query
	updates := []string{"updated_at = NOW()", fmt.Sprintf("version = %d", currentVersion+1), "last_modified_by = $1"}
	args := []interface{}{userID}
	argIdx := 2

	if req.Status != nil {
		validStatuses := map[string]bool{"DRAFT": true, "COMPLETED": true}
		if !validStatuses[*req.Status] {
			h.respondError(w, http.StatusBadRequest, "invalid status (must be DRAFT or COMPLETED)")
			return
		}
		updates = append(updates, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, *req.Status)
		argIdx++

		// Auto-set completed_at when completing
		if *req.Status == "COMPLETED" && req.CompletedAt == nil {
			now := time.Now()
			req.CompletedAt = &now
		}
	}

	if req.CompletedAt != nil {
		updates = append(updates, fmt.Sprintf("completed_at = $%d", argIdx))
		args = append(args, *req.CompletedAt)
		argIdx++
	}

	if req.SubmittedLocationLat != nil {
		if *req.SubmittedLocationLat < -90 || *req.SubmittedLocationLat > 90 {
			h.respondError(w, http.StatusBadRequest, "invalid latitude")
			return
		}
		updates = append(updates, fmt.Sprintf("submitted_location_lat = $%d", argIdx))
		args = append(args, *req.SubmittedLocationLat)
		argIdx++
	}

	if req.SubmittedLocationLng != nil {
		if *req.SubmittedLocationLng < -180 || *req.SubmittedLocationLng > 180 {
			h.respondError(w, http.StatusBadRequest, "invalid longitude")
			return
		}
		updates = append(updates, fmt.Sprintf("submitted_location_lng = $%d", argIdx))
		args = append(args, *req.SubmittedLocationLng)
		argIdx++
	}

	args = append(args, inspectionID)
	query := fmt.Sprintf("UPDATE inspections SET %s WHERE id = $%d",
		join(updates, ", "), argIdx)

	_, err = tx.ExecContext(ctx, query, args...)
	if err != nil {
		h.logger.Error("failed to update inspection", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to update inspection")
		return
	}

	// Update items if provided
	for _, item := range req.Items {
		itemUpdates := []string{"updated_at = NOW()"}
		itemArgs := []interface{}{}
		itemArgIdx := 1

		if item.IsPass != nil {
			itemUpdates = append(itemUpdates, fmt.Sprintf("is_pass = $%d", itemArgIdx))
			itemArgs = append(itemArgs, *item.IsPass)
			itemArgIdx++
		}
		if item.Notes != nil {
			itemUpdates = append(itemUpdates, fmt.Sprintf("notes = $%d", itemArgIdx))
			itemArgs = append(itemArgs, *item.Notes)
			itemArgIdx++
		}

		if len(itemArgs) > 0 {
			itemArgs = append(itemArgs, item.ID, inspectionID)
			itemQuery := fmt.Sprintf("UPDATE inspection_items SET %s WHERE id = $%d AND inspection_id = $%d",
				join(itemUpdates, ", "), itemArgIdx, itemArgIdx+1)
			tx.ExecContext(ctx, itemQuery, itemArgs...)
		}
	}

	if err := tx.Commit(); err != nil {
		h.respondError(w, http.StatusInternalServerError, "failed to commit")
		return
	}

	// Audit log
	if h.auditLogger != nil {
		h.auditLogger.Log(ctx, audit.Entry{
			UserID:       &userID,
			Action:       audit.ActionInspectionUpdate,
			ResourceType: "inspection",
			ResourceID:   &inspectionID,
			NewValues:    req,
		})
	}

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "inspection updated"})
}

func join(strs []string, sep string) string {
	result := ""
	for i, s := range strs {
		if i > 0 {
			result += sep
		}
		result += s
	}
	return result
}

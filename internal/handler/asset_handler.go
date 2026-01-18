package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// ASSET HANDLER - CRUD operations for field assets
// ============================================================================

type AssetHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewAssetHandler(db *sql.DB, logger *slog.Logger) *AssetHandler {
	return &AssetHandler{db: db, logger: logger}
}

// Asset DTOs
type AssetDTO struct {
	ID           uuid.UUID `json:"id"`
	SerialNumber string    `json:"serial_number"`
	Name         string    `json:"name"`
	LocationLat  *float64  `json:"location_lat,omitempty"`
	LocationLng  *float64  `json:"location_lng,omitempty"`
	Criticality  string    `json:"criticality"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    string    `json:"created_at,omitempty"`
	UpdatedAt    string    `json:"updated_at,omitempty"`
}

type CreateAssetRequest struct {
	SerialNumber string   `json:"serial_number"`
	Name         string   `json:"name"`
	LocationLat  *float64 `json:"location_lat,omitempty"`
	LocationLng  *float64 `json:"location_lng,omitempty"`
	Criticality  string   `json:"criticality"`
}

type UpdateAssetRequest struct {
	Name        *string  `json:"name,omitempty"`
	LocationLat *float64 `json:"location_lat,omitempty"`
	LocationLng *float64 `json:"location_lng,omitempty"`
	Criticality *string  `json:"criticality,omitempty"`
	IsActive    *bool    `json:"is_active,omitempty"`
}

type AssetListResponse struct {
	Assets     []AssetDTO `json:"assets"`
	Total      int        `json:"total"`
	Page       int        `json:"page"`
	PageSize   int        `json:"page_size"`
	TotalPages int        `json:"total_pages"`
}

// ListAssets handles GET /assets
func (h *AssetHandler) ListAssets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx := r.Context()

	// Parse query params
	query := r.URL.Query()
	criticality := query.Get("criticality")
	activeOnly := query.Get("active") != "false"
	search := query.Get("search")

	// Build query
	sqlQuery := `
		SELECT id, serial_number, name, location_lat, location_lng, 
		       criticality, is_active, created_at, updated_at
		FROM assets
		WHERE 1=1
	`
	args := []interface{}{}
	argIdx := 1

	if activeOnly {
		sqlQuery += " AND is_active = true"
	}

	if criticality != "" {
		sqlQuery += fmt.Sprintf(" AND criticality = $%d", argIdx)
		args = append(args, strings.ToUpper(criticality))
		argIdx++
	}

	if search != "" {
		sqlQuery += fmt.Sprintf(" AND (name ILIKE $%d OR serial_number ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+search+"%")
		argIdx++
	}

	sqlQuery += " ORDER BY criticality DESC, name ASC"

	rows, err := h.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		h.logger.Error("failed to query assets", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to fetch assets")
		return
	}
	defer rows.Close()

	assets := []AssetDTO{}
	for rows.Next() {
		var a AssetDTO
		var createdAt, updatedAt sql.NullTime
		err := rows.Scan(
			&a.ID, &a.SerialNumber, &a.Name, &a.LocationLat, &a.LocationLng,
			&a.Criticality, &a.IsActive, &createdAt, &updatedAt,
		)
		if err != nil {
			h.logger.Error("failed to scan asset", "error", err)
			continue
		}
		if createdAt.Valid {
			a.CreatedAt = createdAt.Time.Format("2006-01-02T15:04:05Z")
		}
		if updatedAt.Valid {
			a.UpdatedAt = updatedAt.Time.Format("2006-01-02T15:04:05Z")
		}
		assets = append(assets, a)
	}

	h.respondJSON(w, http.StatusOK, AssetListResponse{
		Assets:   assets,
		Total:    len(assets),
		Page:     1,
		PageSize: len(assets),
	})
}

// GetAsset handles GET /assets/{id}
func (h *AssetHandler) GetAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Extract ID from path (assumes /assets/{id} routing)
	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 3 {
		h.respondError(w, http.StatusBadRequest, "missing asset ID")
		return
	}
	
	idStr := pathParts[len(pathParts)-1]
	id, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid asset ID")
		return
	}

	ctx := r.Context()

	var a AssetDTO
	var createdAt, updatedAt sql.NullTime
	err = h.db.QueryRowContext(ctx, `
		SELECT id, serial_number, name, location_lat, location_lng,
		       criticality, is_active, created_at, updated_at
		FROM assets WHERE id = $1
	`, id).Scan(
		&a.ID, &a.SerialNumber, &a.Name, &a.LocationLat, &a.LocationLng,
		&a.Criticality, &a.IsActive, &createdAt, &updatedAt,
	)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "asset not found")
		return
	}
	if err != nil {
		h.logger.Error("failed to get asset", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to fetch asset")
		return
	}

	if createdAt.Valid {
		a.CreatedAt = createdAt.Time.Format("2006-01-02T15:04:05Z")
	}
	if updatedAt.Valid {
		a.UpdatedAt = updatedAt.Time.Format("2006-01-02T15:04:05Z")
	}

	h.respondJSON(w, http.StatusOK, a)
}

// CreateAsset handles POST /assets (Admin only)
func (h *AssetHandler) CreateAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Check admin role
	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	var req CreateAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	defer r.Body.Close()

	// Validate
	if req.SerialNumber == "" || req.Name == "" {
		h.respondError(w, http.StatusBadRequest, "serial_number and name required")
		return
	}

	validCriticality := map[string]bool{"LOW": true, "MEDIUM": true, "HIGH": true, "CRITICAL": true}
	if !validCriticality[strings.ToUpper(req.Criticality)] {
		req.Criticality = "MEDIUM"
	}

	ctx := r.Context()
	id := uuid.New()

	_, err := h.db.ExecContext(ctx, `
		INSERT INTO assets (id, serial_number, name, location_lat, location_lng, criticality, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, true)
	`, id, req.SerialNumber, req.Name, req.LocationLat, req.LocationLng, strings.ToUpper(req.Criticality))

	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			h.respondError(w, http.StatusConflict, "serial number already exists")
			return
		}
		h.logger.Error("failed to create asset", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to create asset")
		return
	}

	h.logger.Info("asset created", "id", id, "serial", req.SerialNumber)

	h.respondJSON(w, http.StatusCreated, map[string]interface{}{
		"id":      id,
		"message": "asset created",
	})
}

// UpdateAsset handles PUT /assets/{id} (Admin only)
func (h *AssetHandler) UpdateAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPatch {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 3 {
		h.respondError(w, http.StatusBadRequest, "missing asset ID")
		return
	}
	
	idStr := pathParts[len(pathParts)-1]
	id, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid asset ID")
		return
	}

	var req UpdateAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	defer r.Body.Close()

	ctx := r.Context()

	// Build dynamic update
	updates := []string{}
	args := []interface{}{}
	argIdx := 1

	if req.Name != nil {
		updates = append(updates, fmt.Sprintf("name = $%d", argIdx))
		args = append(args, *req.Name)
		argIdx++
	}
	if req.LocationLat != nil {
		updates = append(updates, fmt.Sprintf("location_lat = $%d", argIdx))
		args = append(args, *req.LocationLat)
		argIdx++
	}
	if req.LocationLng != nil {
		updates = append(updates, fmt.Sprintf("location_lng = $%d", argIdx))
		args = append(args, *req.LocationLng)
		argIdx++
	}
	if req.Criticality != nil {
		updates = append(updates, fmt.Sprintf("criticality = $%d", argIdx))
		args = append(args, strings.ToUpper(*req.Criticality))
		argIdx++
	}
	if req.IsActive != nil {
		updates = append(updates, fmt.Sprintf("is_active = $%d", argIdx))
		args = append(args, *req.IsActive)
		argIdx++
	}

	if len(updates) == 0 {
		h.respondError(w, http.StatusBadRequest, "no fields to update")
		return
	}

	updates = append(updates, "updated_at = NOW()")
	args = append(args, id)

	query := fmt.Sprintf("UPDATE assets SET %s WHERE id = $%d", strings.Join(updates, ", "), argIdx)

	result, err := h.db.ExecContext(ctx, query, args...)
	if err != nil {
		h.logger.Error("failed to update asset", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to update asset")
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		h.respondError(w, http.StatusNotFound, "asset not found")
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]string{"message": "asset updated"})
}

// DeleteAsset handles DELETE /assets/{id} (Admin only - soft delete)
func (h *AssetHandler) DeleteAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	pathParts := strings.Split(r.URL.Path, "/")
	idStr := pathParts[len(pathParts)-1]
	id, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid asset ID")
		return
	}

	ctx := r.Context()

	// Soft delete - set is_active = false
	result, err := h.db.ExecContext(ctx, 
		"UPDATE assets SET is_active = false, updated_at = NOW() WHERE id = $1", id)
	if err != nil {
		h.logger.Error("failed to delete asset", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to delete asset")
		return
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		h.respondError(w, http.StatusNotFound, "asset not found")
		return
	}

	h.logger.Info("asset deactivated", "id", id)
	h.respondJSON(w, http.StatusOK, map[string]string{"message": "asset deactivated"})
}

func (h *AssetHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *AssetHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

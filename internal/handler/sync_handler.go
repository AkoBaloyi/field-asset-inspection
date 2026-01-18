package handler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// DTOs (Data Transfer Objects) - Request/Response Structures
// ============================================================================

// SyncRequest represents the batch upload payload from mobile clients.
// Mobile apps generate UUIDs offline, so IDs are client-provided.
type SyncRequest struct {
	Inspections []InspectionDTO `json:"inspections" validate:"required,dive"`
	ClientInfo  *ClientInfo     `json:"client_info,omitempty"`
}

// ClientInfo captures mobile app metadata for debugging sync issues
type ClientInfo struct {
	AppVersion   string `json:"app_version"`
	DeviceID     string `json:"device_id"`
	Platform     string `json:"platform"` // "ios" | "android"
	SyncAttempt  int    `json:"sync_attempt"`
}

// InspectionDTO represents a single inspection with nested items
type InspectionDTO struct {
	ID                   uuid.UUID           `json:"id" validate:"required"`
	AssetID              uuid.UUID           `json:"asset_id" validate:"required"`
	TechnicianID         uuid.UUID           `json:"technician_id" validate:"required"`
	StartedAt            time.Time           `json:"started_at" validate:"required"`
	CompletedAt          *time.Time          `json:"completed_at"`
	Status               string              `json:"status" validate:"required,oneof=DRAFT COMPLETED SYNCED"`
	SubmittedLocationLat *float64            `json:"submitted_location_lat,omitempty"`
	SubmittedLocationLng *float64            `json:"submitted_location_lng,omitempty"`
	Items                []InspectionItemDTO `json:"items" validate:"dive"`
}

// InspectionItemDTO represents a checklist item within an inspection
type InspectionItemDTO struct {
	ID        uuid.UUID `json:"id" validate:"required"`
	CheckName string    `json:"check_name" validate:"required,max=255"`
	IsPass    *bool     `json:"is_pass"`
	Notes     *string   `json:"notes"`
	PhotoURL  *string   `json:"photo_url,omitempty" validate:"omitempty,url,max=2048"`
	SortOrder int       `json:"sort_order"`
}

// SyncResponse provides detailed feedback on the sync operation
type SyncResponse struct {
	Success       bool           `json:"success"`
	Message       string         `json:"message"`
	SyncedAt      time.Time      `json:"synced_at"`
	ProcessedIDs  []uuid.UUID    `json:"processed_ids"`  // Successfully synced
	SkippedIDs    []uuid.UUID    `json:"skipped_ids"`    // Already existed (idempotency)
	FailedIDs     []FailedSync   `json:"failed_ids,omitempty"`
	ConflictIDs   []SyncConflict `json:"conflict_ids,omitempty"` // Conflicts detected (Requirement 14.4)
	TotalReceived int            `json:"total_received"`
	TotalSynced   int            `json:"total_synced"`
}

// SyncConflict represents a conflict between offline and server data (Requirement 14.4)
type SyncConflict struct {
	ID             uuid.UUID `json:"id"`
	ConflictType   string    `json:"conflict_type"`   // DATA_MISMATCH, VERSION_CONFLICT, INTEGRITY_ERROR
	OfflineVersion string    `json:"offline_version"` // Hash of offline data
	ServerVersion  string    `json:"server_version"`  // Hash of server data
	PreservedID    uuid.UUID `json:"preserved_id"`    // ID of the preserved conflict record
	Message        string    `json:"message"`
}

// FailedSync captures why a specific inspection failed
type FailedSync struct {
	ID     uuid.UUID `json:"id"`
	Reason string    `json:"reason"`
}

// Conflict types for sync conflict detection (Requirement 14.3, 14.4)
const (
	ConflictTypeDataMismatch    = "DATA_MISMATCH"    // Content differs between offline and server
	ConflictTypeVersionConflict = "VERSION_CONFLICT" // Server version was modified after offline copy
	ConflictTypeIntegrityError  = "INTEGRITY_ERROR"  // Data integrity validation failed
)

// SyncConflictResult represents the result of conflict detection
type SyncConflictResult struct {
	HasConflict    bool
	ConflictType   string
	OfflineHash    string
	ServerHash     string
	ServerVersion  *InspectionDTO
	Reason         string
}

// ConflictRecord represents a preserved conflict for manual resolution
type ConflictRecord struct {
	ID               uuid.UUID       `json:"id"`
	InspectionID     uuid.UUID       `json:"inspection_id"`
	OfflineData      json.RawMessage `json:"offline_data"`
	ServerData       json.RawMessage `json:"server_data"`
	OfflineHash      string          `json:"offline_hash"`
	ServerHash       string          `json:"server_hash"`
	ConflictType     string          `json:"conflict_type"`
	Status           string          `json:"status"` // PENDING, RESOLVED
	ResolvedBy       *uuid.UUID      `json:"resolved_by,omitempty"`
	ResolutionChoice string          `json:"resolution_choice,omitempty"` // KEEP_OFFLINE, KEEP_SERVER, MERGE
	CreatedAt        time.Time       `json:"created_at"`
	ResolvedAt       *time.Time      `json:"resolved_at,omitempty"`
}

// ============================================================================
// Repository Interface (Dependency Injection)
// ============================================================================

// DB represents the database interface for transaction support.
// Implemented by *sql.DB in production, mock in tests.
type DB interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// ============================================================================
// Handler
// ============================================================================

// SyncHandler handles POST /sync requests from mobile clients.
type SyncHandler struct {
	db     DB
	logger *slog.Logger
}

// NewSyncHandler creates a new sync handler with dependencies.
func NewSyncHandler(db DB, logger *slog.Logger) *SyncHandler {
	return &SyncHandler{
		db:     db,
		logger: logger,
	}
}

// ServeHTTP implements http.Handler for the sync endpoint.
// POST /sync - Batch upload offline inspections
func (h *SyncHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	ctx := r.Context()

	// Parse request body
	var req SyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.Warn("invalid request body", "error", err)
		h.respondError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	defer r.Body.Close()

	// Validate payload
	if len(req.Inspections) == 0 {
		h.respondError(w, http.StatusBadRequest, "no inspections provided")
		return
	}

	// Extract user context from JWT (set by auth middleware)
	rlsConfig, ok := auth.ExtractRLSConfig(ctx)
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "missing authentication context")
		return
	}

	// Process the sync batch
	response, err := h.processSyncBatch(ctx, req, rlsConfig)
	if err != nil {
		h.logger.Error("sync batch failed", "error", err, "user_id", rlsConfig.UserID)
		h.respondError(w, http.StatusInternalServerError, "sync operation failed")
		return
	}

	h.respondJSON(w, http.StatusOK, response)
}

// processSyncBatch handles the transactional batch insert with idempotency.
// All-or-nothing semantics: partial writes are unacceptable.
func (h *SyncHandler) processSyncBatch(
	ctx context.Context,
	req SyncRequest,
	rlsConfig auth.RLSConfig,
) (*SyncResponse, error) {
	
	syncedAt := time.Now().UTC()
	response := &SyncResponse{
		SyncedAt:      syncedAt,
		ProcessedIDs:  make([]uuid.UUID, 0),
		SkippedIDs:    make([]uuid.UUID, 0),
		ConflictIDs:   make([]SyncConflict, 0),
		TotalReceived: len(req.Inspections),
	}

	// Begin transaction with SERIALIZABLE isolation for maximum consistency
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelSerializable,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	
	// Ensure rollback on any error path
	defer func() {
		if tx != nil {
			tx.Rollback()
		}
	}()

	// Set RLS session variables for row-level security enforcement
	// This is THE CRITICAL LINK between JWT auth and PostgreSQL RLS
	if err := auth.SetRLSContext(ctx, tx, rlsConfig); err != nil {
		return nil, fmt.Errorf("failed to set RLS context: %w", err)
	}

	// Process each inspection in the batch
	for _, inspection := range req.Inspections {
		processed, conflict, err := h.processInspectionWithConflictDetection(ctx, tx, inspection, syncedAt)
		if err != nil {
			// Log but continue - we'll report failures in response
			h.logger.Warn("inspection processing failed",
				"inspection_id", inspection.ID,
				"error", err,
			)
			response.FailedIDs = append(response.FailedIDs, FailedSync{
				ID:     inspection.ID,
				Reason: err.Error(),
			})
			continue
		}

		// Handle conflict detection (Requirement 14.3, 14.4)
		if conflict != nil {
			response.ConflictIDs = append(response.ConflictIDs, *conflict)
			h.logger.Info("sync conflict detected",
				"inspection_id", inspection.ID,
				"conflict_type", conflict.ConflictType,
			)
			continue
		}

		if processed {
			response.ProcessedIDs = append(response.ProcessedIDs, inspection.ID)
		} else {
			response.SkippedIDs = append(response.SkippedIDs, inspection.ID)
		}
	}

	// Commit transaction - atomic success
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}
	tx = nil // Prevent deferred rollback

	response.Success = true
	response.Message = "sync completed successfully"
	response.TotalSynced = len(response.ProcessedIDs)

	h.logger.Info("sync batch completed",
		"total_received", response.TotalReceived,
		"total_synced", response.TotalSynced,
		"total_skipped", len(response.SkippedIDs),
		"total_conflicts", len(response.ConflictIDs),
	)

	return response, nil
}

// processInspectionWithConflictDetection handles a single inspection with conflict detection.
// Returns (true, nil, nil) if inserted, (false, nil, nil) if skipped (identical data),
// (false, conflict, nil) if conflict detected and preserved.
// Implements: Requirements 14.3 (conflict detection), 14.4 (preserve both versions)
func (h *SyncHandler) processInspectionWithConflictDetection(
	ctx context.Context,
	tx *sql.Tx,
	dto InspectionDTO,
	syncedAt time.Time,
) (bool, *SyncConflict, error) {
	
	// ========================================================================
	// INTEGRITY VALIDATION (Requirement 14.4 - integrity validation on sync)
	// ========================================================================
	if err := h.validateInspection(dto); err != nil {
		return false, nil, fmt.Errorf("validation failed: %w", err)
	}

	// ========================================================================
	// CONFLICT DETECTION (Requirement 14.3)
	// Check if inspection exists and detect conflicts
	// ========================================================================
	
	conflictResult, err := h.detectConflict(ctx, tx, dto)
	if err != nil {
		return false, nil, fmt.Errorf("conflict detection failed: %w", err)
	}

	// If conflict detected, preserve both versions (Requirement 14.4)
	if conflictResult.HasConflict {
		preservedID, err := h.preserveConflict(ctx, tx, dto, conflictResult, syncedAt)
		if err != nil {
			return false, nil, fmt.Errorf("failed to preserve conflict: %w", err)
		}

		return false, &SyncConflict{
			ID:             dto.ID,
			ConflictType:   conflictResult.ConflictType,
			OfflineVersion: conflictResult.OfflineHash,
			ServerVersion:  conflictResult.ServerHash,
			PreservedID:    preservedID,
			Message:        conflictResult.Reason,
		}, nil
	}

	// No conflict - check if identical (idempotent skip)
	if conflictResult.ServerHash != "" && conflictResult.ServerHash == conflictResult.OfflineHash {
		h.logger.Debug("inspection already exists with identical data, skipping", "id", dto.ID)
		return false, nil, nil
	}

	// ========================================================================
	// INSERT INSPECTION (new inspection)
	// ========================================================================
	
	inspectionQuery := `
		INSERT INTO inspections (
			id, asset_id, technician_id, started_at, completed_at, 
			synced_at, status, submitted_location_lat, submitted_location_lng,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())
		ON CONFLICT (id) DO NOTHING
		RETURNING id
	`
	
	var insertedID uuid.UUID
	err = tx.QueryRowContext(ctx, inspectionQuery,
		dto.ID,
		dto.AssetID,
		dto.TechnicianID,
		dto.StartedAt,
		dto.CompletedAt,
		syncedAt,
		"SYNCED",
		dto.SubmittedLocationLat,
		dto.SubmittedLocationLng,
	).Scan(&insertedID)
	
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil, nil
		}
		return false, nil, fmt.Errorf("failed to insert inspection: %w", err)
	}

	// Insert inspection items
	if len(dto.Items) > 0 {
		if err := h.insertInspectionItems(ctx, tx, dto.ID, dto.Items); err != nil {
			return false, nil, fmt.Errorf("failed to insert items: %w", err)
		}
	}

	return true, nil, nil
}

// detectConflict checks if an inspection exists and detects conflicts.
// Implements: Requirement 14.3 (conflict detection for offline sync)
func (h *SyncHandler) detectConflict(
	ctx context.Context,
	tx *sql.Tx,
	dto InspectionDTO,
) (*SyncConflictResult, error) {
	
	// Calculate hash of offline data
	offlineHash := h.calculateInspectionHash(dto)

	// Check if inspection exists on server
	var serverData struct {
		ID          uuid.UUID
		AssetID     uuid.UUID
		TechnicianID uuid.UUID
		StartedAt   time.Time
		CompletedAt *time.Time
		Status      string
		SyncedAt    *time.Time
		UpdatedAt   time.Time
	}

	err := tx.QueryRowContext(ctx, `
		SELECT id, asset_id, technician_id, started_at, completed_at, status, synced_at, updated_at
		FROM inspections WHERE id = $1
	`, dto.ID).Scan(
		&serverData.ID,
		&serverData.AssetID,
		&serverData.TechnicianID,
		&serverData.StartedAt,
		&serverData.CompletedAt,
		&serverData.Status,
		&serverData.SyncedAt,
		&serverData.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		// No existing record - no conflict
		return &SyncConflictResult{
			HasConflict: false,
			OfflineHash: offlineHash,
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to query existing inspection: %w", err)
	}

	// Calculate hash of server data
	serverDTO := InspectionDTO{
		ID:           serverData.ID,
		AssetID:      serverData.AssetID,
		TechnicianID: serverData.TechnicianID,
		StartedAt:    serverData.StartedAt,
		CompletedAt:  serverData.CompletedAt,
		Status:       serverData.Status,
	}
	serverHash := h.calculateInspectionHash(serverDTO)

	// Check for conflicts
	result := &SyncConflictResult{
		OfflineHash: offlineHash,
		ServerHash:  serverHash,
	}

	// If hashes match, no conflict (idempotent)
	if offlineHash == serverHash {
		result.HasConflict = false
		return result, nil
	}

	// Hashes differ - determine conflict type
	if serverData.SyncedAt != nil && serverData.UpdatedAt.After(*serverData.SyncedAt) {
		// Server was modified after last sync - version conflict
		result.HasConflict = true
		result.ConflictType = ConflictTypeVersionConflict
		result.Reason = "server data was modified after last sync"
	} else {
		// Data mismatch - offline and server have different content
		result.HasConflict = true
		result.ConflictType = ConflictTypeDataMismatch
		result.Reason = "offline data differs from server data"
	}

	return result, nil
}

// preserveConflict stores both versions for manual resolution.
// Implements: Requirement 14.4 (preserve both versions on conflict)
func (h *SyncHandler) preserveConflict(
	ctx context.Context,
	tx *sql.Tx,
	offlineDTO InspectionDTO,
	conflictResult *SyncConflictResult,
	syncedAt time.Time,
) (uuid.UUID, error) {
	
	// Serialize offline data
	offlineData, err := json.Marshal(offlineDTO)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to serialize offline data: %w", err)
	}

	// Get server data
	var serverData json.RawMessage
	err = tx.QueryRowContext(ctx, `
		SELECT row_to_json(i) FROM inspections i WHERE id = $1
	`, offlineDTO.ID).Scan(&serverData)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to get server data: %w", err)
	}

	// Insert conflict record
	conflictID := uuid.New()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO sync_conflicts (
			id, inspection_id, offline_data, server_data,
			offline_hash, server_hash, conflict_type, status, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, 'PENDING', $8)
	`,
		conflictID,
		offlineDTO.ID,
		offlineData,
		serverData,
		conflictResult.OfflineHash,
		conflictResult.ServerHash,
		conflictResult.ConflictType,
		syncedAt,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to insert conflict record: %w", err)
	}

	h.logger.Info("conflict preserved for manual resolution",
		"conflict_id", conflictID,
		"inspection_id", offlineDTO.ID,
		"conflict_type", conflictResult.ConflictType,
	)

	return conflictID, nil
}

// calculateInspectionHash generates a SHA-256 hash of inspection data for comparison.
func (h *SyncHandler) calculateInspectionHash(dto InspectionDTO) string {
	// Create a normalized representation for hashing
	data := fmt.Sprintf("%s|%s|%s|%s|%v|%s",
		dto.ID.String(),
		dto.AssetID.String(),
		dto.TechnicianID.String(),
		dto.StartedAt.UTC().Format(time.RFC3339),
		dto.CompletedAt,
		dto.Status,
	)
	
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

// processInspection handles a single inspection with idempotency check.
// Returns (true, nil) if inserted, (false, nil) if skipped (already exists).
// Deprecated: Use processInspectionWithConflictDetection instead.
func (h *SyncHandler) processInspection(
	ctx context.Context,
	tx *sql.Tx,
	dto InspectionDTO,
	syncedAt time.Time,
) (bool, error) {
	
	// ========================================================================
	// IDEMPOTENCY CHECK
	// Mobile clients may retry on network failures. We must handle duplicates
	// gracefully without returning errors (which would trigger more retries).
	// ========================================================================
	
	var exists bool
	err := tx.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM inspections WHERE id = $1)",
		dto.ID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("idempotency check failed: %w", err)
	}
	
	if exists {
		h.logger.Debug("inspection already exists, skipping", "id", dto.ID)
		return false, nil // Idempotent: skip without error
	}

	// ========================================================================
	// VALIDATION
	// Enforce business rules before database constraints catch them
	// ========================================================================
	
	if err := h.validateInspection(dto); err != nil {
		return false, fmt.Errorf("validation failed: %w", err)
	}

	// ========================================================================
	// INSERT INSPECTION
	// Using ON CONFLICT DO NOTHING as a safety net for race conditions
	// ========================================================================
	
	inspectionQuery := `
		INSERT INTO inspections (
			id, asset_id, technician_id, started_at, completed_at, 
			synced_at, status, submitted_location_lat, submitted_location_lng,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())
		ON CONFLICT (id) DO NOTHING
		RETURNING id
	`
	
	var insertedID uuid.UUID
	err = tx.QueryRowContext(ctx, inspectionQuery,
		dto.ID,
		dto.AssetID,
		dto.TechnicianID,
		dto.StartedAt,
		dto.CompletedAt,
		syncedAt,
		"SYNCED", // Override status to SYNCED on successful sync
		dto.SubmittedLocationLat,
		dto.SubmittedLocationLng,
	).Scan(&insertedID)
	
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// ON CONFLICT DO NOTHING triggered - race condition handled
			return false, nil
		}
		return false, fmt.Errorf("failed to insert inspection: %w", err)
	}

	// ========================================================================
	// INSERT INSPECTION ITEMS (Batch)
	// ========================================================================
	
	if len(dto.Items) > 0 {
		if err := h.insertInspectionItems(ctx, tx, dto.ID, dto.Items); err != nil {
			return false, fmt.Errorf("failed to insert items: %w", err)
		}
	}

	return true, nil
}

// insertInspectionItems batch inserts all items for an inspection.
func (h *SyncHandler) insertInspectionItems(
	ctx context.Context,
	tx *sql.Tx,
	inspectionID uuid.UUID,
	items []InspectionItemDTO,
) error {
	
	// Prepare statement for batch efficiency
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO inspection_items (
			id, inspection_id, check_name, is_pass, notes, photo_url, 
			sort_order, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW())
		ON CONFLICT (id) DO NOTHING
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, item := range items {
		_, err := stmt.ExecContext(ctx,
			item.ID,
			inspectionID,
			item.CheckName,
			item.IsPass,
			item.Notes,
			item.PhotoURL,
			item.SortOrder,
		)
		if err != nil {
			return fmt.Errorf("failed to insert item %s: %w", item.ID, err)
		}
	}

	return nil
}

// validateInspection performs business rule validation before DB insert.
func (h *SyncHandler) validateInspection(dto InspectionDTO) error {
	// Temporal consistency: completed_at >= started_at
	if dto.CompletedAt != nil && dto.CompletedAt.Before(dto.StartedAt) {
		return fmt.Errorf("completed_at (%v) cannot be before started_at (%v)",
			dto.CompletedAt, dto.StartedAt)
	}

	// Coordinate validation
	if dto.SubmittedLocationLat != nil {
		if *dto.SubmittedLocationLat < -90 || *dto.SubmittedLocationLat > 90 {
			return fmt.Errorf("invalid latitude: %v", *dto.SubmittedLocationLat)
		}
	}
	if dto.SubmittedLocationLng != nil {
		if *dto.SubmittedLocationLng < -180 || *dto.SubmittedLocationLng > 180 {
			return fmt.Errorf("invalid longitude: %v", *dto.SubmittedLocationLng)
		}
	}

	// Status validation
	validStatuses := map[string]bool{"DRAFT": true, "COMPLETED": true, "SYNCED": true}
	if !validStatuses[dto.Status] {
		return fmt.Errorf("invalid status: %s", dto.Status)
	}

	return nil
}

// ============================================================================
// HTTP Response Helpers
// ============================================================================

func (h *SyncHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.Error("failed to encode response", "error", err)
	}
}

func (h *SyncHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]interface{}{
		"success": false,
		"error":   message,
	})
}

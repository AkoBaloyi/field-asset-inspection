package handler

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/verification"
)

// VerificationHandler handles asset verification endpoints.
// Implements: Requirements 10.1, 10.2, 10.3, 10.4, 10.5, 20.3, 20.4
type VerificationHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
	service     verification.AssetServiceInterface
}

// NewVerificationHandler creates a new verification handler.
func NewVerificationHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger) *VerificationHandler {
	return &VerificationHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
		service:     verification.NewAssetService(db),
	}
}

// SetService sets the verification service (for testing).
func (h *VerificationHandler) SetService(service verification.AssetServiceInterface) {
	h.service = service
}

// SubmitVerificationRequest represents the request body for asset verification.
type SubmitVerificationRequest struct {
	// Photo verification
	VerificationPhotoURL string `json:"verification_photo_url,omitempty"`
	
	// GPS verification
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	
	// Serial verification
	ScannedSerial string `json:"scanned_serial,omitempty"`
}

// VerificationResponse represents the response for verification operations.
type VerificationResponse struct {
	VerificationID   uuid.UUID `json:"verification_id"`
	PhotoResult      *verification.PhotoVerificationResult  `json:"photo_result,omitempty"`
	GPSResult        *verification.GPSVerificationResult    `json:"gps_result,omitempty"`
	SerialResult     *verification.SerialVerificationResult `json:"serial_result,omitempty"`
	OverallPassed    bool      `json:"overall_passed"`
	RequiresOverride bool      `json:"requires_override"`
	Message          string    `json:"message"`
}

// POST /v1/work-orders/{id}/verify-asset - Submit asset verification
// Implements: Requirements 10.1, 10.2, 10.3, 10.4, 10.5
func (h *VerificationHandler) SubmitVerification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	// Only technicians can submit verifications
	if role != "TECHNICIAN" && role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "only technicians can submit asset verifications")
		return
	}

	idStr := chi.URLParam(r, "id")
	workOrderID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid work order id")
		return
	}

	var req SubmitVerificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get work order details
	var inspectionID, assetID, assignedTo uuid.UUID
	var assetLat, assetLng sql.NullFloat64
	var assetSerial, referencePhotoURL sql.NullString
	err = h.db.QueryRowContext(ctx, `
		SELECT wo.inspection_id, t.asset_id, ta.assigned_to,
		       a.location_lat, a.location_lng, a.serial_number, a.reference_photo_url
		FROM work_orders wo
		JOIN problem_tickets t ON t.id = wo.ticket_id
		JOIN ticket_assignments ta ON ta.id = wo.assignment_id
		JOIN assets a ON a.id = t.asset_id
		WHERE wo.id = $1 AND ta.is_active = true
	`, workOrderID).Scan(&inspectionID, &assetID, &assignedTo, &assetLat, &assetLng, &assetSerial, &referencePhotoURL)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "work order not found")
		return
	}
	if err != nil {
		h.logger.Error("failed to get work order", "error", err)
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Verify technician is assigned
	if role == "TECHNICIAN" && assignedTo != userID {
		h.respondError(w, http.StatusForbidden, "you are not assigned to this work order")
		return
	}

	// Get GPS tolerance from policy config
	var gpsTolerance float64 = 50.0 // Default
	h.db.QueryRowContext(ctx, `
		SELECT gps_tolerance_meters FROM policy_config WHERE is_active = true LIMIT 1
	`).Scan(&gpsTolerance)

	verificationID := uuid.New()
	response := &VerificationResponse{
		VerificationID: verificationID,
		OverallPassed:  true,
	}

	// Create verification record
	verificationRecord := &verification.AssetVerification{
		ID:           verificationID,
		InspectionID: inspectionID,
		TechnicianID: userID,
		AssetID:      assetID,
		VerifiedAt:   time.Now(),
	}

	// Photo verification
	if req.VerificationPhotoURL != "" {
		refPhoto := ""
		if referencePhotoURL.Valid {
			refPhoto = referencePhotoURL.String
		}

		photoResult, err := h.service.VerifyPhoto(ctx, verification.PhotoVerificationInput{
			InspectionID:        inspectionID,
			TechnicianID:        userID,
			AssetID:             assetID,
			VerificationPhotoURL: req.VerificationPhotoURL,
			ReferencePhotoURL:   refPhoto,
		})
		if err != nil {
			h.logger.Error("photo verification failed", "error", err)
		} else {
			response.PhotoResult = photoResult
			if !photoResult.Passed {
				response.OverallPassed = false
				response.RequiresOverride = true
			}
			verificationRecord.VerificationPhotoURL = &req.VerificationPhotoURL
			verificationRecord.ReferencePhotoMatch = &photoResult.Passed
		}
	}

	// GPS verification
	if req.Latitude != nil && req.Longitude != nil {
		if assetLat.Valid && assetLng.Valid {
			gpsResult, err := h.service.VerifyGPS(ctx, verification.GPSVerificationInput{
				InspectionID:     inspectionID,
				TechnicianID:     userID,
				AssetID:          assetID,
				CurrentLatitude:  *req.Latitude,
				CurrentLongitude: *req.Longitude,
				AssetLatitude:    assetLat.Float64,
				AssetLongitude:   assetLng.Float64,
				ToleranceMeters:  gpsTolerance,
			})
			if err != nil {
				h.logger.Error("GPS verification failed", "error", err)
			} else {
				response.GPSResult = gpsResult
				if !gpsResult.Passed {
					response.OverallPassed = false
					response.RequiresOverride = true
				}
				verificationRecord.GPSLatitude = req.Latitude
				verificationRecord.GPSLongitude = req.Longitude
				verificationRecord.GPSDistanceMeters = &gpsResult.DistanceMeters
				verificationRecord.GPSWithinTolerance = &gpsResult.Passed
			}
		} else {
			response.GPSResult = &verification.GPSVerificationResult{
				Passed:  false,
				Message: "asset location not registered",
			}
		}
	}

	// Serial verification
	if req.ScannedSerial != "" {
		expectedSerial := ""
		if assetSerial.Valid {
			expectedSerial = assetSerial.String
		}

		serialResult, err := h.service.VerifySerial(ctx, verification.SerialVerificationInput{
			InspectionID:   inspectionID,
			TechnicianID:   userID,
			AssetID:        assetID,
			ScannedSerial:  req.ScannedSerial,
			ExpectedSerial: expectedSerial,
		})
		if err != nil {
			h.logger.Error("serial verification failed", "error", err)
		} else {
			response.SerialResult = serialResult
			if !serialResult.Passed {
				response.OverallPassed = false
				response.RequiresOverride = true
			}
			verificationRecord.SerialScanned = &req.ScannedSerial
			verificationRecord.SerialMatch = &serialResult.Passed
		}
	}

	// Set overall status
	verificationRecord.VerificationPassed = response.OverallPassed

	// Record verification
	if err := h.service.RecordVerification(ctx, verificationRecord); err != nil {
		h.logger.Error("failed to record verification", "error", err)
	}

	// Set response message
	if response.OverallPassed {
		response.Message = "asset verification passed"
	} else {
		response.Message = "asset verification failed - override required to proceed"
	}

	// Audit log
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "ASSET_VERIFICATION_SUBMITTED",
		ResourceType: "verification",
		ResourceID:   &verificationID,
		NewValues: map[string]interface{}{
			"work_order_id":  workOrderID,
			"asset_id":       assetID,
			"overall_passed": response.OverallPassed,
		},
	})

	h.respondJSON(w, http.StatusOK, response)
}

// GET /v1/work-orders/{id}/verification - Get verification status
func (h *VerificationHandler) GetVerificationStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	idStr := chi.URLParam(r, "id")
	workOrderID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid work order id")
		return
	}

	// Get inspection ID from work order
	var inspectionID uuid.UUID
	err = h.db.QueryRowContext(ctx, `
		SELECT inspection_id FROM work_orders WHERE id = $1
	`, workOrderID).Scan(&inspectionID)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "work order not found")
		return
	}
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Get verifications for this inspection
	verifications, err := h.service.GetVerificationByInspection(ctx, inspectionID)
	if err != nil {
		h.logger.Error("failed to get verifications", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to get verifications")
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"work_order_id":  workOrderID,
		"inspection_id":  inspectionID,
		"verifications":  verifications,
		"count":          len(verifications),
	})
}

// OverrideRequest represents the request body for verification override.
type OverrideRequest struct {
	Justification string `json:"justification"`
}

// POST /v1/work-orders/{id}/verify-override - Override verification with justification
// Implements: Requirements 10.4, 20.4 (override with justification and logging)
func (h *VerificationHandler) OverrideVerification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, _ := auth.GetUserID(ctx)
	role, _ := auth.GetUserRole(ctx)

	// Only supervisors/admins can override
	if role != "ADMIN" && role != "DISPATCHER" && role != "ENGINEER" {
		h.respondError(w, http.StatusForbidden, "only supervisors can override verifications")
		return
	}

	idStr := chi.URLParam(r, "id")
	workOrderID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid work order id")
		return
	}

	var req OverrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Justification == "" {
		h.respondError(w, http.StatusBadRequest, "justification is required for override")
		return
	}

	if len(req.Justification) < 10 {
		h.respondError(w, http.StatusBadRequest, "justification must be at least 10 characters")
		return
	}

	// Get the latest verification for this work order
	var verificationID, inspectionID uuid.UUID
	err = h.db.QueryRowContext(ctx, `
		SELECT av.id, av.inspection_id
		FROM asset_verifications av
		JOIN work_orders wo ON wo.inspection_id = av.inspection_id
		WHERE wo.id = $1 AND av.verification_passed = false
		ORDER BY av.verified_at DESC
		LIMIT 1
	`, workOrderID).Scan(&verificationID, &inspectionID)

	if err == sql.ErrNoRows {
		h.respondError(w, http.StatusNotFound, "no failed verification found for this work order")
		return
	}
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Apply override
	result, err := h.service.ApplyOverride(ctx, verification.OverrideInput{
		VerificationID: verificationID,
		ApproverID:     userID,
		Justification:  req.Justification,
	})
	if err != nil {
		h.logger.Error("failed to apply override", "error", err)
		h.respondError(w, http.StatusInternalServerError, "failed to apply override")
		return
	}

	if !result.Success {
		h.respondError(w, http.StatusBadRequest, result.Message)
		return
	}

	// Audit log for override (Requirement 20.4)
	h.auditLogger.Log(ctx, audit.Entry{
		UserID:       &userID,
		Action:       "VERIFICATION_OVERRIDE",
		ResourceType: "verification",
		ResourceID:   &verificationID,
		NewValues: map[string]interface{}{
			"work_order_id": workOrderID,
			"justification": req.Justification,
			"approved_by":   userID,
		},
	})

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":         "verification override applied",
		"verification_id": verificationID,
	})
}

// Helper methods

func (h *VerificationHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *VerificationHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

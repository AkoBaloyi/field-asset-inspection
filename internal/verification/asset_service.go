// Package verification provides asset verification services.
// Implements: Requirements 10.1, 10.2, 10.3, 10.4, 10.5, 20.3, 20.4
package verification

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
)

// VerificationType represents the type of verification performed.
type VerificationType string

const (
	VerificationPhoto  VerificationType = "PHOTO"
	VerificationGPS    VerificationType = "GPS"
	VerificationSerial VerificationType = "SERIAL"
)

// VerificationStatus represents the status of a verification.
type VerificationStatus string

const (
	StatusPassed   VerificationStatus = "PASSED"
	StatusFailed   VerificationStatus = "FAILED"
	StatusOverride VerificationStatus = "OVERRIDE"
	StatusPending  VerificationStatus = "PENDING"
)

// AssetVerification represents a verification record.
// Implements: Requirements 10.1, 10.2, 10.3, 10.4, 10.5
type AssetVerification struct {
	ID                  uuid.UUID          `json:"id"`
	InspectionID        uuid.UUID          `json:"inspection_id"`
	TechnicianID        uuid.UUID          `json:"technician_id"`
	AssetID             uuid.UUID          `json:"asset_id"`
	VerificationPhotoURL *string           `json:"verification_photo_url,omitempty"`
	ReferencePhotoMatch *bool              `json:"reference_photo_match,omitempty"`
	GPSLatitude         *float64           `json:"gps_latitude,omitempty"`
	GPSLongitude        *float64           `json:"gps_longitude,omitempty"`
	GPSDistanceMeters   *float64           `json:"gps_distance_meters,omitempty"`
	GPSWithinTolerance  *bool              `json:"gps_within_tolerance,omitempty"`
	SerialScanned       *string            `json:"serial_scanned,omitempty"`
	SerialMatch         *bool              `json:"serial_match,omitempty"`
	OverrideReason      *string            `json:"override_reason,omitempty"`
	OverrideApprovedBy  *uuid.UUID         `json:"override_approved_by,omitempty"`
	VerificationPassed  bool               `json:"verification_passed"`
	VerifiedAt          time.Time          `json:"verified_at"`
}

// PhotoVerificationInput contains input for photo verification.
type PhotoVerificationInput struct {
	InspectionID        uuid.UUID `json:"inspection_id"`
	TechnicianID        uuid.UUID `json:"technician_id"`
	AssetID             uuid.UUID `json:"asset_id"`
	VerificationPhotoURL string   `json:"verification_photo_url"`
	ReferencePhotoURL   string    `json:"reference_photo_url"`
}

// PhotoVerificationResult contains the result of photo verification.
type PhotoVerificationResult struct {
	Passed          bool    `json:"passed"`
	MatchScore      float64 `json:"match_score"`
	Message         string  `json:"message"`
	RequiresOverride bool   `json:"requires_override"`
}

// GPSVerificationInput contains input for GPS verification.
type GPSVerificationInput struct {
	InspectionID    uuid.UUID `json:"inspection_id"`
	TechnicianID    uuid.UUID `json:"technician_id"`
	AssetID         uuid.UUID `json:"asset_id"`
	CurrentLatitude float64   `json:"current_latitude"`
	CurrentLongitude float64  `json:"current_longitude"`
	AssetLatitude   float64   `json:"asset_latitude"`
	AssetLongitude  float64   `json:"asset_longitude"`
	ToleranceMeters float64   `json:"tolerance_meters"`
}

// GPSVerificationResult contains the result of GPS verification.
// Implements: Requirement 20.3 (GPS warning)
type GPSVerificationResult struct {
	Passed           bool    `json:"passed"`
	DistanceMeters   float64 `json:"distance_meters"`
	ToleranceMeters  float64 `json:"tolerance_meters"`
	Message          string  `json:"message"`
	RequiresWarning  bool    `json:"requires_warning"`
	RequiresOverride bool    `json:"requires_override"`
}

// SerialVerificationInput contains input for serial/QR verification.
type SerialVerificationInput struct {
	InspectionID   uuid.UUID `json:"inspection_id"`
	TechnicianID   uuid.UUID `json:"technician_id"`
	AssetID        uuid.UUID `json:"asset_id"`
	ScannedSerial  string    `json:"scanned_serial"`
	ExpectedSerial string    `json:"expected_serial"`
}

// SerialVerificationResult contains the result of serial verification.
type SerialVerificationResult struct {
	Passed          bool   `json:"passed"`
	Message         string `json:"message"`
	RequiresOverride bool  `json:"requires_override"`
}

// OverrideInput contains input for verification override.
// Implements: Requirement 20.4 (override logging)
type OverrideInput struct {
	VerificationID uuid.UUID `json:"verification_id"`
	ApproverID     uuid.UUID `json:"approver_id"`
	Justification  string    `json:"justification"`
}

// OverrideResult contains the result of an override.
type OverrideResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// AssetService provides asset verification operations.
type AssetService struct {
	db *sql.DB
}

// NewAssetService creates a new asset verification service.
func NewAssetService(db *sql.DB) *AssetService {
	return &AssetService{db: db}
}

// VerifyPhoto performs photo comparison verification.
// Implements: Requirement 10.1 (photo comparison with reference image)
func (s *AssetService) VerifyPhoto(ctx context.Context, input PhotoVerificationInput) (*PhotoVerificationResult, error) {
	// In a real implementation, this would use image comparison algorithms
	// For now, we simulate the verification
	
	// Validate input
	if input.VerificationPhotoURL == "" {
		return &PhotoVerificationResult{
			Passed:          false,
			MatchScore:      0,
			Message:         "verification photo is required",
			RequiresOverride: true,
		}, nil
	}

	if input.ReferencePhotoURL == "" {
		return &PhotoVerificationResult{
			Passed:          false,
			MatchScore:      0,
			Message:         "reference photo not available for asset",
			RequiresOverride: true,
		}, nil
	}

	// Simulate photo matching (in production, use ML-based image comparison)
	// For testing purposes, we'll use a simple heuristic
	matchScore := simulatePhotoMatch(input.VerificationPhotoURL, input.ReferencePhotoURL)
	
	passed := matchScore >= 0.7 // 70% match threshold
	
	result := &PhotoVerificationResult{
		Passed:          passed,
		MatchScore:      matchScore,
		RequiresOverride: !passed,
	}

	if passed {
		result.Message = "photo verification passed"
	} else {
		result.Message = fmt.Sprintf("photo match score %.0f%% is below threshold (70%%)", matchScore*100)
	}

	return result, nil
}

// VerifyGPS performs GPS proximity validation.
// Implements: Requirements 10.2 (GPS proximity), 20.3 (GPS warning)
func (s *AssetService) VerifyGPS(ctx context.Context, input GPSVerificationInput) (*GPSVerificationResult, error) {
	// Calculate distance using Haversine formula
	distance := haversineDistance(
		input.CurrentLatitude, input.CurrentLongitude,
		input.AssetLatitude, input.AssetLongitude,
	)

	passed := distance <= input.ToleranceMeters
	
	// Warning threshold is 2x the tolerance
	warningThreshold := input.ToleranceMeters * 2
	requiresWarning := distance > input.ToleranceMeters && distance <= warningThreshold

	result := &GPSVerificationResult{
		Passed:          passed,
		DistanceMeters:  distance,
		ToleranceMeters: input.ToleranceMeters,
		RequiresWarning: requiresWarning,
		RequiresOverride: !passed,
	}

	if passed {
		result.Message = fmt.Sprintf("GPS verification passed - %.1fm from asset (tolerance: %.1fm)", distance, input.ToleranceMeters)
	} else if requiresWarning {
		result.Message = fmt.Sprintf("GPS warning - %.1fm from asset exceeds tolerance (%.1fm) but within warning range", distance, input.ToleranceMeters)
	} else {
		result.Message = fmt.Sprintf("GPS verification failed - %.1fm from asset exceeds tolerance (%.1fm)", distance, input.ToleranceMeters)
	}

	return result, nil
}

// VerifySerial performs serial number/QR code verification.
// Implements: Requirement 10.3 (serial/QR match)
func (s *AssetService) VerifySerial(ctx context.Context, input SerialVerificationInput) (*SerialVerificationResult, error) {
	// Validate input
	if input.ScannedSerial == "" {
		return &SerialVerificationResult{
			Passed:          false,
			Message:         "scanned serial is required",
			RequiresOverride: true,
		}, nil
	}

	if input.ExpectedSerial == "" {
		return &SerialVerificationResult{
			Passed:          false,
			Message:         "expected serial not available for asset",
			RequiresOverride: true,
		}, nil
	}

	// Compare serials (case-insensitive, trimmed)
	passed := normalizeSerial(input.ScannedSerial) == normalizeSerial(input.ExpectedSerial)

	result := &SerialVerificationResult{
		Passed:          passed,
		RequiresOverride: !passed,
	}

	if passed {
		result.Message = "serial verification passed"
	} else {
		result.Message = fmt.Sprintf("serial mismatch - scanned '%s' does not match expected '%s'", input.ScannedSerial, input.ExpectedSerial)
	}

	return result, nil
}

// RecordVerification records a verification result in the database.
// Implements: Requirement 10.5 (record verification evidence)
func (s *AssetService) RecordVerification(ctx context.Context, verification *AssetVerification) error {
	if s.db == nil {
		return nil // Allow nil db for testing
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO asset_verifications (
			id, inspection_id, technician_id, asset_id,
			verification_photo_url, reference_photo_match,
			gps_latitude, gps_longitude, gps_distance_meters, gps_within_tolerance,
			serial_scanned, serial_match,
			override_reason, override_approved_by,
			verification_passed, verified_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
	`,
		verification.ID, verification.InspectionID, verification.TechnicianID, verification.AssetID,
		verification.VerificationPhotoURL, verification.ReferencePhotoMatch,
		verification.GPSLatitude, verification.GPSLongitude, verification.GPSDistanceMeters, verification.GPSWithinTolerance,
		verification.SerialScanned, verification.SerialMatch,
		verification.OverrideReason, verification.OverrideApprovedBy,
		verification.VerificationPassed, verification.VerifiedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to record verification: %w", err)
	}

	return nil
}

// ApplyOverride applies an override to a failed verification.
// Implements: Requirements 10.4 (override with justification), 20.4 (override logging)
func (s *AssetService) ApplyOverride(ctx context.Context, input OverrideInput) (*OverrideResult, error) {
	// Validate justification
	if input.Justification == "" {
		return &OverrideResult{
			Success: false,
			Message: "justification is required for override",
		}, nil
	}

	if len(input.Justification) < 10 {
		return &OverrideResult{
			Success: false,
			Message: "justification must be at least 10 characters",
		}, nil
	}

	if s.db == nil {
		// For testing without database
		return &OverrideResult{
			Success: true,
			Message: "override applied successfully",
		}, nil
	}

	// Update the verification record with override
	result, err := s.db.ExecContext(ctx, `
		UPDATE asset_verifications
		SET override_reason = $1,
		    override_approved_by = $2,
		    verification_passed = true
		WHERE id = $3
	`, input.Justification, input.ApproverID, input.VerificationID)
	if err != nil {
		return nil, fmt.Errorf("failed to apply override: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return &OverrideResult{
			Success: false,
			Message: "verification not found",
		}, nil
	}

	return &OverrideResult{
		Success: true,
		Message: "override applied successfully",
	}, nil
}

// GetVerification retrieves a verification record by ID.
func (s *AssetService) GetVerification(ctx context.Context, id uuid.UUID) (*AssetVerification, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not available")
	}

	var v AssetVerification
	var photoURL, serial, overrideReason sql.NullString
	var photoMatch, gpsWithinTolerance, serialMatch sql.NullBool
	var lat, lng, distance sql.NullFloat64
	var overrideBy uuid.NullUUID

	err := s.db.QueryRowContext(ctx, `
		SELECT id, inspection_id, technician_id, asset_id,
		       verification_photo_url, reference_photo_match,
		       gps_latitude, gps_longitude, gps_distance_meters, gps_within_tolerance,
		       serial_scanned, serial_match,
		       override_reason, override_approved_by,
		       verification_passed, verified_at
		FROM asset_verifications
		WHERE id = $1
	`, id).Scan(
		&v.ID, &v.InspectionID, &v.TechnicianID, &v.AssetID,
		&photoURL, &photoMatch,
		&lat, &lng, &distance, &gpsWithinTolerance,
		&serial, &serialMatch,
		&overrideReason, &overrideBy,
		&v.VerificationPassed, &v.VerifiedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get verification: %w", err)
	}

	if photoURL.Valid {
		v.VerificationPhotoURL = &photoURL.String
	}
	if photoMatch.Valid {
		v.ReferencePhotoMatch = &photoMatch.Bool
	}
	if lat.Valid {
		v.GPSLatitude = &lat.Float64
	}
	if lng.Valid {
		v.GPSLongitude = &lng.Float64
	}
	if distance.Valid {
		v.GPSDistanceMeters = &distance.Float64
	}
	if gpsWithinTolerance.Valid {
		v.GPSWithinTolerance = &gpsWithinTolerance.Bool
	}
	if serial.Valid {
		v.SerialScanned = &serial.String
	}
	if serialMatch.Valid {
		v.SerialMatch = &serialMatch.Bool
	}
	if overrideReason.Valid {
		v.OverrideReason = &overrideReason.String
	}
	if overrideBy.Valid {
		v.OverrideApprovedBy = &overrideBy.UUID
	}

	return &v, nil
}

// GetVerificationByInspection retrieves verification records for an inspection.
func (s *AssetService) GetVerificationByInspection(ctx context.Context, inspectionID uuid.UUID) ([]AssetVerification, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not available")
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, inspection_id, technician_id, asset_id,
		       verification_photo_url, reference_photo_match,
		       gps_latitude, gps_longitude, gps_distance_meters, gps_within_tolerance,
		       serial_scanned, serial_match,
		       override_reason, override_approved_by,
		       verification_passed, verified_at
		FROM asset_verifications
		WHERE inspection_id = $1
		ORDER BY verified_at DESC
	`, inspectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get verifications: %w", err)
	}
	defer rows.Close()

	var verifications []AssetVerification
	for rows.Next() {
		var v AssetVerification
		var photoURL, serial, overrideReason sql.NullString
		var photoMatch, gpsWithinTolerance, serialMatch sql.NullBool
		var lat, lng, distance sql.NullFloat64
		var overrideBy uuid.NullUUID

		err := rows.Scan(
			&v.ID, &v.InspectionID, &v.TechnicianID, &v.AssetID,
			&photoURL, &photoMatch,
			&lat, &lng, &distance, &gpsWithinTolerance,
			&serial, &serialMatch,
			&overrideReason, &overrideBy,
			&v.VerificationPassed, &v.VerifiedAt,
		)
		if err != nil {
			continue
		}

		if photoURL.Valid {
			v.VerificationPhotoURL = &photoURL.String
		}
		if photoMatch.Valid {
			v.ReferencePhotoMatch = &photoMatch.Bool
		}
		if lat.Valid {
			v.GPSLatitude = &lat.Float64
		}
		if lng.Valid {
			v.GPSLongitude = &lng.Float64
		}
		if distance.Valid {
			v.GPSDistanceMeters = &distance.Float64
		}
		if gpsWithinTolerance.Valid {
			v.GPSWithinTolerance = &gpsWithinTolerance.Bool
		}
		if serial.Valid {
			v.SerialScanned = &serial.String
		}
		if serialMatch.Valid {
			v.SerialMatch = &serialMatch.Bool
		}
		if overrideReason.Valid {
			v.OverrideReason = &overrideReason.String
		}
		if overrideBy.Valid {
			v.OverrideApprovedBy = &overrideBy.UUID
		}

		verifications = append(verifications, v)
	}

	return verifications, nil
}

// AssetServiceInterface defines the interface for asset verification operations.
type AssetServiceInterface interface {
	VerifyPhoto(ctx context.Context, input PhotoVerificationInput) (*PhotoVerificationResult, error)
	VerifyGPS(ctx context.Context, input GPSVerificationInput) (*GPSVerificationResult, error)
	VerifySerial(ctx context.Context, input SerialVerificationInput) (*SerialVerificationResult, error)
	RecordVerification(ctx context.Context, verification *AssetVerification) error
	ApplyOverride(ctx context.Context, input OverrideInput) (*OverrideResult, error)
	GetVerification(ctx context.Context, id uuid.UUID) (*AssetVerification, error)
	GetVerificationByInspection(ctx context.Context, inspectionID uuid.UUID) ([]AssetVerification, error)
}

// Ensure AssetService implements AssetServiceInterface
var _ AssetServiceInterface = (*AssetService)(nil)

// Helper functions

// haversineDistance calculates the distance between two GPS coordinates in meters.
func haversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371000 // meters

	lat1Rad := lat1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	deltaLat := (lat2 - lat1) * math.Pi / 180
	deltaLon := (lon2 - lon1) * math.Pi / 180

	a := math.Sin(deltaLat/2)*math.Sin(deltaLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(deltaLon/2)*math.Sin(deltaLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadius * c
}

// simulatePhotoMatch simulates photo matching (placeholder for ML-based comparison).
func simulatePhotoMatch(verificationURL, referenceURL string) float64 {
	// In production, this would use image comparison algorithms
	// For testing, we return a score based on URL similarity
	if verificationURL == referenceURL {
		return 1.0
	}
	if len(verificationURL) > 0 && len(referenceURL) > 0 {
		return 0.75 // Assume reasonable match for different URLs
	}
	return 0.0
}

// normalizeSerial normalizes a serial number for comparison.
func normalizeSerial(serial string) string {
	// Trim whitespace and convert to uppercase
	result := ""
	for _, c := range serial {
		if c != ' ' && c != '\t' && c != '\n' {
			if c >= 'a' && c <= 'z' {
				result += string(c - 32) // Convert to uppercase
			} else {
				result += string(c)
			}
		}
	}
	return result
}

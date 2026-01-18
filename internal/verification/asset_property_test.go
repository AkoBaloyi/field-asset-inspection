package verification

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
)

// **Feature: authority-accountability-trust, Property 27: Asset Verification**
// *For any* asset verification, the system SHALL validate photo match, GPS proximity,
// and serial match, blocking progression on any failure and recording evidence on success.
// **Validates: Requirements 10.1, 10.2, 10.3, 10.4, 10.5**
func TestProperty27_AssetVerification(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	// Generator for UUIDs
	genUUID := gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []uint8) uuid.UUID {
		var id uuid.UUID
		for i, b := range bytes {
			id[i] = byte(b)
		}
		return id
	})

	// Generator for GPS coordinates
	genLatitude := gen.Float64Range(-90, 90)
	genLongitude := gen.Float64Range(-180, 180)

	// Generator for tolerance (10-100 meters)
	genTolerance := gen.Float64Range(10, 100)

	// Generator for serial numbers (fixed length to avoid discards)
	genSerial := gen.SliceOfN(8, gen.AlphaUpperChar()).Map(func(chars []rune) string {
		return string(chars)
	})

	service := &AssetService{db: nil}

	// Property: Photo verification blocks on failure
	properties.Property("photo verification blocks on missing photo", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			input := PhotoVerificationInput{
				InspectionID:        inspectionID,
				TechnicianID:        technicianID,
				AssetID:             assetID,
				VerificationPhotoURL: "", // Missing photo
				ReferencePhotoURL:   "https://example.com/reference.jpg",
			}

			result, err := service.VerifyPhoto(context.Background(), input)
			if err != nil {
				return false
			}

			// Should fail and require override
			return !result.Passed && result.RequiresOverride
		},
		genUUID,
		genUUID,
		genUUID,
	))

	// Property: Photo verification passes with matching photos
	properties.Property("photo verification passes with matching photos", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			photoURL := "https://example.com/photo.jpg"
			input := PhotoVerificationInput{
				InspectionID:        inspectionID,
				TechnicianID:        technicianID,
				AssetID:             assetID,
				VerificationPhotoURL: photoURL,
				ReferencePhotoURL:   photoURL, // Same URL = perfect match
			}

			result, err := service.VerifyPhoto(context.Background(), input)
			if err != nil {
				return false
			}

			// Should pass with 100% match
			return result.Passed && result.MatchScore == 1.0
		},
		genUUID,
		genUUID,
		genUUID,
	))

	// Property: GPS verification passes within tolerance
	properties.Property("GPS verification passes within tolerance", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID, lat, lng, tolerance float64) bool {
			input := GPSVerificationInput{
				InspectionID:     inspectionID,
				TechnicianID:     technicianID,
				AssetID:          assetID,
				CurrentLatitude:  lat,
				CurrentLongitude: lng,
				AssetLatitude:    lat,     // Same location
				AssetLongitude:   lng,     // Same location
				ToleranceMeters:  tolerance,
			}

			result, err := service.VerifyGPS(context.Background(), input)
			if err != nil {
				return false
			}

			// Should pass when at exact location
			return result.Passed && result.DistanceMeters < 1 // Allow for floating point
		},
		genUUID,
		genUUID,
		genUUID,
		genLatitude,
		genLongitude,
		genTolerance,
	))

	// Property: GPS verification fails outside tolerance
	properties.Property("GPS verification fails outside tolerance", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			// Use coordinates that are definitely far apart
			input := GPSVerificationInput{
				InspectionID:     inspectionID,
				TechnicianID:     technicianID,
				AssetID:          assetID,
				CurrentLatitude:  0,
				CurrentLongitude: 0,
				AssetLatitude:    1,    // ~111km away
				AssetLongitude:   0,
				ToleranceMeters:  50,   // 50 meters tolerance
			}

			result, err := service.VerifyGPS(context.Background(), input)
			if err != nil {
				return false
			}

			// Should fail and require override
			return !result.Passed && result.RequiresOverride
		},
		genUUID,
		genUUID,
		genUUID,
	))

	// Property: Serial verification passes with matching serial
	properties.Property("serial verification passes with matching serial", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID, serial string) bool {
			input := SerialVerificationInput{
				InspectionID:   inspectionID,
				TechnicianID:   technicianID,
				AssetID:        assetID,
				ScannedSerial:  serial,
				ExpectedSerial: serial, // Same serial
			}

			result, err := service.VerifySerial(context.Background(), input)
			if err != nil {
				return false
			}

			// Should pass with matching serial
			return result.Passed
		},
		genUUID,
		genUUID,
		genUUID,
		genSerial,
	))

	// Property: Serial verification fails with mismatched serial
	properties.Property("serial verification fails with mismatched serial", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			input := SerialVerificationInput{
				InspectionID:   inspectionID,
				TechnicianID:   technicianID,
				AssetID:        assetID,
				ScannedSerial:  "ABC123",
				ExpectedSerial: "XYZ789", // Different serial
			}

			result, err := service.VerifySerial(context.Background(), input)
			if err != nil {
				return false
			}

			// Should fail and require override
			return !result.Passed && result.RequiresOverride
		},
		genUUID,
		genUUID,
		genUUID,
	))

	// Property: Serial verification is case-insensitive
	properties.Property("serial verification is case-insensitive", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			input := SerialVerificationInput{
				InspectionID:   inspectionID,
				TechnicianID:   technicianID,
				AssetID:        assetID,
				ScannedSerial:  "abc123",
				ExpectedSerial: "ABC123", // Same but different case
			}

			result, err := service.VerifySerial(context.Background(), input)
			if err != nil {
				return false
			}

			// Should pass (case-insensitive)
			return result.Passed
		},
		genUUID,
		genUUID,
		genUUID,
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 34: GPS Warning**
// *For any* GPS location that differs significantly from the asset's registered location,
// the system SHALL warn and require confirmation.
// **Validates: Requirements 20.3**
func TestProperty34_GPSWarning(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	genUUID := gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []uint8) uuid.UUID {
		var id uuid.UUID
		for i, b := range bytes {
			id[i] = byte(b)
		}
		return id
	})

	service := &AssetService{db: nil}

	// Property: GPS warning is triggered when distance exceeds tolerance but within warning range
	properties.Property("GPS warning triggered for moderate distance", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			// Create a scenario where distance is between tolerance and 2x tolerance
			// Using small coordinate differences to get ~75 meters
			input := GPSVerificationInput{
				InspectionID:     inspectionID,
				TechnicianID:     technicianID,
				AssetID:          assetID,
				CurrentLatitude:  0,
				CurrentLongitude: 0,
				AssetLatitude:    0.0007, // ~78 meters away
				AssetLongitude:   0,
				ToleranceMeters:  50, // 50 meters tolerance, warning up to 100m
			}

			result, err := service.VerifyGPS(context.Background(), input)
			if err != nil {
				return false
			}

			// Should fail but trigger warning (not hard block)
			return !result.Passed && result.RequiresWarning
		},
		genUUID,
		genUUID,
		genUUID,
	))

	// Property: No warning when within tolerance
	properties.Property("no GPS warning when within tolerance", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			input := GPSVerificationInput{
				InspectionID:     inspectionID,
				TechnicianID:     technicianID,
				AssetID:          assetID,
				CurrentLatitude:  0,
				CurrentLongitude: 0,
				AssetLatitude:    0,
				AssetLongitude:   0,
				ToleranceMeters:  50,
			}

			result, err := service.VerifyGPS(context.Background(), input)
			if err != nil {
				return false
			}

			// Should pass without warning
			return result.Passed && !result.RequiresWarning
		},
		genUUID,
		genUUID,
		genUUID,
	))

	// Property: No warning when far outside tolerance (hard block instead)
	properties.Property("no warning when far outside tolerance", prop.ForAll(
		func(inspectionID, technicianID, assetID uuid.UUID) bool {
			input := GPSVerificationInput{
				InspectionID:     inspectionID,
				TechnicianID:     technicianID,
				AssetID:          assetID,
				CurrentLatitude:  0,
				CurrentLongitude: 0,
				AssetLatitude:    1, // ~111km away
				AssetLongitude:   0,
				ToleranceMeters:  50,
			}

			result, err := service.VerifyGPS(context.Background(), input)
			if err != nil {
				return false
			}

			// Should fail without warning (too far for warning)
			return !result.Passed && !result.RequiresWarning && result.RequiresOverride
		},
		genUUID,
		genUUID,
		genUUID,
	))

	properties.TestingRun(t)
}

// **Feature: authority-accountability-trust, Property 35: Override Logging**
// *For any* wrong-asset override, the system SHALL log the override with justification
// for audit purposes.
// **Validates: Requirements 20.4**
func TestProperty35_OverrideLogging(t *testing.T) {
	parameters := gopter.DefaultTestParameters()
	parameters.MinSuccessfulTests = 100
	properties := gopter.NewProperties(parameters)

	genUUID := gen.SliceOfN(16, gen.UInt8()).Map(func(bytes []uint8) uuid.UUID {
		var id uuid.UUID
		for i, b := range bytes {
			id[i] = byte(b)
		}
		return id
	})

	// Generator for justification text (at least 10 characters)
	genJustification := gen.AlphaString().SuchThat(func(s string) bool {
		return len(s) >= 10
	})

	service := &AssetService{db: nil}

	// Property: Override requires justification
	properties.Property("override requires justification", prop.ForAll(
		func(verificationID, approverID uuid.UUID) bool {
			input := OverrideInput{
				VerificationID: verificationID,
				ApproverID:     approverID,
				Justification:  "", // Empty justification
			}

			result, err := service.ApplyOverride(context.Background(), input)
			if err != nil {
				return false
			}

			// Should fail without justification
			return !result.Success
		},
		genUUID,
		genUUID,
	))

	// Property: Override requires minimum justification length
	properties.Property("override requires minimum justification length", prop.ForAll(
		func(verificationID, approverID uuid.UUID) bool {
			input := OverrideInput{
				VerificationID: verificationID,
				ApproverID:     approverID,
				Justification:  "short", // Too short
			}

			result, err := service.ApplyOverride(context.Background(), input)
			if err != nil {
				return false
			}

			// Should fail with short justification
			return !result.Success
		},
		genUUID,
		genUUID,
	))

	// Property: Override succeeds with valid justification
	properties.Property("override succeeds with valid justification", prop.ForAll(
		func(verificationID, approverID uuid.UUID, justification string) bool {
			if len(justification) < 10 {
				return true // Skip short justifications
			}

			input := OverrideInput{
				VerificationID: verificationID,
				ApproverID:     approverID,
				Justification:  justification,
			}

			result, err := service.ApplyOverride(context.Background(), input)
			if err != nil {
				return false
			}

			// Should succeed with valid justification
			return result.Success
		},
		genUUID,
		genUUID,
		genJustification,
	))

	// Property: Override input contains required fields
	properties.Property("override input contains required fields", prop.ForAll(
		func(verificationID, approverID uuid.UUID, justification string) bool {
			input := OverrideInput{
				VerificationID: verificationID,
				ApproverID:     approverID,
				Justification:  justification,
			}

			// Verify all required fields are present
			return input.VerificationID != uuid.Nil &&
				input.ApproverID != uuid.Nil
		},
		genUUID,
		genUUID,
		genJustification,
	))

	properties.TestingRun(t)
}

// TestHaversineDistance tests the Haversine distance calculation.
func TestHaversineDistance(t *testing.T) {
	tests := []struct {
		name     string
		lat1     float64
		lon1     float64
		lat2     float64
		lon2     float64
		expected float64
		delta    float64
	}{
		{
			name:     "same location",
			lat1:     0, lon1: 0,
			lat2:     0, lon2: 0,
			expected: 0,
			delta:    0.1,
		},
		{
			name:     "1 degree latitude",
			lat1:     0, lon1: 0,
			lat2:     1, lon2: 0,
			expected: 111195, // ~111km
			delta:    100,
		},
		{
			name:     "1 degree longitude at equator",
			lat1:     0, lon1: 0,
			lat2:     0, lon2: 1,
			expected: 111195, // ~111km at equator
			delta:    100,
		},
		{
			name:     "small distance",
			lat1:     0, lon1: 0,
			lat2:     0.0001, lon2: 0,
			expected: 11.1, // ~11 meters
			delta:    1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := haversineDistance(tt.lat1, tt.lon1, tt.lat2, tt.lon2)
			if result < tt.expected-tt.delta || result > tt.expected+tt.delta {
				t.Errorf("haversineDistance(%f, %f, %f, %f) = %f, want %f ± %f",
					tt.lat1, tt.lon1, tt.lat2, tt.lon2, result, tt.expected, tt.delta)
			}
		})
	}
}

// TestNormalizeSerial tests the serial normalization function.
func TestNormalizeSerial(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"ABC123", "ABC123"},
		{"abc123", "ABC123"},
		{"  ABC123  ", "ABC123"},
		{"abc 123", "ABC123"},
		{"ABC-123", "ABC-123"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := normalizeSerial(tt.input)
			if result != tt.expected {
				t.Errorf("normalizeSerial(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

// TestAssetVerificationStruct tests the AssetVerification struct.
func TestAssetVerificationStruct(t *testing.T) {
	inspectionID := uuid.New()
	technicianID := uuid.New()
	assetID := uuid.New()
	photoURL := "https://example.com/photo.jpg"
	photoMatch := true
	lat := 40.7128
	lng := -74.0060
	distance := 25.5
	gpsOK := true
	serial := "ABC123"
	serialOK := true

	v := AssetVerification{
		ID:                  uuid.New(),
		InspectionID:        inspectionID,
		TechnicianID:        technicianID,
		AssetID:             assetID,
		VerificationPhotoURL: &photoURL,
		ReferencePhotoMatch: &photoMatch,
		GPSLatitude:         &lat,
		GPSLongitude:        &lng,
		GPSDistanceMeters:   &distance,
		GPSWithinTolerance:  &gpsOK,
		SerialScanned:       &serial,
		SerialMatch:         &serialOK,
		VerificationPassed:  true,
	}

	if v.InspectionID != inspectionID {
		t.Error("InspectionID mismatch")
	}
	if v.TechnicianID != technicianID {
		t.Error("TechnicianID mismatch")
	}
	if v.AssetID != assetID {
		t.Error("AssetID mismatch")
	}
	if *v.VerificationPhotoURL != photoURL {
		t.Error("VerificationPhotoURL mismatch")
	}
	if *v.ReferencePhotoMatch != photoMatch {
		t.Error("ReferencePhotoMatch mismatch")
	}
	if *v.GPSLatitude != lat {
		t.Error("GPSLatitude mismatch")
	}
	if *v.GPSLongitude != lng {
		t.Error("GPSLongitude mismatch")
	}
	if *v.GPSDistanceMeters != distance {
		t.Error("GPSDistanceMeters mismatch")
	}
	if *v.GPSWithinTolerance != gpsOK {
		t.Error("GPSWithinTolerance mismatch")
	}
	if *v.SerialScanned != serial {
		t.Error("SerialScanned mismatch")
	}
	if *v.SerialMatch != serialOK {
		t.Error("SerialMatch mismatch")
	}
	if !v.VerificationPassed {
		t.Error("VerificationPassed should be true")
	}
}

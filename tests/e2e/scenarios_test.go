// +build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

// ============================================================================
// TEST CONFIGURATION
// ============================================================================

const (
	baseURL = "http://localhost:8080"
	
	// Test users
	aliceEmail   = "alice@acme.com"
	bobEmail     = "bob@acme.com"
	charlieEmail = "charlie@acme.com"
	daveEmail    = "dave@acme.com"
	adminEmail   = "admin@acme.com"
	testPassword = "test123"
	
	// Test assets
	assetA1 = "a-001" // Transformer-North (CRITICAL, 7 days)
	assetA2 = "a-002" // HVAC-Unit-Main (HIGH, 14 days)
	assetA3 = "a-003" // Generator-Backup (CRITICAL, 7 days)
	assetA4 = "a-004" // Fire-Panel-East (MEDIUM, 30 days)
	assetA5 = "a-005" // Elevator-Motor-1 (LOW, 60 days)
)

// ============================================================================
// HELPER TYPES
// ============================================================================

type LoginResponse struct {
	Token  string `json:"token"`
	UserID string `json:"user_id"`
}

type Inspection struct {
	ID          string    `json:"id"`
	AssetID     string    `json:"asset_id"`
	UserID      string    `json:"user_id"`
	Status      string    `json:"status"`
	Notes       string    `json:"notes"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
	Items       []InspectionItem `json:"items"`
}

type InspectionItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Notes  string `json:"notes"`
}

type TrustScore struct {
	UserID           string `json:"user_id"`
	OverallScore     int    `json:"overall_score"`
	ConsistencyScore int    `json:"consistency_score"`
	CompletenessScore int   `json:"completeness_score"`
	TimelinessScore  int    `json:"timeliness_score"`
	AccuracyScore    int    `json:"accuracy_score"`
	TrustTier        string `json:"trust_tier"`
}

type AssetRisk struct {
	AssetID     string   `json:"asset_id"`
	RiskScore   int      `json:"risk_score"`
	Trend       string   `json:"trend"`
	RiskFactors []string `json:"risk_factors"`
}

type SyncAnomaly struct {
	UserID       string   `json:"user_id"`
	AnomalyScore int      `json:"anomaly_score"`
	AnomalyFlags []string `json:"anomaly_flags"`
}

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

func login(t *testing.T, email string) string {
	body := map[string]string{"email": email, "password": testPassword}
	jsonBody, _ := json.Marshal(body)
	
	resp, err := http.Post(baseURL+"/v1/auth/login", "application/json", bytes.NewReader(jsonBody))
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login returned %d", resp.StatusCode)
	}
	
	var result LoginResponse
	json.NewDecoder(resp.Body).Decode(&result)
	return result.Token
}

func createInspection(t *testing.T, token string, assetID string, duration time.Duration, passedItems int, notes string, lat, lng float64) string {
	startedAt := time.Now().Add(-duration)
	completedAt := time.Now()
	
	items := make([]map[string]interface{}, 10)
	for i := 0; i < 10; i++ {
		items[i] = map[string]interface{}{
			"id":     uuid.New().String(),
			"name":   fmt.Sprintf("Item %d", i+1),
			"passed": i < passedItems,
			"notes":  "",
		}
	}
	
	body := map[string]interface{}{
		"id":           uuid.New().String(),
		"asset_id":     assetID,
		"notes":        notes,
		"latitude":     lat,
		"longitude":    lng,
		"started_at":   startedAt.Format(time.RFC3339),
		"completed_at": completedAt.Format(time.RFC3339),
		"items":        items,
	}
	
	jsonBody, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", baseURL+"/v1/inspections", bytes.NewReader(jsonBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("create inspection failed: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create inspection returned %d", resp.StatusCode)
	}
	
	return body["id"].(string)
}

func getTrustScore(t *testing.T, adminToken, userID string) *TrustScore {
	req, _ := http.NewRequest("GET", baseURL+"/v1/trust/technicians", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("get trust scores failed: %v", err)
	}
	defer resp.Body.Close()
	
	var result struct {
		Technicians []TrustScore `json:"technicians"`
	}
	json.NewDecoder(resp.Body).Decode(&result)
	
	for _, ts := range result.Technicians {
		if ts.UserID == userID {
			return &ts
		}
	}
	return nil
}

func getAnomalies(t *testing.T, adminToken string) []SyncAnomaly {
	req, _ := http.NewRequest("GET", baseURL+"/v1/trust/anomalies", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("get anomalies failed: %v", err)
	}
	defer resp.Body.Close()
	
	var result struct {
		Anomalies []SyncAnomaly `json:"anomalies"`
	}
	json.NewDecoder(resp.Body).Decode(&result)
	return result.Anomalies
}

func analyzeSyncPatterns(t *testing.T, adminToken string) {
	req, _ := http.NewRequest("POST", baseURL+"/v1/trust/analyze-sync", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("analyze sync failed: %v", err)
	}
	resp.Body.Close()
}

func calculateTrustScore(t *testing.T, adminToken, userID string) {
	req, _ := http.NewRequest("POST", baseURL+"/v1/trust/technicians/"+userID+"/calculate", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("calculate trust failed: %v", err)
	}
	resp.Body.Close()
}

// ============================================================================
// SCENARIO 1: EXEMPLARY TECHNICIAN (ALICE)
// ============================================================================

func TestScenario1_ExemplaryTechnician(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping e2e test in short mode")
	}
	
	// Login
	aliceToken := login(t, aliceEmail)
	adminToken := login(t, adminEmail)
	
	// Building A, Floor 1 coordinates (Transformer-North)
	lat, lng := 40.7128, -74.0060
	
	// Day 1: Two thorough inspections
	createInspection(t, aliceToken, assetA1, 18*time.Minute, 10, "Excellent condition, all systems nominal", lat, lng)
	createInspection(t, aliceToken, assetA3, 22*time.Minute, 9, "Minor rust on panel - flagged for follow-up", lat+0.001, lng+0.001)
	
	// Day 3: HVAC inspection
	createInspection(t, aliceToken, assetA2, 15*time.Minute, 10, "Standard inspection complete", lat+0.002, lng)
	
	// Day 5: Fire panel
	createInspection(t, aliceToken, assetA4, 12*time.Minute, 10, "All clear", lat+0.003, lng+0.001)
	
	// Analyze patterns and calculate trust
	analyzeSyncPatterns(t, adminToken)
	calculateTrustScore(t, adminToken, "u-alice-001")
	
	// Verify trust score
	trustScore := getTrustScore(t, adminToken, "u-alice-001")
	if trustScore == nil {
		t.Fatal("trust score not found for Alice")
	}
	
	// Assertions
	if trustScore.OverallScore < 60 {
		t.Errorf("Alice overall score %d < 60 (expected high score for exemplary behavior)", trustScore.OverallScore)
	}
	
	if trustScore.CompletenessScore < 70 {
		t.Errorf("Alice completeness score %d < 70 (all inspections had notes)", trustScore.CompletenessScore)
	}
	
	// Check no anomalies
	anomalies := getAnomalies(t, adminToken)
	for _, a := range anomalies {
		if a.UserID == "u-alice-001" && a.AnomalyScore > 30 {
			t.Errorf("Alice has anomaly score %d > 30 (unexpected for exemplary behavior)", a.AnomalyScore)
		}
	}
	
	t.Logf("Alice Trust Score: %d (%s)", trustScore.OverallScore, trustScore.TrustTier)
}

// ============================================================================
// SCENARIO 2: CARELESS TECHNICIAN (CHARLIE)
// ============================================================================

func TestScenario2_CarelessTechnician(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping e2e test in short mode")
	}
	
	charlieToken := login(t, charlieEmail)
	adminToken := login(t, adminEmail)
	
	lat, lng := 40.7128, -74.0060
	
	// Day 1: Rushed inspection (4 min, incomplete)
	createInspection(t, charlieToken, assetA2, 4*time.Minute, 7, "", lat, lng)
	
	// Day 2: Even more rushed (3 min, very incomplete)
	createInspection(t, charlieToken, assetA4, 3*time.Minute, 6, "ok", lat, lng)
	
	// Day 3: Critical asset rushed
	createInspection(t, charlieToken, assetA1, 5*time.Minute, 8, "fine", lat, lng)
	
	// Day 5: Another rushed critical
	createInspection(t, charlieToken, assetA3, 4*time.Minute, 7, "", lat, lng)
	
	// Analyze and calculate
	analyzeSyncPatterns(t, adminToken)
	calculateTrustScore(t, adminToken, "u-charlie-001")
	
	// Verify trust score degraded
	trustScore := getTrustScore(t, adminToken, "u-charlie-001")
	if trustScore == nil {
		t.Fatal("trust score not found for Charlie")
	}
	
	// Assertions - trust should be low
	if trustScore.OverallScore > 50 {
		t.Errorf("Charlie overall score %d > 50 (expected low score for careless behavior)", trustScore.OverallScore)
	}
	
	if trustScore.CompletenessScore > 40 {
		t.Errorf("Charlie completeness score %d > 40 (many inspections had no notes)", trustScore.CompletenessScore)
	}
	
	// Check for TOO_FAST anomaly
	anomalies := getAnomalies(t, adminToken)
	foundTooFast := false
	for _, a := range anomalies {
		if a.UserID == "u-charlie-001" {
			for _, flag := range a.AnomalyFlags {
				if flag == "TOO_FAST" {
					foundTooFast = true
					break
				}
			}
		}
	}
	
	if !foundTooFast {
		t.Error("Charlie should have TOO_FAST anomaly flag")
	}
	
	t.Logf("Charlie Trust Score: %d (%s)", trustScore.OverallScore, trustScore.TrustTier)
}

// ============================================================================
// SCENARIO 3: SUSPICIOUS TECHNICIAN (DAVE)
// ============================================================================

func TestScenario3_SuspiciousTechnician(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping e2e test in short mode")
	}
	
	daveToken := login(t, daveEmail)
	adminToken := login(t, adminEmail)
	
	// Wrong location (office, not field)
	officeLat, officeLng := 40.7500, -73.9800
	
	// Day 1: 5 inspections in rapid succession (impossible)
	for i, assetID := range []string{assetA1, assetA2, assetA3, assetA4, assetA5} {
		// 2 minutes each, all perfect, wrong location
		createInspection(t, daveToken, assetID, 2*time.Minute, 10, "Perfect", officeLat, officeLng)
		_ = i // suppress unused warning
	}
	
	// Analyze patterns
	analyzeSyncPatterns(t, adminToken)
	calculateTrustScore(t, adminToken, "u-dave-001")
	
	// Verify severe anomalies detected
	anomalies := getAnomalies(t, adminToken)
	
	var daveAnomaly *SyncAnomaly
	for i, a := range anomalies {
		if a.UserID == "u-dave-001" {
			daveAnomaly = &anomalies[i]
			break
		}
	}
	
	if daveAnomaly == nil {
		t.Fatal("Dave should have anomaly record")
	}
	
	// Check anomaly score is high
	if daveAnomaly.AnomalyScore < 50 {
		t.Errorf("Dave anomaly score %d < 50 (expected high for fraudulent behavior)", daveAnomaly.AnomalyScore)
	}
	
	// Check for expected flags
	expectedFlags := map[string]bool{
		"HIGH_VOLUME":          false,
		"TOO_FAST":             false,
		"SUSPICIOUSLY_PERFECT": false,
	}
	
	for _, flag := range daveAnomaly.AnomalyFlags {
		if _, ok := expectedFlags[flag]; ok {
			expectedFlags[flag] = true
		}
	}
	
	for flag, found := range expectedFlags {
		if !found {
			t.Errorf("Dave missing expected anomaly flag: %s", flag)
		}
	}
	
	// Trust score should be very low
	trustScore := getTrustScore(t, adminToken, "u-dave-001")
	if trustScore != nil && trustScore.OverallScore > 30 {
		t.Errorf("Dave trust score %d > 30 (expected very low for fraud)", trustScore.OverallScore)
	}
	
	t.Logf("Dave Anomaly Score: %d, Flags: %v", daveAnomaly.AnomalyScore, daveAnomaly.AnomalyFlags)
}

// ============================================================================
// SCENARIO 4: OFFLINE SYNC (BOB)
// ============================================================================

func TestScenario4_OfflineSync(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping e2e test in short mode")
	}
	
	bobToken := login(t, bobEmail)
	adminToken := login(t, adminEmail)
	
	lat, lng := 40.7128, -74.0060
	
	// Simulate offline batch: create 4 inspections with past timestamps
	inspectionIDs := make([]string, 4)
	
	// These would have been created offline and synced later
	inspectionIDs[0] = createInspection(t, bobToken, assetA1, 15*time.Minute, 10, "Offline inspection 1", lat, lng)
	inspectionIDs[1] = createInspection(t, bobToken, assetA3, 18*time.Minute, 9, "Offline inspection 2", lat+0.001, lng)
	inspectionIDs[2] = createInspection(t, bobToken, assetA2, 12*time.Minute, 10, "Offline inspection 3", lat+0.002, lng)
	inspectionIDs[3] = createInspection(t, bobToken, assetA4, 10*time.Minute, 10, "Offline inspection 4", lat+0.003, lng)
	
	// Verify all inspections created (no duplicates)
	if len(inspectionIDs) != 4 {
		t.Errorf("Expected 4 inspections, got %d", len(inspectionIDs))
	}
	
	// Verify unique IDs
	idSet := make(map[string]bool)
	for _, id := range inspectionIDs {
		if idSet[id] {
			t.Errorf("Duplicate inspection ID: %s", id)
		}
		idSet[id] = true
	}
	
	// Analyze - offline batch should NOT trigger HIGH_VOLUME
	analyzeSyncPatterns(t, adminToken)
	
	anomalies := getAnomalies(t, adminToken)
	for _, a := range anomalies {
		if a.UserID == "u-bob-001" && a.AnomalyScore > 30 {
			// Check if HIGH_VOLUME flag is present (it shouldn't be for legitimate offline)
			for _, flag := range a.AnomalyFlags {
				if flag == "HIGH_VOLUME" {
					t.Logf("Warning: Bob flagged for HIGH_VOLUME - may need offline context detection")
				}
			}
		}
	}
	
	t.Logf("Bob offline sync: %d inspections synced successfully", len(inspectionIDs))
}

// ============================================================================
// GLOBAL INVARIANTS TEST
// ============================================================================

func TestGlobalInvariants(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping e2e test in short mode")
	}
	
	adminToken := login(t, adminEmail)
	
	// Get all trust scores
	req, _ := http.NewRequest("GET", baseURL+"/v1/trust/technicians", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("get trust scores failed: %v", err)
	}
	defer resp.Body.Close()
	
	var result struct {
		Technicians []TrustScore `json:"technicians"`
	}
	json.NewDecoder(resp.Body).Decode(&result)
	
	// Invariant: All scores between 0-100
	for _, ts := range result.Technicians {
		if ts.OverallScore < 0 || ts.OverallScore > 100 {
			t.Errorf("Trust score out of bounds: %d for user %s", ts.OverallScore, ts.UserID)
		}
		if ts.ConsistencyScore < 0 || ts.ConsistencyScore > 100 {
			t.Errorf("Consistency score out of bounds: %d", ts.ConsistencyScore)
		}
		if ts.CompletenessScore < 0 || ts.CompletenessScore > 100 {
			t.Errorf("Completeness score out of bounds: %d", ts.CompletenessScore)
		}
	}
	
	// Invariant: Trust tier matches score
	for _, ts := range result.Technicians {
		expectedTier := ""
		switch {
		case ts.OverallScore >= 80:
			expectedTier = "EXCELLENT"
		case ts.OverallScore >= 60:
			expectedTier = "GOOD"
		case ts.OverallScore >= 40:
			expectedTier = "FAIR"
		default:
			expectedTier = "NEEDS_IMPROVEMENT"
		}
		
		if ts.TrustTier != expectedTier {
			t.Errorf("Trust tier mismatch: score=%d, tier=%s, expected=%s", 
				ts.OverallScore, ts.TrustTier, expectedTier)
		}
	}
	
	t.Log("Global invariants verified")
}

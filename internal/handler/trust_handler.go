package handler

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// TRUST HANDLER - Intelligence Layer
// Tamper detection, trust scoring, anomaly detection
// ============================================================================

type TrustHandler struct {
	db          *sql.DB
	logger      *slog.Logger
	auditLogger *audit.Logger
}

func NewTrustHandler(db *sql.DB, logger *slog.Logger, auditLogger *audit.Logger) *TrustHandler {
	return &TrustHandler{
		db:          db,
		logger:      logger,
		auditLogger: auditLogger,
	}
}

// ============================================================================
// INTEGRITY VERIFICATION
// ============================================================================

type IntegrityReport struct {
	InspectionID     uuid.UUID   `json:"inspection_id"`
	ContentHash      string      `json:"content_hash"`
	ExpectedHash     string      `json:"expected_hash"`
	ChainValid       bool        `json:"chain_valid"`
	PreviousHash     string      `json:"previous_hash"`
	IntegrityFlags   []string    `json:"integrity_flags"`
	ConfidenceScore  int         `json:"confidence_score"`
	VerifiedAt       time.Time   `json:"verified_at"`
}

// POST /v1/trust/verify/{id} - Verify inspection integrity
func (h *TrustHandler) VerifyInspection(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	idStr := chi.URLParam(r, "id")
	inspID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid inspection ID")
		return
	}

	report, err := h.verifyInspectionIntegrity(r.Context(), inspID)
	if err != nil {
		if err == sql.ErrNoRows {
			h.respondError(w, http.StatusNotFound, "inspection not found")
			return
		}
		h.logger.Error("failed to verify inspection", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.respondJSON(w, http.StatusOK, report)
}

func (h *TrustHandler) verifyInspectionIntegrity(ctx context.Context, inspID uuid.UUID) (*IntegrityReport, error) {
	var report IntegrityReport
	report.InspectionID = inspID
	report.VerifiedAt = time.Now().UTC()
	report.IntegrityFlags = []string{}

	// Get inspection data
	var assetID, userID uuid.UUID
	var status, notes sql.NullString
	var storedHash, prevHash sql.NullString
	var startedAt time.Time
	var completedAt sql.NullTime
	var lat, lng sql.NullFloat64
	var chainSeq sql.NullInt64
	var confScore sql.NullInt64

	err := h.db.QueryRowContext(ctx, `
		SELECT asset_id, user_id, status, notes, started_at, completed_at,
		       latitude, longitude, content_hash, previous_hash, chain_sequence,
		       confidence_score
		FROM inspections WHERE id = $1
	`, inspID).Scan(&assetID, &userID, &status, &notes, &startedAt, &completedAt,
		&lat, &lng, &storedHash, &prevHash, &chainSeq, &confScore)
	if err != nil {
		return nil, err
	}

	// Calculate content hash
	hashData := fmt.Sprintf("%s|%s|%s|%s|%s|%v|%v",
		inspID, assetID, userID, status.String, startedAt.Format(time.RFC3339),
		lat.Float64, lng.Float64)
	
	hash := sha256.Sum256([]byte(hashData))
	report.ContentHash = hex.EncodeToString(hash[:])
	report.ExpectedHash = storedHash.String

	// Check hash match
	if storedHash.Valid && storedHash.String != report.ContentHash {
		report.IntegrityFlags = append(report.IntegrityFlags, "HASH_MISMATCH")
	}

	// Verify chain
	report.ChainValid = true
	if prevHash.Valid {
		report.PreviousHash = prevHash.String
		// Verify previous inspection exists with matching hash
		var prevExists bool
		err := h.db.QueryRowContext(ctx, `
			SELECT EXISTS(SELECT 1 FROM inspections 
			              WHERE asset_id = $1 AND content_hash = $2 
			              AND chain_sequence = $3 - 1)
		`, assetID, prevHash.String, chainSeq.Int64).Scan(&prevExists)
		if err == nil && !prevExists {
			report.ChainValid = false
			report.IntegrityFlags = append(report.IntegrityFlags, "CHAIN_BROKEN")
		}
	}

	// Calculate confidence score
	report.ConfidenceScore = 100
	if len(report.IntegrityFlags) > 0 {
		report.ConfidenceScore -= len(report.IntegrityFlags) * 25
		if report.ConfidenceScore < 0 {
			report.ConfidenceScore = 0
		}
	}

	// Additional integrity checks
	if completedAt.Valid && completedAt.Time.Before(startedAt) {
		report.IntegrityFlags = append(report.IntegrityFlags, "TEMPORAL_ANOMALY")
		report.ConfidenceScore -= 20
	}

	// Update inspection with verification result
	_, err = h.db.ExecContext(ctx, `
		UPDATE inspections 
		SET integrity_verified = true, 
		    integrity_flags = $2,
		    confidence_score = $3
		WHERE id = $1
	`, inspID, report.IntegrityFlags, report.ConfidenceScore)
	if err != nil {
		h.logger.Error("failed to update integrity status", "error", err)
	}

	return &report, nil
}

// ============================================================================
// TECHNICIAN TRUST SCORES
// ============================================================================

type TechnicianTrustScore struct {
	UserID            uuid.UUID `json:"user_id"`
	Email             string    `json:"email"`
	OverallScore      int       `json:"overall_score"`
	ConsistencyScore  int       `json:"consistency_score"`
	CompletenessScore int       `json:"completeness_score"`
	TimelinessScore   int       `json:"timeliness_score"`
	AccuracyScore     int       `json:"accuracy_score"`
	TotalInspections  int       `json:"total_inspections"`
	FlaggedInspections int      `json:"flagged_inspections"`
	TrustTier         string    `json:"trust_tier"`
	LastCalculated    time.Time `json:"last_calculated"`
}

// GET /v1/trust/technicians - Get technician trust scores
func (h *TrustHandler) GetTechnicianTrustScores(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT u.id, u.email, ts.overall_score, ts.consistency_score,
		       ts.completeness_score, ts.timeliness_score, ts.accuracy_score,
		       ts.total_inspections, ts.flagged_inspections, ts.last_calculated_at
		FROM users u
		LEFT JOIN technician_trust_scores ts ON ts.user_id = u.id
		WHERE u.role = 'TECHNICIAN' AND u.is_active = true
		ORDER BY COALESCE(ts.overall_score, 50) DESC
	`)
	if err != nil {
		h.logger.Error("failed to get trust scores", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	var scores []TechnicianTrustScore
	for rows.Next() {
		var s TechnicianTrustScore
		var overall, consistency, completeness, timeliness, accuracy sql.NullInt64
		var total, flagged sql.NullInt64
		var lastCalc sql.NullTime

		if err := rows.Scan(&s.UserID, &s.Email, &overall, &consistency,
			&completeness, &timeliness, &accuracy, &total, &flagged, &lastCalc); err != nil {
			continue
		}

		s.OverallScore = int(overall.Int64)
		if !overall.Valid {
			s.OverallScore = 50 // Default
		}
		s.ConsistencyScore = int(consistency.Int64)
		s.CompletenessScore = int(completeness.Int64)
		s.TimelinessScore = int(timeliness.Int64)
		s.AccuracyScore = int(accuracy.Int64)
		s.TotalInspections = int(total.Int64)
		s.FlaggedInspections = int(flagged.Int64)
		if lastCalc.Valid {
			s.LastCalculated = lastCalc.Time
		}

		// Calculate trust tier
		switch {
		case s.OverallScore >= 80:
			s.TrustTier = "EXCELLENT"
		case s.OverallScore >= 60:
			s.TrustTier = "GOOD"
		case s.OverallScore >= 40:
			s.TrustTier = "FAIR"
		default:
			s.TrustTier = "NEEDS_IMPROVEMENT"
		}

		scores = append(scores, s)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"technicians": scores,
		"count":       len(scores),
	})
}

// POST /v1/trust/technicians/{id}/calculate - Recalculate trust score
func (h *TrustHandler) CalculateTrustScore(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	idStr := chi.URLParam(r, "id")
	userID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid user ID")
		return
	}

	score, err := h.calculateTechnicianTrust(r.Context(), userID)
	if err != nil {
		h.logger.Error("failed to calculate trust score", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.respondJSON(w, http.StatusOK, score)
}

func (h *TrustHandler) calculateTechnicianTrust(ctx context.Context, userID uuid.UUID) (*TechnicianTrustScore, error) {
	score := &TechnicianTrustScore{UserID: userID, LastCalculated: time.Now().UTC()}

	// Get user email
	err := h.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&score.Email)
	if err != nil {
		return nil, err
	}

	// Get inspection stats (last 90 days)
	var totalInsp, completedOnTime, withNotes, flagged int
	var avgDuration sql.NullFloat64

	err = h.db.QueryRowContext(ctx, `
		SELECT 
			COUNT(*) as total,
			COUNT(CASE WHEN completed_at IS NOT NULL THEN 1 END) as completed,
			COUNT(CASE WHEN notes IS NOT NULL AND notes != '' THEN 1 END) as with_notes,
			COUNT(CASE WHEN confidence_score < 70 THEN 1 END) as flagged,
			AVG(EXTRACT(EPOCH FROM (completed_at - started_at))) as avg_duration
		FROM inspections
		WHERE user_id = $1 AND started_at > NOW() - INTERVAL '90 days'
	`, userID).Scan(&totalInsp, &completedOnTime, &withNotes, &flagged, &avgDuration)
	if err != nil {
		return nil, err
	}

	score.TotalInspections = totalInsp
	score.FlaggedInspections = flagged

	// Calculate component scores
	if totalInsp > 0 {
		// Completeness: % with notes and proper data
		score.CompletenessScore = min(100, (withNotes*100)/totalInsp)

		// Timeliness: % completed (not left as draft)
		score.TimelinessScore = min(100, (completedOnTime*100)/totalInsp)

		// Accuracy: inverse of flagged ratio
		score.AccuracyScore = max(0, 100-((flagged*100)/totalInsp))

		// Consistency: based on inspection frequency variance
		score.ConsistencyScore = h.calculateConsistencyScore(ctx, userID)
	} else {
		// New technician defaults
		score.CompletenessScore = 50
		score.TimelinessScore = 50
		score.AccuracyScore = 50
		score.ConsistencyScore = 50
	}

	// Overall score (weighted average)
	score.OverallScore = (score.ConsistencyScore*25 + score.CompletenessScore*25 +
		score.TimelinessScore*25 + score.AccuracyScore*25) / 100

	// Trust tier
	switch {
	case score.OverallScore >= 80:
		score.TrustTier = "EXCELLENT"
	case score.OverallScore >= 60:
		score.TrustTier = "GOOD"
	case score.OverallScore >= 40:
		score.TrustTier = "FAIR"
	default:
		score.TrustTier = "NEEDS_IMPROVEMENT"
	}

	// Upsert trust score
	_, err = h.db.ExecContext(ctx, `
		INSERT INTO technician_trust_scores 
			(user_id, overall_score, consistency_score, completeness_score, 
			 timeliness_score, accuracy_score, total_inspections, flagged_inspections, last_calculated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			overall_score = EXCLUDED.overall_score,
			consistency_score = EXCLUDED.consistency_score,
			completeness_score = EXCLUDED.completeness_score,
			timeliness_score = EXCLUDED.timeliness_score,
			accuracy_score = EXCLUDED.accuracy_score,
			total_inspections = EXCLUDED.total_inspections,
			flagged_inspections = EXCLUDED.flagged_inspections,
			last_calculated_at = NOW()
	`, userID, score.OverallScore, score.ConsistencyScore, score.CompletenessScore,
		score.TimelinessScore, score.AccuracyScore, score.TotalInspections, score.FlaggedInspections)

	return score, err
}

func (h *TrustHandler) calculateConsistencyScore(ctx context.Context, userID uuid.UUID) int {
	// Get daily inspection counts for last 30 days
	rows, err := h.db.QueryContext(ctx, `
		SELECT DATE(started_at) as day, COUNT(*) as cnt
		FROM inspections
		WHERE user_id = $1 AND started_at > NOW() - INTERVAL '30 days'
		GROUP BY DATE(started_at)
		ORDER BY day
	`, userID)
	if err != nil {
		return 50
	}
	defer rows.Close()

	var counts []float64
	for rows.Next() {
		var day time.Time
		var cnt int
		if err := rows.Scan(&day, &cnt); err == nil {
			counts = append(counts, float64(cnt))
		}
	}

	if len(counts) < 5 {
		return 50 // Not enough data
	}

	// Calculate coefficient of variation (lower = more consistent)
	mean := 0.0
	for _, c := range counts {
		mean += c
	}
	mean /= float64(len(counts))

	variance := 0.0
	for _, c := range counts {
		variance += (c - mean) * (c - mean)
	}
	variance /= float64(len(counts))
	stdDev := math.Sqrt(variance)

	cv := stdDev / mean
	// Convert CV to score (CV of 0 = 100, CV of 1+ = 0)
	return max(0, min(100, int(100*(1-cv))))
}

// ============================================================================
// ASSET RISK SCORES
// ============================================================================

type AssetRiskScore struct {
	AssetID              uuid.UUID  `json:"asset_id"`
	AssetName            string     `json:"asset_name"`
	Location             string     `json:"location"`
	Criticality          string     `json:"criticality"`
	RiskScore            int        `json:"risk_score"`
	Trend                string     `json:"trend"`
	DaysSinceInspection  *int       `json:"days_since_inspection"`
	FailedItemRatio      float64    `json:"failed_item_ratio"`
	SLABreachCount       int        `json:"sla_breach_count"`
	PredictedFailureDate *time.Time `json:"predicted_failure_date"`
	ConfidenceLevel      float64    `json:"confidence_level"`
	RiskFactors          []string   `json:"risk_factors"`
}

// GET /v1/trust/assets/risk - Get asset risk scores
func (h *TrustHandler) GetAssetRiskScores(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	minRisk := 0
	if r.URL.Query().Get("min_risk") != "" {
		fmt.Sscanf(r.URL.Query().Get("min_risk"), "%d", &minRisk)
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT a.id, a.name, COALESCE(CONCAT(a.location_lat::text, ', ', a.location_lng::text), 'N/A') as location, a.criticality,
		       COALESCE(r.risk_score, 50) as risk_score,
		       COALESCE(r.trend, 'STABLE') as trend,
		       r.days_since_inspection,
		       COALESCE(r.failed_item_ratio, 0) as failed_ratio,
		       COALESCE(r.sla_breach_count, 0) as sla_breaches,
		       r.predicted_failure_date,
		       COALESCE(r.confidence_level, 0.5) as confidence,
		       COALESCE(r.risk_factors, '[]'::jsonb) as factors
		FROM assets a
		LEFT JOIN asset_risk_scores r ON r.asset_id = a.id
		WHERE a.is_active = true AND COALESCE(r.risk_score, 50) >= $1
		ORDER BY COALESCE(r.risk_score, 50) DESC
	`, minRisk)
	if err != nil {
		h.logger.Error("failed to get risk scores", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	var scores []AssetRiskScore
	for rows.Next() {
		var s AssetRiskScore
		var daysSince sql.NullInt64
		var predictedDate sql.NullTime
		var factorsJSON []byte

		if err := rows.Scan(&s.AssetID, &s.AssetName, &s.Location, &s.Criticality,
			&s.RiskScore, &s.Trend, &daysSince, &s.FailedItemRatio,
			&s.SLABreachCount, &predictedDate, &s.ConfidenceLevel, &factorsJSON); err != nil {
			continue
		}

		if daysSince.Valid {
			d := int(daysSince.Int64)
			s.DaysSinceInspection = &d
		}
		if predictedDate.Valid {
			s.PredictedFailureDate = &predictedDate.Time
		}
		json.Unmarshal(factorsJSON, &s.RiskFactors)

		scores = append(scores, s)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"assets": scores,
		"count":  len(scores),
	})
}

// POST /v1/trust/assets/{id}/calculate - Recalculate asset risk
func (h *TrustHandler) CalculateAssetRisk(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	idStr := chi.URLParam(r, "id")
	assetID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid asset ID")
		return
	}

	score, err := h.calculateAssetRisk(r.Context(), assetID)
	if err != nil {
		h.logger.Error("failed to calculate risk", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.respondJSON(w, http.StatusOK, score)
}

func (h *TrustHandler) calculateAssetRisk(ctx context.Context, assetID uuid.UUID) (*AssetRiskScore, error) {
	score := &AssetRiskScore{AssetID: assetID, RiskFactors: []string{}}

	// Get asset info
	var intervalDays int
	err := h.db.QueryRowContext(ctx, `
		SELECT name, location, criticality, inspection_interval_days
		FROM assets WHERE id = $1
	`, assetID).Scan(&score.AssetName, &score.Location, &score.Criticality, &intervalDays)
	if err != nil {
		return nil, err
	}

	// Get inspection history
	var lastInspection sql.NullTime
	var totalInsp, failedItems, totalItems int

	err = h.db.QueryRowContext(ctx, `
		SELECT 
			MAX(i.completed_at) as last_inspection,
			COUNT(DISTINCT i.id) as total_inspections,
			COUNT(CASE WHEN ii.passed = false THEN 1 END) as failed_items,
			COUNT(ii.id) as total_items
		FROM inspections i
		LEFT JOIN inspection_items ii ON ii.inspection_id = i.id
		WHERE i.asset_id = $1 AND i.status = 'SYNCED'
	`, assetID).Scan(&lastInspection, &totalInsp, &failedItems, &totalItems)
	if err != nil {
		return nil, err
	}

	// Calculate days since inspection
	if lastInspection.Valid {
		days := int(time.Since(lastInspection.Time).Hours() / 24)
		score.DaysSinceInspection = &days
	}

	// Calculate failed item ratio
	if totalItems > 0 {
		score.FailedItemRatio = float64(failedItems) / float64(totalItems)
	}

	// Calculate risk score
	riskScore := 50 // Base score

	// Factor 1: Days overdue
	if score.DaysSinceInspection != nil {
		overdue := *score.DaysSinceInspection - intervalDays
		if overdue > 0 {
			riskScore += min(30, overdue*2)
			score.RiskFactors = append(score.RiskFactors, fmt.Sprintf("OVERDUE_%d_DAYS", overdue))
			score.SLABreachCount++
		}
	} else {
		riskScore += 20 // Never inspected
		score.RiskFactors = append(score.RiskFactors, "NEVER_INSPECTED")
	}

	// Factor 2: Failed item ratio
	if score.FailedItemRatio > 0.3 {
		riskScore += 20
		score.RiskFactors = append(score.RiskFactors, "HIGH_FAILURE_RATE")
	} else if score.FailedItemRatio > 0.1 {
		riskScore += 10
		score.RiskFactors = append(score.RiskFactors, "MODERATE_FAILURE_RATE")
	}

	// Factor 3: Criticality multiplier
	switch score.Criticality {
	case "CRITICAL":
		riskScore = int(float64(riskScore) * 1.5)
	case "HIGH":
		riskScore = int(float64(riskScore) * 1.25)
	}

	score.RiskScore = min(100, max(0, riskScore))

	// Determine trend (compare to previous calculation)
	var prevScore sql.NullInt64
	h.db.QueryRowContext(ctx, `SELECT risk_score FROM asset_risk_scores WHERE asset_id = $1`, assetID).Scan(&prevScore)
	
	if prevScore.Valid {
		diff := score.RiskScore - int(prevScore.Int64)
		switch {
		case diff > 10:
			score.Trend = "DEGRADING"
		case diff < -10:
			score.Trend = "IMPROVING"
		default:
			score.Trend = "STABLE"
		}
	} else {
		score.Trend = "STABLE"
	}

	if score.RiskScore >= 80 {
		score.Trend = "CRITICAL"
	}

	// Confidence level based on data availability
	score.ConfidenceLevel = min(1.0, float64(totalInsp)/10.0)

	// Predict failure date (simple linear projection)
	if score.DaysSinceInspection != nil && score.RiskScore > 70 {
		daysToFailure := max(1, (100-score.RiskScore)*2)
		predicted := time.Now().AddDate(0, 0, daysToFailure)
		score.PredictedFailureDate = &predicted
	}

	// Upsert risk score
	factorsJSON, _ := json.Marshal(score.RiskFactors)
	_, err = h.db.ExecContext(ctx, `
		INSERT INTO asset_risk_scores 
			(asset_id, risk_score, trend, days_since_inspection, failed_item_ratio,
			 sla_breach_count, predicted_failure_date, confidence_level, risk_factors, last_calculated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (asset_id) DO UPDATE SET
			risk_score = EXCLUDED.risk_score,
			trend = EXCLUDED.trend,
			days_since_inspection = EXCLUDED.days_since_inspection,
			failed_item_ratio = EXCLUDED.failed_item_ratio,
			sla_breach_count = EXCLUDED.sla_breach_count,
			predicted_failure_date = EXCLUDED.predicted_failure_date,
			confidence_level = EXCLUDED.confidence_level,
			risk_factors = EXCLUDED.risk_factors,
			last_calculated_at = NOW()
	`, assetID, score.RiskScore, score.Trend, score.DaysSinceInspection, score.FailedItemRatio,
		score.SLABreachCount, score.PredictedFailureDate, score.ConfidenceLevel, factorsJSON)

	return score, err
}

// ============================================================================
// ANOMALY DETECTION
// ============================================================================

type SyncAnomaly struct {
	UserID           uuid.UUID `json:"user_id"`
	Email            string    `json:"email"`
	Date             time.Time `json:"date"`
	SyncCount        int       `json:"sync_count"`
	InspectionCount  int       `json:"inspection_count"`
	PerfectScoreRatio float64  `json:"perfect_score_ratio"`
	AnomalyScore     int       `json:"anomaly_score"`
	AnomalyFlags     []string  `json:"anomaly_flags"`
	TrustScore       int       `json:"trust_score"`
}

// GET /v1/trust/anomalies - Get suspicious activity
func (h *TrustHandler) GetAnomalies(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT u.id, u.email, sp.date, sp.sync_count, sp.inspection_count,
		       sp.perfect_score_ratio, sp.anomaly_score, sp.anomaly_flags,
		       COALESCE(ts.overall_score, 50) as trust_score
		FROM sync_patterns sp
		JOIN users u ON u.id = sp.user_id
		LEFT JOIN technician_trust_scores ts ON ts.user_id = u.id
		WHERE sp.anomaly_score >= 30
		ORDER BY sp.anomaly_score DESC, sp.date DESC
		LIMIT 100
	`)
	if err != nil {
		h.logger.Error("failed to get anomalies", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	var anomalies []SyncAnomaly
	for rows.Next() {
		var a SyncAnomaly
		var flagsJSON []byte
		var ratio sql.NullFloat64

		if err := rows.Scan(&a.UserID, &a.Email, &a.Date, &a.SyncCount,
			&a.InspectionCount, &ratio, &a.AnomalyScore, &flagsJSON, &a.TrustScore); err != nil {
			continue
		}

		a.PerfectScoreRatio = ratio.Float64
		json.Unmarshal(flagsJSON, &a.AnomalyFlags)
		anomalies = append(anomalies, a)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"anomalies": anomalies,
		"count":     len(anomalies),
	})
}

// POST /v1/trust/analyze-sync - Analyze sync patterns for anomalies
func (h *TrustHandler) AnalyzeSyncPatterns(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	// Analyze last 7 days
	analyzed, err := h.analyzeSyncPatterns(r.Context())
	if err != nil {
		h.logger.Error("failed to analyze patterns", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"message":  "sync patterns analyzed",
		"analyzed": analyzed,
	})
}

func (h *TrustHandler) analyzeSyncPatterns(ctx context.Context) (int, error) {
	// Get sync data grouped by user and day
	rows, err := h.db.QueryContext(ctx, `
		SELECT 
			technician_id,
			DATE(synced_at) as sync_date,
			COUNT(*) as sync_count,
			COUNT(DISTINCT id) as inspection_count,
			AVG(EXTRACT(EPOCH FROM (completed_at - started_at))) as avg_duration,
			COUNT(CASE WHEN confidence_score >= 95 THEN 1 END)::float / NULLIF(COUNT(*), 0) as perfect_ratio
		FROM inspections
		WHERE synced_at > NOW() - INTERVAL '7 days' AND status = 'SYNCED'
		GROUP BY technician_id, DATE(synced_at)
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	analyzed := 0
	for rows.Next() {
		var userID uuid.UUID
		var syncDate time.Time
		var syncCount, inspCount int
		var avgDuration, perfectRatio sql.NullFloat64

		if err := rows.Scan(&userID, &syncDate, &syncCount, &inspCount, &avgDuration, &perfectRatio); err != nil {
			continue
		}

		// Calculate anomaly score
		anomalyScore := 0
		var flags []string

		// Flag 1: Too many inspections per day (>20 is suspicious)
		if inspCount > 20 {
			anomalyScore += 30
			flags = append(flags, "HIGH_VOLUME")
		}

		// Flag 2: Perfect score ratio too high (>80% is suspicious)
		if perfectRatio.Valid && perfectRatio.Float64 > 0.8 {
			anomalyScore += 25
			flags = append(flags, "SUSPICIOUSLY_PERFECT")
		}

		// Flag 3: Inspections too fast (<60 seconds average)
		if avgDuration.Valid && avgDuration.Float64 < 60 {
			anomalyScore += 35
			flags = append(flags, "TOO_FAST")
		}

		// Flag 4: Multiple syncs in short time
		if syncCount > inspCount*2 {
			anomalyScore += 10
			flags = append(flags, "EXCESSIVE_SYNCS")
		}

		flagsJSON, _ := json.Marshal(flags)

		// Upsert pattern
		_, err := h.db.ExecContext(ctx, `
			INSERT INTO sync_patterns 
				(user_id, date, sync_count, inspection_count, avg_inspection_duration_seconds,
				 perfect_score_ratio, anomaly_score, anomaly_flags)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (user_id, date) DO UPDATE SET
				sync_count = EXCLUDED.sync_count,
				inspection_count = EXCLUDED.inspection_count,
				avg_inspection_duration_seconds = EXCLUDED.avg_inspection_duration_seconds,
				perfect_score_ratio = EXCLUDED.perfect_score_ratio,
				anomaly_score = EXCLUDED.anomaly_score,
				anomaly_flags = EXCLUDED.anomaly_flags
		`, userID, syncDate, syncCount, inspCount, avgDuration, perfectRatio, anomalyScore, flagsJSON)

		if err == nil {
			analyzed++
		}
	}

	return analyzed, nil
}

// ============================================================================
// DEVICE REGISTRATION
// ============================================================================

type DeviceInfo struct {
	ID                uuid.UUID `json:"id"`
	UserID            uuid.UUID `json:"user_id"`
	DeviceFingerprint string    `json:"device_fingerprint"`
	DeviceName        string    `json:"device_name"`
	DeviceModel       string    `json:"device_model"`
	OSVersion         string    `json:"os_version"`
	AppVersion        string    `json:"app_version"`
	IsTrusted         bool      `json:"is_trusted"`
	TrustScore        int       `json:"trust_score"`
	FirstSeen         time.Time `json:"first_seen"`
	LastSeen          time.Time `json:"last_seen"`
}

// GET /v1/trust/devices - List registered devices
func (h *TrustHandler) ListDevices(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, user_id, device_fingerprint, device_name, device_model,
		       os_version, app_version, is_trusted, trust_score, first_seen_at, last_seen_at
		FROM device_registrations
		ORDER BY last_seen_at DESC
	`)
	if err != nil {
		h.logger.Error("failed to list devices", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	var devices []DeviceInfo
	for rows.Next() {
		var d DeviceInfo
		var name, model, osVer, appVer sql.NullString

		if err := rows.Scan(&d.ID, &d.UserID, &d.DeviceFingerprint, &name, &model,
			&osVer, &appVer, &d.IsTrusted, &d.TrustScore, &d.FirstSeen, &d.LastSeen); err != nil {
			continue
		}

		d.DeviceName = name.String
		d.DeviceModel = model.String
		d.OSVersion = osVer.String
		d.AppVersion = appVer.String
		devices = append(devices, d)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"devices": devices,
		"count":   len(devices),
	})
}

// PATCH /v1/trust/devices/{id}/trust - Update device trust status
func (h *TrustHandler) UpdateDeviceTrust(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	idStr := chi.URLParam(r, "id")
	deviceID, err := uuid.Parse(idStr)
	if err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid device ID")
		return
	}

	var req struct {
		IsTrusted  *bool `json:"is_trusted"`
		TrustScore *int  `json:"trust_score"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.IsTrusted != nil {
		_, err = h.db.ExecContext(r.Context(), `
			UPDATE device_registrations SET is_trusted = $2 WHERE id = $1
		`, deviceID, *req.IsTrusted)
	}
	if req.TrustScore != nil {
		_, err = h.db.ExecContext(r.Context(), `
			UPDATE device_registrations SET trust_score = $2 WHERE id = $1
		`, deviceID, *req.TrustScore)
	}

	if err != nil {
		h.logger.Error("failed to update device", "error", err)
		h.respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	userID, _ := auth.GetUserID(r.Context())
	h.auditLogger.Log(r.Context(), audit.Entry{
		Action:       "DEVICE_TRUST_UPDATED",
		UserID:       &userID,
		ResourceType: "device",
		ResourceID:   &deviceID,
		Metadata:     map[string]interface{}{"is_trusted": req.IsTrusted, "trust_score": req.TrustScore},
	})

	w.WriteHeader(http.StatusNoContent)
}

// ============================================================================
// EXECUTIVE DASHBOARD
// ============================================================================

type ExecutiveSummary struct {
	GeneratedAt         time.Time `json:"generated_at"`
	HighRiskAssets      int       `json:"high_risk_assets"`
	CriticalAssets      int       `json:"critical_trend_assets"`
	SuspiciousActivity  int       `json:"suspicious_activity_count"`
	LowTrustTechnicians int       `json:"low_trust_technicians"`
	IntegrityIssues     int       `json:"integrity_issues"`
	TopRisks            []string  `json:"top_risks"`
	Recommendations     []string  `json:"recommendations"`
}

// GET /v1/trust/executive-summary - High-level trust overview
func (h *TrustHandler) GetExecutiveSummary(w http.ResponseWriter, r *http.Request) {
	role, ok := auth.GetUserRole(r.Context())
	if !ok || role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	summary := ExecutiveSummary{
		GeneratedAt:     time.Now().UTC(),
		TopRisks:        []string{},
		Recommendations: []string{},
	}

	// High risk assets
	h.db.QueryRowContext(r.Context(), `
		SELECT COUNT(*) FROM asset_risk_scores WHERE risk_score >= 70
	`).Scan(&summary.HighRiskAssets)

	// Critical trend assets
	h.db.QueryRowContext(r.Context(), `
		SELECT COUNT(*) FROM asset_risk_scores WHERE trend = 'CRITICAL'
	`).Scan(&summary.CriticalAssets)

	// Suspicious activity (last 7 days)
	h.db.QueryRowContext(r.Context(), `
		SELECT COUNT(DISTINCT user_id) FROM sync_patterns 
		WHERE anomaly_score >= 50 AND date > NOW() - INTERVAL '7 days'
	`).Scan(&summary.SuspiciousActivity)

	// Low trust technicians
	h.db.QueryRowContext(r.Context(), `
		SELECT COUNT(*) FROM technician_trust_scores WHERE overall_score < 40
	`).Scan(&summary.LowTrustTechnicians)

	// Integrity issues
	h.db.QueryRowContext(r.Context(), `
		SELECT COUNT(*) FROM inspections 
		WHERE integrity_verified = true AND confidence_score < 70
	`).Scan(&summary.IntegrityIssues)

	// Generate top risks
	if summary.HighRiskAssets > 0 {
		summary.TopRisks = append(summary.TopRisks, 
			fmt.Sprintf("%d assets at high risk of failure", summary.HighRiskAssets))
	}
	if summary.SuspiciousActivity > 0 {
		summary.TopRisks = append(summary.TopRisks,
			fmt.Sprintf("%d technicians with suspicious sync patterns", summary.SuspiciousActivity))
	}
	if summary.IntegrityIssues > 0 {
		summary.TopRisks = append(summary.TopRisks,
			fmt.Sprintf("%d inspections with integrity concerns", summary.IntegrityIssues))
	}

	// Generate recommendations
	if summary.HighRiskAssets > 5 {
		summary.Recommendations = append(summary.Recommendations,
			"Schedule immediate inspections for critical assets")
	}
	if summary.LowTrustTechnicians > 0 {
		summary.Recommendations = append(summary.Recommendations,
			"Review training for technicians with low trust scores")
	}
	if summary.SuspiciousActivity > 0 {
		summary.Recommendations = append(summary.Recommendations,
			"Investigate flagged sync patterns for potential fraud")
	}

	h.respondJSON(w, http.StatusOK, summary)
}

// ============================================================================
// HELPERS
// ============================================================================

func (h *TrustHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *TrustHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

// Sort helper for risk factors
func sortRiskFactors(factors []string) {
	sort.Strings(factors)
}

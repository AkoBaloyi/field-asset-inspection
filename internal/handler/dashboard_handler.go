package handler

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/yourorg/field-asset-inspection/internal/auth"
)

// ============================================================================
// DASHBOARD HANDLER - Analytics and reporting for admins
// ============================================================================

type DashboardHandler struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewDashboardHandler(db *sql.DB, logger *slog.Logger) *DashboardHandler {
	return &DashboardHandler{db: db, logger: logger}
}

// Dashboard DTOs
type DashboardStats struct {
	TotalInspections     int     `json:"total_inspections"`
	CompletedToday       int     `json:"completed_today"`
	CompletedThisWeek    int     `json:"completed_this_week"`
	CompletedThisMonth   int     `json:"completed_this_month"`
	PendingSync          int     `json:"pending_sync"`
	FailureRate          float64 `json:"failure_rate_percent"`
	AverageItemsPerInsp  float64 `json:"avg_items_per_inspection"`
	ActiveTechnicians    int     `json:"active_technicians"`
	TotalAssets          int     `json:"total_assets"`
	CriticalAssets       int     `json:"critical_assets"`
}

type InspectionsByStatus struct {
	Draft     int `json:"draft"`
	Completed int `json:"completed"`
	Synced    int `json:"synced"`
}

type InspectionsByDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type TopTechnician struct {
	ID               string `json:"id"`
	Email            string `json:"email"`
	InspectionCount  int    `json:"inspection_count"`
	AvgItemsPerInsp  float64 `json:"avg_items_per_inspection"`
}

type AssetByCriticality struct {
	Criticality string `json:"criticality"`
	Count       int    `json:"count"`
}

type FailedItem struct {
	InspectionID string `json:"inspection_id"`
	AssetName    string `json:"asset_name"`
	CheckName    string `json:"check_name"`
	Notes        string `json:"notes,omitempty"`
	InspectedAt  string `json:"inspected_at"`
}

type DashboardResponse struct {
	Stats               DashboardStats       `json:"stats"`
	ByStatus            InspectionsByStatus  `json:"by_status"`
	Last7Days           []InspectionsByDay   `json:"last_7_days"`
	TopTechnicians      []TopTechnician      `json:"top_technicians"`
	AssetsByCriticality []AssetByCriticality `json:"assets_by_criticality"`
	RecentFailures      []FailedItem         `json:"recent_failures"`
	GeneratedAt         string               `json:"generated_at"`
}

// GetStats handles GET /dashboard/stats (Admin only)
func (h *DashboardHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	ctx := r.Context()
	now := time.Now().UTC()
	today := now.Truncate(24 * time.Hour)
	weekAgo := today.AddDate(0, 0, -7)
	monthAgo := today.AddDate(0, -1, 0)

	response := DashboardResponse{
		GeneratedAt: now.Format(time.RFC3339),
	}

	// Get main stats
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections").Scan(&response.Stats.TotalInspections)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections WHERE completed_at >= $1", today).Scan(&response.Stats.CompletedToday)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections WHERE completed_at >= $1", weekAgo).Scan(&response.Stats.CompletedThisWeek)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections WHERE completed_at >= $1", monthAgo).Scan(&response.Stats.CompletedThisMonth)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections WHERE status = 'DRAFT'").Scan(&response.Stats.PendingSync)
	h.db.QueryRowContext(ctx, "SELECT COUNT(DISTINCT technician_id) FROM inspections WHERE completed_at >= $1", weekAgo).Scan(&response.Stats.ActiveTechnicians)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM assets WHERE is_active = true").Scan(&response.Stats.TotalAssets)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM assets WHERE is_active = true AND criticality = 'CRITICAL'").Scan(&response.Stats.CriticalAssets)

	// Calculate failure rate
	var totalItems, failedItems int
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspection_items WHERE is_pass IS NOT NULL").Scan(&totalItems)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspection_items WHERE is_pass = false").Scan(&failedItems)
	if totalItems > 0 {
		response.Stats.FailureRate = float64(failedItems) / float64(totalItems) * 100
	}

	// Average items per inspection
	h.db.QueryRowContext(ctx, `
		SELECT COALESCE(AVG(item_count), 0) FROM (
			SELECT COUNT(*) as item_count FROM inspection_items GROUP BY inspection_id
		) sub
	`).Scan(&response.Stats.AverageItemsPerInsp)

	// By status
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections WHERE status = 'DRAFT'").Scan(&response.ByStatus.Draft)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections WHERE status = 'COMPLETED'").Scan(&response.ByStatus.Completed)
	h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM inspections WHERE status = 'SYNCED'").Scan(&response.ByStatus.Synced)

	// Last 7 days trend
	response.Last7Days = make([]InspectionsByDay, 7)
	for i := 6; i >= 0; i-- {
		day := today.AddDate(0, 0, -i)
		nextDay := day.AddDate(0, 0, 1)
		var count int
		h.db.QueryRowContext(ctx, 
			"SELECT COUNT(*) FROM inspections WHERE completed_at >= $1 AND completed_at < $2",
			day, nextDay).Scan(&count)
		response.Last7Days[6-i] = InspectionsByDay{
			Date:  day.Format("2006-01-02"),
			Count: count,
		}
	}

	// Top technicians (last 30 days)
	rows, err := h.db.QueryContext(ctx, `
		SELECT u.id, u.email, COUNT(i.id) as insp_count,
		       COALESCE(AVG(item_counts.cnt), 0) as avg_items
		FROM users u
		JOIN inspections i ON u.id = i.technician_id
		LEFT JOIN (
			SELECT inspection_id, COUNT(*) as cnt 
			FROM inspection_items GROUP BY inspection_id
		) item_counts ON i.id = item_counts.inspection_id
		WHERE i.completed_at >= $1 AND u.role = 'TECHNICIAN'
		GROUP BY u.id, u.email
		ORDER BY insp_count DESC
		LIMIT 5
	`, monthAgo)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t TopTechnician
			rows.Scan(&t.ID, &t.Email, &t.InspectionCount, &t.AvgItemsPerInsp)
			response.TopTechnicians = append(response.TopTechnicians, t)
		}
	}

	// Assets by criticality
	critRows, err := h.db.QueryContext(ctx, `
		SELECT criticality, COUNT(*) FROM assets 
		WHERE is_active = true 
		GROUP BY criticality 
		ORDER BY 
			CASE criticality 
				WHEN 'CRITICAL' THEN 1 
				WHEN 'HIGH' THEN 2 
				WHEN 'MEDIUM' THEN 3 
				WHEN 'LOW' THEN 4 
			END
	`)
	if err == nil {
		defer critRows.Close()
		for critRows.Next() {
			var c AssetByCriticality
			critRows.Scan(&c.Criticality, &c.Count)
			response.AssetsByCriticality = append(response.AssetsByCriticality, c)
		}
	}

	// Recent failures (last 7 days)
	failRows, err := h.db.QueryContext(ctx, `
		SELECT i.id, a.name, ii.check_name, COALESCE(ii.notes, ''), i.completed_at
		FROM inspection_items ii
		JOIN inspections i ON ii.inspection_id = i.id
		JOIN assets a ON i.asset_id = a.id
		WHERE ii.is_pass = false AND i.completed_at >= $1
		ORDER BY i.completed_at DESC
		LIMIT 10
	`, weekAgo)
	if err == nil {
		defer failRows.Close()
		for failRows.Next() {
			var f FailedItem
			var completedAt time.Time
			failRows.Scan(&f.InspectionID, &f.AssetName, &f.CheckName, &f.Notes, &completedAt)
			f.InspectedAt = completedAt.Format(time.RFC3339)
			response.RecentFailures = append(response.RecentFailures, f)
		}
	}

	h.respondJSON(w, http.StatusOK, response)
}

// GetMyStats handles GET /dashboard/me (Technician's own stats)
func (h *DashboardHandler) GetMyStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		h.respondError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	ctx := r.Context()
	now := time.Now().UTC()
	today := now.Truncate(24 * time.Hour)
	weekAgo := today.AddDate(0, 0, -7)
	monthAgo := today.AddDate(0, -1, 0)

	stats := struct {
		TotalInspections   int     `json:"total_inspections"`
		CompletedToday     int     `json:"completed_today"`
		CompletedThisWeek  int     `json:"completed_this_week"`
		CompletedThisMonth int     `json:"completed_this_month"`
		PendingSync        int     `json:"pending_sync"`
		MyFailureRate      float64 `json:"my_failure_rate_percent"`
	}{}

	h.db.QueryRowContext(ctx, 
		"SELECT COUNT(*) FROM inspections WHERE technician_id = $1", userID).Scan(&stats.TotalInspections)
	h.db.QueryRowContext(ctx, 
		"SELECT COUNT(*) FROM inspections WHERE technician_id = $1 AND completed_at >= $2", 
		userID, today).Scan(&stats.CompletedToday)
	h.db.QueryRowContext(ctx, 
		"SELECT COUNT(*) FROM inspections WHERE technician_id = $1 AND completed_at >= $2", 
		userID, weekAgo).Scan(&stats.CompletedThisWeek)
	h.db.QueryRowContext(ctx, 
		"SELECT COUNT(*) FROM inspections WHERE technician_id = $1 AND completed_at >= $2", 
		userID, monthAgo).Scan(&stats.CompletedThisMonth)
	h.db.QueryRowContext(ctx, 
		"SELECT COUNT(*) FROM inspections WHERE technician_id = $1 AND status = 'DRAFT'", 
		userID).Scan(&stats.PendingSync)

	// My failure rate
	var totalItems, failedItems int
	h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM inspection_items ii
		JOIN inspections i ON ii.inspection_id = i.id
		WHERE i.technician_id = $1 AND ii.is_pass IS NOT NULL
	`, userID).Scan(&totalItems)
	h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM inspection_items ii
		JOIN inspections i ON ii.inspection_id = i.id
		WHERE i.technician_id = $1 AND ii.is_pass = false
	`, userID).Scan(&failedItems)
	if totalItems > 0 {
		stats.MyFailureRate = float64(failedItems) / float64(totalItems) * 100
	}

	h.respondJSON(w, http.StatusOK, stats)
}

func (h *DashboardHandler) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *DashboardHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}

// GetAssetHealth handles GET /dashboard/assets
func (h *DashboardHandler) GetAssetHealth(w http.ResponseWriter, r *http.Request) {
	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	ctx := r.Context()

	rows, err := h.db.QueryContext(ctx, `
		SELECT a.id, a.serial_number, a.name, a.criticality,
		       COUNT(i.id) as inspection_count,
		       MAX(i.completed_at) as last_inspection,
		       COALESCE(SUM(CASE WHEN ii.is_pass = false THEN 1 ELSE 0 END), 0) as failed_items
		FROM assets a
		LEFT JOIN inspections i ON a.id = i.asset_id
		LEFT JOIN inspection_items ii ON i.id = ii.inspection_id
		WHERE a.is_active = true
		GROUP BY a.id, a.serial_number, a.name, a.criticality
		ORDER BY a.criticality DESC, last_inspection ASC NULLS FIRST
		LIMIT 50
	`)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type AssetHealth struct {
		ID              string  `json:"id"`
		SerialNumber    string  `json:"serial_number"`
		Name            string  `json:"name"`
		Criticality     string  `json:"criticality"`
		InspectionCount int     `json:"inspection_count"`
		LastInspection  *string `json:"last_inspection"`
		FailedItems     int     `json:"failed_items"`
	}

	var assets []AssetHealth
	for rows.Next() {
		var a AssetHealth
		var lastInsp sql.NullTime
		rows.Scan(&a.ID, &a.SerialNumber, &a.Name, &a.Criticality, &a.InspectionCount, &lastInsp, &a.FailedItems)
		if lastInsp.Valid {
			t := lastInsp.Time.Format("2006-01-02T15:04:05Z")
			a.LastInspection = &t
		}
		assets = append(assets, a)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{"assets": assets})
}

// GetTechnicianPerformance handles GET /dashboard/technicians
func (h *DashboardHandler) GetTechnicianPerformance(w http.ResponseWriter, r *http.Request) {
	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	ctx := r.Context()
	monthAgo := time.Now().AddDate(0, -1, 0)

	rows, err := h.db.QueryContext(ctx, `
		SELECT u.id, u.email, 
		       COUNT(i.id) as total_inspections,
		       COUNT(CASE WHEN i.completed_at >= $1 THEN 1 END) as this_month,
		       COALESCE(AVG(EXTRACT(EPOCH FROM (i.completed_at - i.started_at))/60), 0) as avg_duration_mins
		FROM users u
		LEFT JOIN inspections i ON u.id = i.technician_id
		WHERE u.role = 'TECHNICIAN' AND u.is_active = true
		GROUP BY u.id, u.email
		ORDER BY this_month DESC
	`, monthAgo)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type TechPerf struct {
		ID               string  `json:"id"`
		Email            string  `json:"email"`
		TotalInspections int     `json:"total_inspections"`
		ThisMonth        int     `json:"this_month"`
		AvgDurationMins  float64 `json:"avg_duration_mins"`
	}

	var techs []TechPerf
	for rows.Next() {
		var t TechPerf
		rows.Scan(&t.ID, &t.Email, &t.TotalInspections, &t.ThisMonth, &t.AvgDurationMins)
		techs = append(techs, t)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{"technicians": techs})
}

// GetOverdueInspections handles GET /dashboard/overdue
func (h *DashboardHandler) GetOverdueInspections(w http.ResponseWriter, r *http.Request) {
	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	ctx := r.Context()
	weekAgo := time.Now().AddDate(0, 0, -7)

	// Assets with CRITICAL/HIGH criticality not inspected in 7 days
	rows, err := h.db.QueryContext(ctx, `
		SELECT a.id, a.serial_number, a.name, a.criticality, MAX(i.completed_at) as last_inspection
		FROM assets a
		LEFT JOIN inspections i ON a.id = i.asset_id
		WHERE a.is_active = true AND a.criticality IN ('CRITICAL', 'HIGH')
		GROUP BY a.id, a.serial_number, a.name, a.criticality
		HAVING MAX(i.completed_at) IS NULL OR MAX(i.completed_at) < $1
		ORDER BY a.criticality DESC, last_inspection ASC NULLS FIRST
	`, weekAgo)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type OverdueAsset struct {
		ID             string  `json:"id"`
		SerialNumber   string  `json:"serial_number"`
		Name           string  `json:"name"`
		Criticality    string  `json:"criticality"`
		LastInspection *string `json:"last_inspection"`
	}

	var overdue []OverdueAsset
	for rows.Next() {
		var a OverdueAsset
		var lastInsp sql.NullTime
		rows.Scan(&a.ID, &a.SerialNumber, &a.Name, &a.Criticality, &lastInsp)
		if lastInsp.Valid {
			t := lastInsp.Time.Format("2006-01-02T15:04:05Z")
			a.LastInspection = &t
		}
		overdue = append(overdue, a)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{
		"overdue_assets": overdue,
		"count":          len(overdue),
	})
}

// GetInspections handles GET /dashboard/inspections (paginated list)
func (h *DashboardHandler) GetInspections(w http.ResponseWriter, r *http.Request) {
	role, _ := auth.GetUserRole(r.Context())
	if role != "ADMIN" {
		h.respondError(w, http.StatusForbidden, "admin access required")
		return
	}

	ctx := r.Context()

	rows, err := h.db.QueryContext(ctx, `
		SELECT i.id, a.name as asset_name, u.email as technician, 
		       i.status, i.started_at, i.completed_at,
		       (SELECT COUNT(*) FROM inspection_items WHERE inspection_id = i.id) as item_count,
		       (SELECT COUNT(*) FROM inspection_items WHERE inspection_id = i.id AND is_pass = false) as failed_count
		FROM inspections i
		JOIN assets a ON i.asset_id = a.id
		JOIN users u ON i.technician_id = u.id
		ORDER BY i.started_at DESC
		LIMIT 100
	`)
	if err != nil {
		h.respondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer rows.Close()

	type InspectionSummary struct {
		ID          string  `json:"id"`
		AssetName   string  `json:"asset_name"`
		Technician  string  `json:"technician"`
		Status      string  `json:"status"`
		StartedAt   string  `json:"started_at"`
		CompletedAt *string `json:"completed_at"`
		ItemCount   int     `json:"item_count"`
		FailedCount int     `json:"failed_count"`
	}

	var inspections []InspectionSummary
	for rows.Next() {
		var insp InspectionSummary
		var startedAt time.Time
		var completedAt sql.NullTime
		rows.Scan(&insp.ID, &insp.AssetName, &insp.Technician, &insp.Status, &startedAt, &completedAt, &insp.ItemCount, &insp.FailedCount)
		insp.StartedAt = startedAt.Format("2006-01-02T15:04:05Z")
		if completedAt.Valid {
			t := completedAt.Time.Format("2006-01-02T15:04:05Z")
			insp.CompletedAt = &t
		}
		inspections = append(inspections, insp)
	}

	h.respondJSON(w, http.StatusOK, map[string]interface{}{"inspections": inspections})
}

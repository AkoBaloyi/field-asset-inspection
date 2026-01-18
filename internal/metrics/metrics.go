package metrics

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// METRICS COLLECTOR
// Prometheus-compatible metrics for observability
// ============================================================================

// Collector collects and exposes application metrics
type Collector struct {
	db *sql.DB

	// Request metrics
	requestsTotal    atomic.Int64
	requestsActive   atomic.Int64
	requestDurations sync.Map // path -> *histogram

	// Auth metrics
	authSuccessTotal atomic.Int64
	authFailureTotal atomic.Int64

	// Sync metrics
	syncRequestsTotal  atomic.Int64
	syncItemsTotal     atomic.Int64
	syncFailuresTotal  atomic.Int64

	// Error metrics
	errorsTotal sync.Map // error_type -> *atomic.Int64

	startTime time.Time
}

// NewCollector creates a new metrics collector
func NewCollector(db *sql.DB) *Collector {
	return &Collector{
		db:        db,
		startTime: time.Now(),
	}
}

// ============================================================================
// RECORDING METHODS
// ============================================================================

// RecordRequest records a request
func (c *Collector) RecordRequest() func(status int) {
	c.requestsTotal.Add(1)
	c.requestsActive.Add(1)
	start := time.Now()

	return func(status int) {
		c.requestsActive.Add(-1)
		duration := time.Since(start)
		_ = duration // TODO: record in histogram
	}
}

// RecordAuthSuccess records a successful authentication
func (c *Collector) RecordAuthSuccess() {
	c.authSuccessTotal.Add(1)
}

// RecordAuthFailure records a failed authentication
func (c *Collector) RecordAuthFailure() {
	c.authFailureTotal.Add(1)
}

// RecordSync records a sync operation
func (c *Collector) RecordSync(itemCount int, failed bool) {
	c.syncRequestsTotal.Add(1)
	c.syncItemsTotal.Add(int64(itemCount))
	if failed {
		c.syncFailuresTotal.Add(1)
	}
}

// RecordError records an error by type
func (c *Collector) RecordError(errorType string) {
	counter, _ := c.errorsTotal.LoadOrStore(errorType, &atomic.Int64{})
	counter.(*atomic.Int64).Add(1)
}

// ============================================================================
// METRICS ENDPOINT
// ============================================================================

// Handler returns an HTTP handler for the metrics endpoint
func (c *Collector) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		format := r.URL.Query().Get("format")

		if format == "json" {
			c.serveJSON(w)
		} else {
			c.servePrometheus(w)
		}
	}
}

// servePrometheus serves metrics in Prometheus text format
func (c *Collector) servePrometheus(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	// Application info
	fmt.Fprintf(w, "# HELP app_info Application information\n")
	fmt.Fprintf(w, "# TYPE app_info gauge\n")
	fmt.Fprintf(w, "app_info{version=\"1.0.0\"} 1\n\n")

	// Uptime
	fmt.Fprintf(w, "# HELP app_uptime_seconds Application uptime in seconds\n")
	fmt.Fprintf(w, "# TYPE app_uptime_seconds counter\n")
	fmt.Fprintf(w, "app_uptime_seconds %.2f\n\n", time.Since(c.startTime).Seconds())

	// Request metrics
	fmt.Fprintf(w, "# HELP http_requests_total Total HTTP requests\n")
	fmt.Fprintf(w, "# TYPE http_requests_total counter\n")
	fmt.Fprintf(w, "http_requests_total %d\n\n", c.requestsTotal.Load())

	fmt.Fprintf(w, "# HELP http_requests_active Currently active HTTP requests\n")
	fmt.Fprintf(w, "# TYPE http_requests_active gauge\n")
	fmt.Fprintf(w, "http_requests_active %d\n\n", c.requestsActive.Load())

	// Auth metrics
	fmt.Fprintf(w, "# HELP auth_success_total Successful authentications\n")
	fmt.Fprintf(w, "# TYPE auth_success_total counter\n")
	fmt.Fprintf(w, "auth_success_total %d\n\n", c.authSuccessTotal.Load())

	fmt.Fprintf(w, "# HELP auth_failure_total Failed authentications\n")
	fmt.Fprintf(w, "# TYPE auth_failure_total counter\n")
	fmt.Fprintf(w, "auth_failure_total %d\n\n", c.authFailureTotal.Load())

	// Sync metrics
	fmt.Fprintf(w, "# HELP sync_requests_total Total sync requests\n")
	fmt.Fprintf(w, "# TYPE sync_requests_total counter\n")
	fmt.Fprintf(w, "sync_requests_total %d\n\n", c.syncRequestsTotal.Load())

	fmt.Fprintf(w, "# HELP sync_items_total Total items synced\n")
	fmt.Fprintf(w, "# TYPE sync_items_total counter\n")
	fmt.Fprintf(w, "sync_items_total %d\n\n", c.syncItemsTotal.Load())

	fmt.Fprintf(w, "# HELP sync_failures_total Failed sync requests\n")
	fmt.Fprintf(w, "# TYPE sync_failures_total counter\n")
	fmt.Fprintf(w, "sync_failures_total %d\n\n", c.syncFailuresTotal.Load())

	// Database metrics
	if c.db != nil {
		stats := c.db.Stats()
		fmt.Fprintf(w, "# HELP db_connections_open Current open database connections\n")
		fmt.Fprintf(w, "# TYPE db_connections_open gauge\n")
		fmt.Fprintf(w, "db_connections_open %d\n\n", stats.OpenConnections)

		fmt.Fprintf(w, "# HELP db_connections_in_use Database connections in use\n")
		fmt.Fprintf(w, "# TYPE db_connections_in_use gauge\n")
		fmt.Fprintf(w, "db_connections_in_use %d\n\n", stats.InUse)

		fmt.Fprintf(w, "# HELP db_connections_idle Idle database connections\n")
		fmt.Fprintf(w, "# TYPE db_connections_idle gauge\n")
		fmt.Fprintf(w, "db_connections_idle %d\n\n", stats.Idle)

		fmt.Fprintf(w, "# HELP db_wait_count_total Total waits for connection\n")
		fmt.Fprintf(w, "# TYPE db_wait_count_total counter\n")
		fmt.Fprintf(w, "db_wait_count_total %d\n\n", stats.WaitCount)

		fmt.Fprintf(w, "# HELP db_wait_duration_seconds_total Total wait time for connections\n")
		fmt.Fprintf(w, "# TYPE db_wait_duration_seconds_total counter\n")
		fmt.Fprintf(w, "db_wait_duration_seconds_total %.6f\n\n", stats.WaitDuration.Seconds())
	}

	// Go runtime metrics
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	fmt.Fprintf(w, "# HELP go_goroutines Number of goroutines\n")
	fmt.Fprintf(w, "# TYPE go_goroutines gauge\n")
	fmt.Fprintf(w, "go_goroutines %d\n\n", runtime.NumGoroutine())

	fmt.Fprintf(w, "# HELP go_memory_alloc_bytes Allocated memory in bytes\n")
	fmt.Fprintf(w, "# TYPE go_memory_alloc_bytes gauge\n")
	fmt.Fprintf(w, "go_memory_alloc_bytes %d\n\n", m.Alloc)

	fmt.Fprintf(w, "# HELP go_memory_sys_bytes System memory in bytes\n")
	fmt.Fprintf(w, "# TYPE go_memory_sys_bytes gauge\n")
	fmt.Fprintf(w, "go_memory_sys_bytes %d\n\n", m.Sys)

	fmt.Fprintf(w, "# HELP go_gc_runs_total Total GC runs\n")
	fmt.Fprintf(w, "# TYPE go_gc_runs_total counter\n")
	fmt.Fprintf(w, "go_gc_runs_total %d\n\n", m.NumGC)

	// Error metrics
	fmt.Fprintf(w, "# HELP errors_total Total errors by type\n")
	fmt.Fprintf(w, "# TYPE errors_total counter\n")
	c.errorsTotal.Range(func(key, value interface{}) bool {
		fmt.Fprintf(w, "errors_total{type=\"%s\"} %d\n", key, value.(*atomic.Int64).Load())
		return true
	})
}

// serveJSON serves metrics in JSON format
func (c *Collector) serveJSON(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")

	var dbStats *sql.DBStats
	if c.db != nil {
		stats := c.db.Stats()
		dbStats = &stats
	}

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	errors := make(map[string]int64)
	c.errorsTotal.Range(func(key, value interface{}) bool {
		errors[key.(string)] = value.(*atomic.Int64).Load()
		return true
	})

	response := map[string]interface{}{
		"uptime_seconds": time.Since(c.startTime).Seconds(),
		"requests": map[string]int64{
			"total":  c.requestsTotal.Load(),
			"active": c.requestsActive.Load(),
		},
		"auth": map[string]int64{
			"success": c.authSuccessTotal.Load(),
			"failure": c.authFailureTotal.Load(),
		},
		"sync": map[string]int64{
			"requests": c.syncRequestsTotal.Load(),
			"items":    c.syncItemsTotal.Load(),
			"failures": c.syncFailuresTotal.Load(),
		},
		"errors": errors,
		"runtime": map[string]interface{}{
			"goroutines":   runtime.NumGoroutine(),
			"memory_alloc": m.Alloc,
			"memory_sys":   m.Sys,
			"gc_runs":      m.NumGC,
		},
	}

	if dbStats != nil {
		response["database"] = map[string]interface{}{
			"open_connections": dbStats.OpenConnections,
			"in_use":           dbStats.InUse,
			"idle":             dbStats.Idle,
			"wait_count":       dbStats.WaitCount,
			"wait_duration_ms": dbStats.WaitDuration.Milliseconds(),
		}
	}

	json.NewEncoder(w).Encode(response)
}

// ============================================================================
// MIDDLEWARE
// ============================================================================

// Middleware returns an HTTP middleware that records request metrics
func (c *Collector) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done := c.RecordRequest()

		// Wrap response writer to capture status code
		wrapped := &statusWriter{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(wrapped, r)

		done(wrapped.status)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

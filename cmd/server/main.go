package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	_ "github.com/lib/pq"

	"github.com/yourorg/field-asset-inspection/internal/attestation"
	"github.com/yourorg/field-asset-inspection/internal/audit"
	"github.com/yourorg/field-asset-inspection/internal/auth"
	"github.com/yourorg/field-asset-inspection/internal/dispute"
	"github.com/yourorg/field-asset-inspection/internal/evidence"
	"github.com/yourorg/field-asset-inspection/internal/external"
	"github.com/yourorg/field-asset-inspection/internal/handler"
	"github.com/yourorg/field-asset-inspection/internal/metrics"
	ratelimit "github.com/yourorg/field-asset-inspection/internal/middleware"
	"github.com/yourorg/field-asset-inspection/internal/policy"
)

//go:embed static/*
var staticFiles embed.FS

func main() {
	// Initialize structured logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Load configuration from environment
	config := loadConfig()

	// Connect to database
	db, err := sql.Open("postgres", config.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	// Configure connection pool
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Verify connection
	if err := db.Ping(); err != nil {
		logger.Error("failed to ping database", "error", err)
		os.Exit(1)
	}
	logger.Info("connected to database")

	// Initialize services
	jwtService := auth.NewJWTService(config.JWTSecret, 24*time.Hour)
	authMiddleware := auth.NewAuthMiddleware(jwtService, logger)
	auditLogger := audit.NewLogger(db)

	// Initialize rate limiters
	generalRateLimiter := ratelimit.NewRateLimiter(ratelimit.DefaultConfig())
	loginRateLimiter := ratelimit.NewLoginRateLimiter(ratelimit.DefaultLoginConfig())
	defer generalRateLimiter.Stop()
	defer loginRateLimiter.Stop()

	// Initialize metrics collector
	metricsCollector := metrics.NewCollector(db)

	// Initialize handlers
	authHandler := handler.NewAuthHandler(db, jwtService, logger)
	syncHandler := handler.NewSyncHandler(db, logger)
	dashboardHandler := handler.NewDashboardHandler(db, logger)
	templateHandler := handler.NewTemplateHandler(db, logger)
	assetHandler := handler.NewAssetHandler(db, logger)
	inspectionHandler := handler.NewInspectionHandler(db, logger, auditLogger)
	userHandler := handler.NewUserHandler(db, logger, auditLogger)
	mediaHandler := handler.NewMediaHandler(db, logger, auditLogger, handler.MediaConfig{
		S3Bucket:   config.S3Bucket,
		S3Region:   config.S3Region,
		S3Endpoint: config.S3Endpoint,
	})
	alertHandler := handler.NewAlertHandler(db, logger, auditLogger, handler.AlertConfig{
		WebhookURL:    config.AlertWebhookURL,
		EmailEndpoint: config.AlertEmailEndpoint,
		EmailAPIKey:   config.AlertEmailAPIKey,
		FromEmail:     config.AlertFromEmail,
	})
	exportHandler := handler.NewExportHandler(db, logger, auditLogger)
	trustHandler := handler.NewTrustHandler(db, logger, auditLogger)
	workflowHandler := handler.NewWorkflowHandler(db, logger, auditLogger)

	// Initialize Authority, Accountability & Trust handlers
	attestationService := attestation.NewService(db)
	attestationHandler := handler.NewAttestationHandler(db, logger, auditLogger, attestationService)

	disputeService := dispute.NewService(db)
	disputeHandler := handler.NewDisputeHandler(db, logger, auditLogger, disputeService)

	evidenceService := evidence.NewService(db)
	evidenceHandler := handler.NewEvidenceHandler(db, logger, auditLogger, evidenceService)

	linkService := external.NewLinkService(db)
	hashService := external.NewHashService(db)
	externalHandler := handler.NewExternalHandler(db, logger, auditLogger, linkService, hashService)

	policyEngine := policy.NewPolicyEngine(db)
	policyHandler := handler.NewPolicyHandler(db, logger, auditLogger, policyEngine)

	verificationHandler := handler.NewVerificationHandler(db, logger, auditLogger)

	// Setup router
	r := chi.NewRouter()

	// Global middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(corsMiddleware) // CORS for browser access
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(audit.CorrelationMiddleware)
	r.Use(metricsCollector.Middleware)
	r.Use(generalRateLimiter.Middleware)

	// Health check (no auth)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	// Serve static web UI at root
	staticContent, err := fs.Sub(staticFiles, "static")
	if err != nil {
		logger.Error("failed to load static files", "error", err)
	} else {
		fileServer := http.FileServer(http.FS(staticContent))
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			data, _ := staticFiles.ReadFile("static/index.html")
			w.Write(data)
		})
		r.Handle("/static/*", http.StripPrefix("/static/", fileServer))
	}

	// Metrics endpoint (no auth, but consider restricting in production)
	r.Get("/metrics", metricsCollector.Handler())

	// ========================================================================
	// API v1 Routes
	// ========================================================================
	r.Route("/v1", func(r chi.Router) {
		// Public routes (no auth)
		// Login with rate limiting
		r.Post("/auth/login", loginWithRateLimit(authHandler, loginRateLimiter, metricsCollector))
		r.Post("/users/password-reset/request", userHandler.RequestPasswordReset)
		r.Post("/users/password-reset/confirm", userHandler.ConfirmPasswordReset)

		// Protected routes
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.Authenticate)

			// Auth
			r.Post("/auth/refresh", authHandler.Refresh)

			// Sync (mobile offline-first upload)
			r.Post("/sync", syncHandler.ServeHTTP)

			// Users (Admin only)
			r.Get("/users", userHandler.ListUsers)
			r.Post("/users", userHandler.CreateUser)
			r.Get("/users/{id}", userHandler.GetUser)
			r.Patch("/users/{id}", userHandler.UpdateUser)
			r.Delete("/users/{id}", userHandler.DeleteUser)

			// Media (presigned URL workflow)
			r.Post("/media/presign", mediaHandler.Presign)
			r.Post("/media/confirm", mediaHandler.Confirm)

			// Inspections
			r.Get("/inspections", inspectionHandler.ListInspections)
			r.Post("/inspections", inspectionHandler.CreateInspection)
			r.Get("/inspections/{id}", inspectionHandler.GetInspection)
			r.Patch("/inspections/{id}", inspectionHandler.UpdateInspection)
			r.Get("/inspections/{id}/media", mediaHandler.ListByInspection)

			// Assets
			r.Get("/assets", assetHandler.ListAssets)
			r.Post("/assets", assetHandler.CreateAsset)
			r.Get("/assets/{id}", assetHandler.GetAsset)
			r.Put("/assets/{id}", assetHandler.UpdateAsset)
			r.Patch("/assets/{id}", assetHandler.UpdateAsset)
			r.Delete("/assets/{id}", assetHandler.DeleteAsset)
			r.Get("/assets/{id}/inspections", inspectionHandler.GetInspectionsByAsset)

			// Templates
			r.Get("/templates", templateHandler.ListTemplates)
			r.Post("/templates", templateHandler.CreateTemplate)
			r.Get("/templates/{id}", templateHandler.GetTemplate)
			r.Post("/templates/{id}/activate", templateHandler.ActivateTemplate)
			r.Post("/templates/{id}/archive", templateHandler.ArchiveTemplate)

			// Dashboard (Admin analytics)
			r.Get("/dashboard/stats", dashboardHandler.GetStats)
			r.Get("/dashboard/assets", dashboardHandler.GetAssetHealth)
			r.Get("/dashboard/technicians", dashboardHandler.GetTechnicianPerformance)
			r.Get("/dashboard/overdue", dashboardHandler.GetOverdueInspections)
			r.Get("/dashboard/inspections", dashboardHandler.GetInspections)
			r.Get("/dashboard/me", dashboardHandler.GetMyStats)

			// Alerts (Admin only)
			r.Get("/alerts/sla-violations", alertHandler.ListSLAViolations)
			r.Post("/alerts/trigger", alertHandler.TriggerAlerts)
			r.Get("/alerts/subscriptions", alertHandler.ListSubscriptions)
			r.Post("/alerts/subscriptions", alertHandler.CreateSubscription)
			r.Delete("/alerts/subscriptions/{id}", alertHandler.DeleteSubscription)

			// Exports (Admin only - compliance reporting)
			r.Get("/exports/inspections.csv", exportHandler.ExportInspectionsCSV)
			r.Get("/exports/inspections.json", exportHandler.ExportInspectionsJSON)
			r.Get("/exports/assets.csv", exportHandler.ExportAssetsCSV)
			r.Get("/exports/audit.csv", exportHandler.ExportAuditCSV)

			// Audit Log (Admin only)
			r.Get("/audit", exportHandler.ListAuditLog)

			// Trust & Intelligence (Admin only - Phase 4)
			r.Get("/trust/executive-summary", trustHandler.GetExecutiveSummary)
			r.Post("/trust/verify/{id}", trustHandler.VerifyInspection)
			r.Get("/trust/technicians", trustHandler.GetTechnicianTrustScores)
			r.Post("/trust/technicians/{id}/calculate", trustHandler.CalculateTrustScore)
			r.Get("/trust/assets/risk", trustHandler.GetAssetRiskScores)
			r.Post("/trust/assets/{id}/calculate", trustHandler.CalculateAssetRisk)
			r.Get("/trust/anomalies", trustHandler.GetAnomalies)
			r.Post("/trust/analyze-sync", trustHandler.AnalyzeSyncPatterns)
			r.Get("/trust/devices", trustHandler.ListDevices)
			r.Patch("/trust/devices/{id}/trust", trustHandler.UpdateDeviceTrust)

			// ================================================================
			// WORKFLOW SYSTEM - End-to-End Operations
			// ================================================================

			// Problem Tickets (Intake)
			r.Post("/tickets", workflowHandler.CreateTicket)
			r.Get("/tickets", workflowHandler.ListTickets)
			r.Get("/tickets/{id}", workflowHandler.GetTicket)
			r.Get("/tickets/{id}/timeline", workflowHandler.GetTicketTimeline)
			r.Get("/tickets/{id}/reviews", workflowHandler.GetTicketReviews)

			// Dispatcher Operations
			r.Post("/tickets/{id}/triage", workflowHandler.TriageTicket)
			r.Post("/tickets/{id}/assign", workflowHandler.AssignTicket)
			r.Post("/tickets/{id}/close", workflowHandler.CloseTicket)

			// Technician Operations
			r.Get("/my-work", workflowHandler.GetMyWork)
			r.Post("/work-orders/{id}/start", workflowHandler.StartWork)
			r.Post("/work-orders/{id}/submit", workflowHandler.SubmitInspection)

			// Engineering Reviews
			r.Get("/reviews/pending", workflowHandler.GetPendingReviews)
			r.Post("/work-orders/{id}/review", workflowHandler.SubmitReview)

			// System Verification
			r.Get("/system/verify", workflowHandler.VerifySystemIntegrity)

			// ================================================================
			// AUTHORITY, ACCOUNTABILITY & TRUST SYSTEM
			// ================================================================

			// Attestations (Requirements 1.1-1.7)
			r.Post("/attestations", attestationHandler.CreateAttestation)
			r.Get("/attestations", attestationHandler.GetAttestations)
			r.Get("/attestations/{id}", attestationHandler.GetAttestation)
			r.Get("/attestations/{id}/verify", attestationHandler.VerifyAttestation)
			r.Get("/attestations/actor/{actorId}", attestationHandler.GetAttestationsByActor)

			// Disputes (Requirements 2.1-2.6)
			r.Post("/inspections/{id}/disputes", disputeHandler.CreateDispute)
			r.Get("/inspections/{id}/disputes", disputeHandler.GetDisputesByInspection)
			r.Get("/disputes/{id}", disputeHandler.GetDispute)
			r.Get("/disputes/{id}/history", disputeHandler.GetDisputeHistory)
			r.Post("/disputes/{id}/rebuttals", disputeHandler.AddRebuttal)
			r.Post("/disputes/{id}/resolve", disputeHandler.ResolveDispute)

			// Evidence Quality (Requirements 3.1-3.5)
			r.Post("/inspections/{id}/evidence-quality", evidenceHandler.ScoreEvidence)
			r.Get("/inspections/{id}/evidence-quality", evidenceHandler.GetEvidenceQuality)
			r.Get("/inspections/{id}/evidence-quality/threshold", evidenceHandler.CheckQualityThreshold)
			r.Post("/inspections/{id}/photos/{photoId}/flag", evidenceHandler.FlagPhoto)

			// External Verification (Requirements 4.1-4.6)
			r.Post("/inspections/{id}/share", externalHandler.GenerateShareLink)
			r.Get("/inspections/{id}/links", externalHandler.GetInspectionLinks)
			r.Get("/inspections/{id}/report", exportHandler.GenerateInspectionReport)

			// Policy Engine (Requirements 5.1-5.6, 6.1-6.3)
			r.Get("/policy/config", policyHandler.GetConfig)
			r.Put("/policy/config", policyHandler.UpdateConfig)
			r.Get("/policy/violations", policyHandler.ListViolations)
			r.Get("/policy/violations/{id}", policyHandler.GetViolation)
			r.Post("/policy/violations/{id}/justify", policyHandler.ProvideJustification)

			// Asset Verification (Requirements 10.1-10.5, 20.3-20.4)
			r.Post("/work-orders/{id}/verify-asset", verificationHandler.SubmitVerification)
			r.Get("/work-orders/{id}/verification", verificationHandler.GetVerificationStatus)
			r.Post("/work-orders/{id}/verify-override", verificationHandler.OverrideVerification)
		})

		// ================================================================
		// PUBLIC ROUTES (No Auth Required)
		// ================================================================

		// External link access (public, read-only)
		r.Get("/external/{token}", externalHandler.AccessSharedInspection)
		r.Get("/external/{token}/logs", externalHandler.GetAccessLogs)
		r.Delete("/external/{token}", externalHandler.RevokeLink)

		// Report hash verification (public)
		r.Get("/verify/{hash}", externalHandler.VerifyReportHash)
	})

	// ========================================================================
	// Legacy routes (backward compatibility - will be deprecated)
	// ========================================================================
	r.Post("/auth/login", loginWithRateLimit(authHandler, loginRateLimiter, metricsCollector))
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Post("/auth/refresh", authHandler.Refresh)
		r.Post("/sync", syncHandler.ServeHTTP)
		r.Get("/templates", templateHandler.ListTemplates)
		r.Get("/templates/{id}", templateHandler.GetTemplate)
		r.Get("/assets", assetHandler.ListAssets)
		r.Get("/assets/{id}", assetHandler.GetAsset)
		r.Get("/inspections", inspectionHandler.ListInspections)
		r.Get("/inspections/{id}", inspectionHandler.GetInspection)
		r.Get("/dashboard/me", dashboardHandler.GetMyStats)
	})

	// Create server
	server := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan

		logger.Info("shutting down server...")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := server.Shutdown(ctx); err != nil {
			logger.Error("server shutdown error", "error", err)
		}
	}()

	// Start server
	logger.Info("starting server", "port", config.Port, "version", "v1")
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}

	logger.Info("server stopped")
}

// Config holds application configuration
type Config struct {
	Port               string
	DatabaseURL        string
	JWTSecret          string
	S3Bucket           string
	S3Region           string
	S3Endpoint         string
	AlertWebhookURL    string
	AlertEmailEndpoint string
	AlertEmailAPIKey   string
	AlertFromEmail     string
}

func loadConfig() Config {
	return Config{
		Port:               getEnv("PORT", "8080"),
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/inspections?sslmode=disable"),
		JWTSecret:          getEnv("JWT_SECRET", "CHANGE_ME_IN_PRODUCTION"),
		S3Bucket:           getEnv("S3_BUCKET", "field-inspection-media"),
		S3Region:           getEnv("AWS_REGION", "us-east-1"),
		S3Endpoint:         getEnv("S3_ENDPOINT", ""), // For MinIO/LocalStack
		AlertWebhookURL:    getEnv("ALERT_WEBHOOK_URL", ""),
		AlertEmailEndpoint: getEnv("ALERT_EMAIL_ENDPOINT", ""),
		AlertEmailAPIKey:   getEnv("ALERT_EMAIL_API_KEY", ""),
		AlertFromEmail:     getEnv("ALERT_FROM_EMAIL", "alerts@field-inspection.local"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// loginWithRateLimit wraps the login handler with rate limiting
func loginWithRateLimit(authHandler *handler.AuthHandler, lrl *ratelimit.LoginRateLimiter, mc *metrics.Collector) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get client IP for rate limiting
		ip := r.Header.Get("X-Forwarded-For")
		if ip == "" {
			ip = r.Header.Get("X-Real-IP")
		}
		if ip == "" {
			ip = r.RemoteAddr
		}

		// Check if allowed
		allowed, retryAfter := lrl.CheckAllowed(ip)
		if !allowed {
			mc.RecordAuthFailure()
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", fmt.Sprintf("%d", int(retryAfter.Seconds())))
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"error":"too many login attempts","retry_after":` + fmt.Sprintf("%d", int(retryAfter.Seconds())) + `}`))
			return
		}

		// Wrap response writer to capture status
		wrapped := &statusCapture{ResponseWriter: w, status: http.StatusOK}
		authHandler.Login(wrapped, r)

		// Record result
		if wrapped.status == http.StatusOK {
			lrl.RecordSuccess(ip)
			mc.RecordAuthSuccess()
		} else if wrapped.status == http.StatusUnauthorized {
			lockout := lrl.RecordFailure(ip)
			mc.RecordAuthFailure()
			if lockout > 0 {
				// Add lockout info to response headers for client awareness
				w.Header().Set("X-Lockout-Duration", fmt.Sprintf("%d", int(lockout.Seconds())))
			}
		}
	}
}

type statusCapture struct {
	http.ResponseWriter
	status int
}

func (w *statusCapture) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// corsMiddleware handles CORS for browser-based clients
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Allow all origins for development (restrict in production)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-Correlation-ID")
		w.Header().Set("Access-Control-Max-Age", "86400")

		// Handle preflight requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
/ /   D e p l o y   t i m e s t a m p :   2 0 2 6 - 0 1 - 1 8 T 1 9 : 0 4 : 5 9 . 7 1 9 7 0 0 0 + 0 2 : 0 0  
 
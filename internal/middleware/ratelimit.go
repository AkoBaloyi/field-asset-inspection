package middleware

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

// ============================================================================
// RATE LIMITER - Token bucket algorithm with IP + User tracking
// ============================================================================

// RateLimiter implements a token bucket rate limiter
type RateLimiter struct {
	mu       sync.RWMutex
	buckets  map[string]*bucket
	config   RateLimitConfig
	cleanup  *time.Ticker
	stopChan chan struct{}
}

type bucket struct {
	tokens     float64
	lastRefill time.Time
	blocked    bool
	blockUntil time.Time
}

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	// Requests per second
	RequestsPerSecond float64
	// Burst size (max tokens)
	BurstSize int
	// Block duration after limit exceeded
	BlockDuration time.Duration
	// Cleanup interval for stale buckets
	CleanupInterval time.Duration
	// Max bucket age before cleanup
	MaxBucketAge time.Duration
}

// DefaultConfig returns sensible defaults
func DefaultConfig() RateLimitConfig {
	return RateLimitConfig{
		RequestsPerSecond: getEnvFloat("RATE_LIMIT_RPS", 10),
		BurstSize:         getEnvInt("RATE_LIMIT_BURST", 20),
		BlockDuration:     getEnvDuration("RATE_LIMIT_BLOCK_DURATION", 1*time.Minute),
		CleanupInterval:   5 * time.Minute,
		MaxBucketAge:      30 * time.Minute,
	}
}

// StrictConfig for sensitive endpoints like login
func StrictConfig() RateLimitConfig {
	return RateLimitConfig{
		RequestsPerSecond: getEnvFloat("RATE_LIMIT_STRICT_RPS", 1),
		BurstSize:         getEnvInt("RATE_LIMIT_STRICT_BURST", 5),
		BlockDuration:     getEnvDuration("RATE_LIMIT_STRICT_BLOCK", 5*time.Minute),
		CleanupInterval:   5 * time.Minute,
		MaxBucketAge:      30 * time.Minute,
	}
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(config RateLimitConfig) *RateLimiter {
	rl := &RateLimiter{
		buckets:  make(map[string]*bucket),
		config:   config,
		cleanup:  time.NewTicker(config.CleanupInterval),
		stopChan: make(chan struct{}),
	}

	// Start cleanup goroutine
	go rl.cleanupLoop()

	return rl
}

// Stop stops the rate limiter cleanup goroutine
func (rl *RateLimiter) Stop() {
	close(rl.stopChan)
	rl.cleanup.Stop()
}

// Allow checks if a request should be allowed
func (rl *RateLimiter) Allow(key string) (bool, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()

	b, exists := rl.buckets[key]
	if !exists {
		b = &bucket{
			tokens:     float64(rl.config.BurstSize),
			lastRefill: now,
		}
		rl.buckets[key] = b
	}

	// Check if blocked
	if b.blocked {
		if now.Before(b.blockUntil) {
			return false, b.blockUntil.Sub(now)
		}
		// Unblock
		b.blocked = false
		b.tokens = float64(rl.config.BurstSize)
	}

	// Refill tokens based on time elapsed
	elapsed := now.Sub(b.lastRefill).Seconds()
	b.tokens += elapsed * rl.config.RequestsPerSecond
	if b.tokens > float64(rl.config.BurstSize) {
		b.tokens = float64(rl.config.BurstSize)
	}
	b.lastRefill = now

	// Check if we have tokens
	if b.tokens < 1 {
		// Block the key
		b.blocked = true
		b.blockUntil = now.Add(rl.config.BlockDuration)
		return false, rl.config.BlockDuration
	}

	// Consume a token
	b.tokens--
	return true, 0
}

// Middleware returns an HTTP middleware for rate limiting
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get client identifier (IP + optional user ID)
		key := getClientKey(r)

		allowed, retryAfter := rl.Allow(key)
		if !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(rl.config.BurstSize))
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"error":       "rate limit exceeded",
				"retry_after": int(retryAfter.Seconds()),
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

// cleanupLoop removes stale buckets periodically
func (rl *RateLimiter) cleanupLoop() {
	for {
		select {
		case <-rl.cleanup.C:
			rl.cleanup_stale()
		case <-rl.stopChan:
			return
		}
	}
}

func (rl *RateLimiter) cleanup_stale() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	for key, b := range rl.buckets {
		if now.Sub(b.lastRefill) > rl.config.MaxBucketAge {
			delete(rl.buckets, key)
		}
	}
}

// getClientKey extracts a unique identifier for rate limiting
func getClientKey(r *http.Request) string {
	// Try X-Forwarded-For first (for proxies)
	ip := r.Header.Get("X-Forwarded-For")
	if ip == "" {
		ip = r.Header.Get("X-Real-IP")
	}
	if ip == "" {
		ip = r.RemoteAddr
	}

	// Include user ID if authenticated (from context)
	if userID := r.Context().Value("user_id"); userID != nil {
		return ip + ":" + userID.(string)
	}

	return ip
}

// ============================================================================
// LOGIN-SPECIFIC RATE LIMITER
// Progressive backoff for failed login attempts
// ============================================================================

type LoginRateLimiter struct {
	mu           sync.RWMutex
	attempts     map[string]*loginAttempts
	config       LoginRateLimitConfig
	cleanup      *time.Ticker
	stopChan     chan struct{}
}

type loginAttempts struct {
	failures     int
	lastAttempt  time.Time
	lockedUntil  time.Time
}

type LoginRateLimitConfig struct {
	MaxAttempts     int           // Max failures before lockout
	LockoutDuration time.Duration // Initial lockout duration
	MaxLockout      time.Duration // Maximum lockout duration
	ResetAfter      time.Duration // Reset failures after this idle time
}

func DefaultLoginConfig() LoginRateLimitConfig {
	return LoginRateLimitConfig{
		MaxAttempts:     getEnvInt("LOGIN_MAX_ATTEMPTS", 5),
		LockoutDuration: getEnvDuration("LOGIN_LOCKOUT_DURATION", 1*time.Minute),
		MaxLockout:      getEnvDuration("LOGIN_MAX_LOCKOUT", 30*time.Minute),
		ResetAfter:      getEnvDuration("LOGIN_RESET_AFTER", 15*time.Minute),
	}
}

func NewLoginRateLimiter(config LoginRateLimitConfig) *LoginRateLimiter {
	lrl := &LoginRateLimiter{
		attempts: make(map[string]*loginAttempts),
		config:   config,
		cleanup:  time.NewTicker(5 * time.Minute),
		stopChan: make(chan struct{}),
	}

	go lrl.cleanupLoop()
	return lrl
}

func (lrl *LoginRateLimiter) Stop() {
	close(lrl.stopChan)
	lrl.cleanup.Stop()
}

// CheckAllowed returns whether a login attempt is allowed
func (lrl *LoginRateLimiter) CheckAllowed(key string) (bool, time.Duration) {
	lrl.mu.RLock()
	defer lrl.mu.RUnlock()

	a, exists := lrl.attempts[key]
	if !exists {
		return true, 0
	}

	now := time.Now()

	// Check if locked
	if now.Before(a.lockedUntil) {
		return false, a.lockedUntil.Sub(now)
	}

	return true, 0
}

// RecordFailure records a failed login attempt
func (lrl *LoginRateLimiter) RecordFailure(key string) time.Duration {
	lrl.mu.Lock()
	defer lrl.mu.Unlock()

	now := time.Now()

	a, exists := lrl.attempts[key]
	if !exists {
		a = &loginAttempts{}
		lrl.attempts[key] = a
	}

	// Reset if enough time has passed
	if now.Sub(a.lastAttempt) > lrl.config.ResetAfter {
		a.failures = 0
	}

	a.failures++
	a.lastAttempt = now

	// Check if should lock
	if a.failures >= lrl.config.MaxAttempts {
		// Progressive lockout: doubles each time, up to max
		lockoutMultiplier := 1 << (a.failures - lrl.config.MaxAttempts)
		lockoutDuration := lrl.config.LockoutDuration * time.Duration(lockoutMultiplier)
		if lockoutDuration > lrl.config.MaxLockout {
			lockoutDuration = lrl.config.MaxLockout
		}
		a.lockedUntil = now.Add(lockoutDuration)
		return lockoutDuration
	}

	return 0
}

// RecordSuccess clears failed attempts for a key
func (lrl *LoginRateLimiter) RecordSuccess(key string) {
	lrl.mu.Lock()
	defer lrl.mu.Unlock()

	delete(lrl.attempts, key)
}

func (lrl *LoginRateLimiter) cleanupLoop() {
	for {
		select {
		case <-lrl.cleanup.C:
			lrl.cleanupStale()
		case <-lrl.stopChan:
			return
		}
	}
}

func (lrl *LoginRateLimiter) cleanupStale() {
	lrl.mu.Lock()
	defer lrl.mu.Unlock()

	now := time.Now()
	for key, a := range lrl.attempts {
		if now.Sub(a.lastAttempt) > lrl.config.ResetAfter*2 {
			delete(lrl.attempts, key)
		}
	}
}

// ============================================================================
// HELPERS
// ============================================================================

func getEnvFloat(key string, defaultVal float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return defaultVal
}

func getEnvDuration(key string, defaultVal time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return defaultVal
}

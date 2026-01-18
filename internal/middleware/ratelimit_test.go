package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiter_Allow(t *testing.T) {
	config := RateLimitConfig{
		RequestsPerSecond: 10,
		BurstSize:         5,
		BlockDuration:     1 * time.Second,
		CleanupInterval:   1 * time.Minute,
		MaxBucketAge:      5 * time.Minute,
	}

	rl := NewRateLimiter(config)
	defer rl.Stop()

	key := "test-client"

	// Should allow burst
	for i := 0; i < 5; i++ {
		allowed, _ := rl.Allow(key)
		if !allowed {
			t.Errorf("request %d should be allowed", i+1)
		}
	}

	// 6th request should be blocked
	allowed, retryAfter := rl.Allow(key)
	if allowed {
		t.Error("6th request should be blocked")
	}
	if retryAfter == 0 {
		t.Error("retry_after should be set")
	}
}

func TestRateLimiter_Refill(t *testing.T) {
	config := RateLimitConfig{
		RequestsPerSecond: 100, // Fast refill for testing
		BurstSize:         2,
		BlockDuration:     100 * time.Millisecond,
		CleanupInterval:   1 * time.Minute,
		MaxBucketAge:      5 * time.Minute,
	}

	rl := NewRateLimiter(config)
	defer rl.Stop()

	key := "test-client"

	// Exhaust tokens
	rl.Allow(key)
	rl.Allow(key)

	// Wait for refill
	time.Sleep(50 * time.Millisecond)

	// Should have tokens again
	allowed, _ := rl.Allow(key)
	if !allowed {
		t.Error("should have refilled tokens")
	}
}

func TestRateLimiter_Middleware(t *testing.T) {
	config := RateLimitConfig{
		RequestsPerSecond: 1,
		BurstSize:         2,
		BlockDuration:     1 * time.Second,
		CleanupInterval:   1 * time.Minute,
		MaxBucketAge:      5 * time.Minute,
	}

	rl := NewRateLimiter(config)
	defer rl.Stop()

	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// First two requests should succeed
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("GET", "/test", nil)
		req.RemoteAddr = "192.168.1.1:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("request %d: expected 200, got %d", i+1, rec.Code)
		}
	}

	// Third request should be rate limited
	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429, got %d", rec.Code)
	}

	// Check headers
	if rec.Header().Get("Retry-After") == "" {
		t.Error("expected Retry-After header")
	}
}

func TestLoginRateLimiter_ProgressiveBackoff(t *testing.T) {
	config := LoginRateLimitConfig{
		MaxAttempts:     3,
		LockoutDuration: 100 * time.Millisecond,
		MaxLockout:      1 * time.Second,
		ResetAfter:      5 * time.Second,
	}

	lrl := NewLoginRateLimiter(config)
	defer lrl.Stop()

	key := "user@test.com"

	// First 3 failures should be allowed
	for i := 0; i < 3; i++ {
		allowed, _ := lrl.CheckAllowed(key)
		if !allowed {
			t.Errorf("attempt %d should be allowed", i+1)
		}
		lrl.RecordFailure(key)
	}

	// 4th attempt should be blocked
	allowed, retryAfter := lrl.CheckAllowed(key)
	if allowed {
		t.Error("4th attempt should be blocked")
	}
	if retryAfter == 0 {
		t.Error("retry_after should be set")
	}

	// Wait for lockout to expire
	time.Sleep(150 * time.Millisecond)

	// Should be allowed again
	allowed, _ = lrl.CheckAllowed(key)
	if !allowed {
		t.Error("should be allowed after lockout expires")
	}
}

func TestLoginRateLimiter_SuccessResetsFailures(t *testing.T) {
	config := LoginRateLimitConfig{
		MaxAttempts:     3,
		LockoutDuration: 1 * time.Second,
		MaxLockout:      5 * time.Second,
		ResetAfter:      10 * time.Second,
	}

	lrl := NewLoginRateLimiter(config)
	defer lrl.Stop()

	key := "user@test.com"

	// Record 2 failures
	lrl.RecordFailure(key)
	lrl.RecordFailure(key)

	// Success should reset
	lrl.RecordSuccess(key)

	// Should be able to fail 3 more times
	for i := 0; i < 3; i++ {
		allowed, _ := lrl.CheckAllowed(key)
		if !allowed {
			t.Errorf("attempt %d should be allowed after success reset", i+1)
		}
		lrl.RecordFailure(key)
	}
}

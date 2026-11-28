package middleware

import (
	"log/slog"
	"net/http"
	"sync"
	"time"
)

type tokenBucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

// RateLimiter implements a thread-safe per-IP token-bucket rate limiter.
type RateLimiter struct {
	mu          sync.Mutex
	buckets     map[string]*tokenBucket
	capacity    float64
	refillRate  float64 // tokens per second
	window      time.Duration
	logger      *slog.Logger
	onLimitHTML func(w http.ResponseWriter, r *http.Request)
}

// NewRateLimiter creates a token-bucket rate limiter allowing maxRequests per window per IP.
func NewRateLimiter(
	maxRequests int,
	window time.Duration,
	logger *slog.Logger,
	onLimitHTML func(w http.ResponseWriter, r *http.Request),
) *RateLimiter {
	if maxRequests <= 0 {
		maxRequests = 3
	}
	if window <= 0 {
		window = 10 * time.Minute
	}
	rl := &RateLimiter{
		buckets:     make(map[string]*tokenBucket),
		capacity:    float64(maxRequests),
		refillRate:  float64(maxRequests) / window.Seconds(),
		window:      window,
		logger:      logger,
		onLimitHTML: onLimitHTML,
	}
	return rl
}

// Allow checks and consumes one token for the given client key.
func (rl *RateLimiter) Allow(key string) bool {
	now := time.Now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	// Opportunistically purge stale buckets when map grows.
	if len(rl.buckets) > 256 {
		expiry := rl.window * 2
		for k, b := range rl.buckets {
			if now.Sub(b.lastSeen) > expiry {
				delete(rl.buckets, k)
			}
		}
	}

	b, exists := rl.buckets[key]
	if !exists {
		rl.buckets[key] = &tokenBucket{
			tokens:     rl.capacity - 1,
			lastRefill: now,
			lastSeen:   now,
		}
		return true
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * rl.refillRate
		if b.tokens > rl.capacity {
			b.tokens = rl.capacity
		}
		b.lastRefill = now
	}
	b.lastSeen = now

	if b.tokens < 1.0 {
		return false
	}

	b.tokens -= 1.0
	return true
}

// Middleware wraps an http.Handler with per-IP rate limiting.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ExtractClientIP(r)
		if !rl.Allow(ip) {
			rl.logger.Warn("rate limit exceeded",
				slog.String("remote_ip", ip),
				slog.String("path", r.URL.Path),
			)
			if rl.onLimitHTML != nil {
				rl.onLimitHTML(w, r)
				return
			}
			http.Error(w, "Too many requests. Please wait before trying again.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

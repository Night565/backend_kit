package httpx

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
)

const defaultRateLimitKeys = 100_000

type RateLimiter interface {
	Allow(ctx context.Context, key string) (allowed bool, retryAfter time.Duration, err error)
}

type RateLimiterFactory func(scope string, perMinute, burst int) (RateLimiter, error)

type RateLimitConfig struct {
	Rate    rate.Limit
	Burst   int
	KeyFunc func(*http.Request) string
	TTL     time.Duration
	MaxKeys int
	Now     func() time.Time
}

type RateLimitMiddlewareConfig struct {
	KeyFunc  func(*http.Request) string
	FailOpen bool
	Observe  func(RateLimitEvent)
}

type RateLimitEvent struct {
	Key        string
	Outcome    string
	RetryAfter time.Duration
	Err        error
}

const (
	RateLimitOutcomeAllowed = "allowed"
	RateLimitOutcomeDenied  = "denied"
	RateLimitOutcomeError   = "error"
)

func NewMemoryRateLimiter(cfg RateLimitConfig) (RateLimiter, error) {
	if cfg.Rate <= 0 {
		return nil, fmt.Errorf("httpx: rate limit must be positive")
	}
	if cfg.Burst <= 0 {
		return nil, fmt.Errorf("httpx: rate limit burst must be positive")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = 10 * time.Minute
	}
	if cfg.MaxKeys <= 0 {
		cfg.MaxKeys = defaultRateLimitKeys
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &keyedLimiter{
		rate:      cfg.Rate,
		burst:     cfg.Burst,
		ttl:       cfg.TTL,
		maxKeys:   cfg.MaxKeys,
		now:       cfg.Now,
		entries:   make(map[string]*limiterEntry),
		lastSweep: cfg.Now(),
	}, nil
}

func RateLimit(cfg RateLimitConfig) (func(http.Handler) http.Handler, error) {
	limiter, err := NewMemoryRateLimiter(cfg)
	if err != nil {
		return nil, err
	}
	return RateLimitWith(limiter, RateLimitMiddlewareConfig{KeyFunc: cfg.KeyFunc})
}

func RateLimitWith(limiter RateLimiter, cfg RateLimitMiddlewareConfig) (func(http.Handler) http.Handler, error) {
	if limiter == nil {
		return nil, fmt.Errorf("httpx: rate limiter is required")
	}
	if cfg.KeyFunc == nil {
		cfg.KeyFunc = RequestIP
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := cfg.KeyFunc(r)
			if key == "" {
				key = "unknown"
			}
			observe := func(event RateLimitEvent) {
				if cfg.Observe != nil {
					cfg.Observe(event)
				}
			}

			allowed, retryAfter, err := limiter.Allow(r.Context(), key)
			if err != nil {
				observe(RateLimitEvent{Key: key, Outcome: RateLimitOutcomeError, Err: err})
				logger.FromContext(r.Context()).Warn("rate limiter failed", "error", err)
				if cfg.FailOpen {
					next.ServeHTTP(w, r)
					return
				}
				WriteError(w, r, apperrors.Unavailable("Rate limiter unavailable"))
				return
			}

			if !allowed {
				observe(RateLimitEvent{Key: key, Outcome: RateLimitOutcomeDenied, RetryAfter: retryAfter})
				seconds := int(math.Ceil(retryAfter.Seconds()))
				if seconds < 1 {
					seconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(seconds))
				WriteError(w, r, apperrors.RateLimited(""))
				return
			}

			observe(RateLimitEvent{Key: key, Outcome: RateLimitOutcomeAllowed})
			next.ServeHTTP(w, r)
		})
	}, nil
}

type keyedLimiter struct {
	mu        sync.Mutex
	rate      rate.Limit
	burst     int
	ttl       time.Duration
	maxKeys   int
	now       func() time.Time
	entries   map[string]*limiterEntry
	lastSweep time.Time
}

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func (k *keyedLimiter) Allow(_ context.Context, key string) (bool, time.Duration, error) {
	allowed, retryAfter := k.allow(key)
	return allowed, retryAfter, nil
}

func (k *keyedLimiter) allow(key string) (bool, time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := k.now()
	k.sweep(now)

	entry, ok := k.entries[key]
	if !ok {
		if len(k.entries) >= k.maxKeys {
			return false, k.ttl
		}
		entry = &limiterEntry{limiter: rate.NewLimiter(k.rate, k.burst)}
		k.entries[key] = entry
	}
	entry.lastSeen = now

	reservation := entry.limiter.ReserveN(now, 1)
	if !reservation.OK() {
		return false, k.ttl
	}
	if delay := reservation.DelayFrom(now); delay > 0 {
		reservation.CancelAt(now)
		return false, delay
	}
	return true, 0
}

func (k *keyedLimiter) sweep(now time.Time) {
	if now.Sub(k.lastSweep) < k.ttl {
		return
	}
	for key, entry := range k.entries {
		if now.Sub(entry.lastSeen) > k.ttl {
			delete(k.entries, key)
		}
	}
	k.lastSweep = now
}

package httpx

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

const defaultRateLimitKeys = 100_000

type RateLimitConfig struct {
	Rate    rate.Limit
	Burst   int
	KeyFunc func(*http.Request) string
	TTL     time.Duration
	MaxKeys int
	Now     func() time.Time
}

func RateLimit(cfg RateLimitConfig) (func(http.Handler) http.Handler, error) {
	if cfg.Rate <= 0 {
		return nil, fmt.Errorf("httpx: rate limit must be positive")
	}
	if cfg.Burst <= 0 {
		return nil, fmt.Errorf("httpx: rate limit burst must be positive")
	}
	if cfg.KeyFunc == nil {
		cfg.KeyFunc = RequestIP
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

	limiter := &keyedLimiter{
		rate:      cfg.Rate,
		burst:     cfg.Burst,
		ttl:       cfg.TTL,
		maxKeys:   cfg.MaxKeys,
		now:       cfg.Now,
		entries:   make(map[string]*limiterEntry),
		lastSweep: cfg.Now(),
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := cfg.KeyFunc(r)
			if key == "" {
				key = "unknown"
			}

			allowed, retryAfter := limiter.allow(key)
			if !allowed {
				seconds := int(math.Ceil(retryAfter.Seconds()))
				if seconds < 1 {
					seconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(seconds))
				WriteError(w, r, apperrors.RateLimited(""))
				return
			}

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

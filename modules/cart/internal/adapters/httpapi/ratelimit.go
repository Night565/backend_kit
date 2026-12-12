package httpapi

import (
	"fmt"
	"net/http"

	"golang.org/x/time/rate"

	"github.com/Night565/backend_kit/core/httpx"
)

const (
	defaultMutationPerMinute = 60
	defaultMutationBurst     = 20
)

func newMutationRateLimit(cfg RateLimitConfig, identity IdentityFunc) (func(http.Handler) http.Handler, error) {
	rule := cfg.Mutations
	if rule.PerMinute < 0 || rule.Burst < 0 {
		return nil, fmt.Errorf("httpapi: mutation rate limit must not be negative")
	}
	if cfg.Disable {
		return passThrough, nil
	}
	if rule.PerMinute == 0 {
		rule.PerMinute = defaultMutationPerMinute
	}
	if rule.Burst == 0 {
		rule.Burst = defaultMutationBurst
	}

	limiter := cfg.Limiter
	if limiter == nil && cfg.LimiterFactory != nil {
		created, err := cfg.LimiterFactory("cart", rule.PerMinute, rule.Burst)
		if err != nil {
			return nil, fmt.Errorf("httpapi: create cart rate limiter: %w", err)
		}
		limiter = created
	}
	if limiter == nil {
		memory, err := httpx.NewMemoryRateLimiter(httpx.RateLimitConfig{
			Rate:  rate.Limit(float64(rule.PerMinute) / 60),
			Burst: rule.Burst,
		})
		if err != nil {
			return nil, fmt.Errorf("httpapi: create cart rate limiter: %w", err)
		}
		limiter = memory
	}

	middleware, err := httpx.RateLimitWith(limiter, httpx.RateLimitMiddlewareConfig{
		KeyFunc: func(r *http.Request) string {
			if current, ok := identity(r.Context()); ok {
				return "cart:user:" + current.UserID.String()
			}
			return "cart:ip:" + httpx.RequestIP(r)
		},
		FailOpen: !cfg.FailClosed,
	})
	if err != nil {
		return nil, fmt.Errorf("httpapi: create cart rate limit middleware: %w", err)
	}
	return middleware, nil
}

func passThrough(next http.Handler) http.Handler {
	return next
}

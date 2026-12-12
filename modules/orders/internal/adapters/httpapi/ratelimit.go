package httpapi

import (
	"fmt"
	"net/http"

	"golang.org/x/time/rate"

	"github.com/Night565/backend_kit/core/httpx"
)

func newRateLimit(
	cfg RateLimitConfig,
	rule RateLimitRule,
	defaultPerMinute, defaultBurst int,
	prefix string,
	byUser bool,
	identity IdentityFunc,
) (func(http.Handler) http.Handler, error) {
	if rule.PerMinute < 0 || rule.Burst < 0 {
		return nil, fmt.Errorf("httpapi: %s rate limit must not be negative", prefix)
	}
	if cfg.Disable {
		return passThrough, nil
	}
	if rule.PerMinute == 0 {
		rule.PerMinute = defaultPerMinute
	}
	if rule.Burst == 0 {
		rule.Burst = defaultBurst
	}

	limiter := cfg.Limiter
	if limiter == nil && cfg.LimiterFactory != nil {
		created, err := cfg.LimiterFactory(prefix, rule.PerMinute, rule.Burst)
		if err != nil {
			return nil, fmt.Errorf("httpapi: create %s rate limiter: %w", prefix, err)
		}
		limiter = created
	}
	if limiter == nil {
		memory, err := httpx.NewMemoryRateLimiter(httpx.RateLimitConfig{
			Rate:  rate.Limit(float64(rule.PerMinute) / 60),
			Burst: rule.Burst,
		})
		if err != nil {
			return nil, fmt.Errorf("httpapi: create %s rate limiter: %w", prefix, err)
		}
		limiter = memory
	}

	middleware, err := httpx.RateLimitWith(limiter, httpx.RateLimitMiddlewareConfig{
		KeyFunc: func(r *http.Request) string {
			if byUser {
				if current, ok := identity(r.Context()); ok {
					return "orders:" + prefix + ":user:" + current.UserID.String()
				}
			}
			return "orders:" + prefix + ":ip:" + httpx.RequestIP(r)
		},
		FailOpen: !cfg.FailClosed,
	})
	if err != nil {
		return nil, fmt.Errorf("httpapi: create %s rate limit middleware: %w", prefix, err)
	}
	return middleware, nil
}

func passThrough(next http.Handler) http.Handler {
	return next
}

package httpapi

import (
	"fmt"
	"net/http"

	"golang.org/x/time/rate"

	"github.com/Night565/backend_kit/core/httpx"
)

const (
	defaultSubmitPerMinute = 5
	defaultSubmitBurst     = 5
)

func newSubmitRateLimit(cfg RateLimitConfig) (func(http.Handler) http.Handler, error) {
	rule := cfg.Submit
	if rule.PerMinute < 0 || rule.Burst < 0 {
		return nil, fmt.Errorf("httpapi: submit rate limit must not be negative")
	}
	if cfg.Disable {
		return passThrough, nil
	}
	if rule.PerMinute == 0 {
		rule.PerMinute = defaultSubmitPerMinute
	}
	if rule.Burst == 0 {
		rule.Burst = defaultSubmitBurst
	}

	limiter := cfg.Limiter
	if limiter == nil && cfg.LimiterFactory != nil {
		created, err := cfg.LimiterFactory("forms_submit", rule.PerMinute, rule.Burst)
		if err != nil {
			return nil, fmt.Errorf("httpapi: create submit rate limiter: %w", err)
		}
		limiter = created
	}
	if limiter == nil {
		memory, err := httpx.NewMemoryRateLimiter(httpx.RateLimitConfig{
			Rate:  rate.Limit(float64(rule.PerMinute) / 60),
			Burst: rule.Burst,
		})
		if err != nil {
			return nil, fmt.Errorf("httpapi: create submit rate limiter: %w", err)
		}
		limiter = memory
	}

	middleware, err := httpx.RateLimitWith(limiter, httpx.RateLimitMiddlewareConfig{
		KeyFunc: func(r *http.Request) string {
			return "forms_submit:ip:" + httpx.RequestIP(r)
		},
		FailOpen: !cfg.FailClosed,
	})
	if err != nil {
		return nil, fmt.Errorf("httpapi: create submit rate limit middleware: %w", err)
	}
	return middleware, nil
}

func passThrough(next http.Handler) http.Handler {
	return next
}

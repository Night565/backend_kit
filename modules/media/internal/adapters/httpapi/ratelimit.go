package httpapi

import (
	"fmt"
	"net/http"

	"golang.org/x/time/rate"

	"github.com/Night565/backend_kit/core/httpx"
)

const (
	defaultUploadPerMinute = 30
	defaultUploadBurst     = 10
)

func newUploadRateLimit(cfg RateLimitConfig, identity IdentityFunc) (func(http.Handler) http.Handler, error) {
	if cfg.Disable {
		return passThrough, nil
	}
	rule := cfg.Upload
	if rule.PerMinute <= 0 {
		rule.PerMinute = defaultUploadPerMinute
	}
	if rule.Burst <= 0 {
		rule.Burst = defaultUploadBurst
	}
	if rule.PerMinute <= 0 || rule.Burst <= 0 {
		return nil, fmt.Errorf("httpapi: upload rate limit must be positive")
	}

	limiter := cfg.Limiter
	if limiter == nil && cfg.LimiterFactory != nil {
		created, err := cfg.LimiterFactory("media_upload", rule.PerMinute, rule.Burst)
		if err != nil {
			return nil, fmt.Errorf("httpapi: create upload rate limiter: %w", err)
		}
		limiter = created
	}
	if limiter == nil {
		memory, err := httpx.NewMemoryRateLimiter(httpx.RateLimitConfig{
			Rate:  rate.Limit(float64(rule.PerMinute) / 60),
			Burst: rule.Burst,
		})
		if err != nil {
			return nil, fmt.Errorf("httpapi: create upload rate limiter: %w", err)
		}
		limiter = memory
	}

	middleware, err := httpx.RateLimitWith(limiter, httpx.RateLimitMiddlewareConfig{
		KeyFunc: func(r *http.Request) string {
			if current, ok := identity(r.Context()); ok {
				return "media_upload:user:" + current.UserID.String()
			}
			return "media_upload:ip:" + httpx.RequestIP(r)
		},
		FailOpen: true,
	})
	if err != nil {
		return nil, fmt.Errorf("httpapi: create upload rate limit middleware: %w", err)
	}
	return middleware, nil
}

func passThrough(next http.Handler) http.Handler {
	return next
}

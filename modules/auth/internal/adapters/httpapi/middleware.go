package httpapi

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"

	"golang.org/x/time/rate"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/identity"
)

const maxUserAgentRunes = 512

func (h *Handler) noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, present, err := h.resolveIdentity(r)
		if err != nil {
			if apperrors.IsCode(err, apperrors.CodeUnauthorized) {
				h.cookies.clear(w)
				next.ServeHTTP(w, r)
				return
			}
			logger.FromContext(r.Context()).Warn("auth identity resolution failed", "error", err)
			next.ServeHTTP(w, r)
			return
		}
		if !present {
			next.ServeHTTP(w, r)
			return
		}

		next.ServeHTTP(w, r.WithContext(identity.With(r.Context(), current)))
	})
}

func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := identity.From(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}

		current, present, err := h.resolveIdentity(r)
		if err != nil {
			if apperrors.IsCode(err, apperrors.CodeUnauthorized) {
				h.cookies.clear(w)
			}
			httpx.WriteError(w, r, err)
			return
		}
		if !present {
			h.cookies.clear(w)
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}

		next.ServeHTTP(w, r.WithContext(identity.With(r.Context(), current)))
	})
}

func (h *Handler) resolveIdentity(r *http.Request) (identity.Identity, bool, error) {
	rawToken := h.cookies.read(r)
	if rawToken == "" {
		return identity.Identity{}, false, nil
	}

	result, err := h.service.Authenticate(r.Context(), rawToken)
	if err != nil {
		return identity.Identity{}, false, err
	}

	return identity.Identity{
		User:     result.User,
		Session:  result.Session,
		RawToken: result.RawToken,
	}, true, nil
}

func newRateLimit(prefix string, rule RateLimitRule, shared httpx.RateLimiter, factory httpx.RateLimiterFactory, disabled bool) (func(http.Handler) http.Handler, error) {
	if disabled {
		return passThrough, nil
	}
	if rule.PerMinute <= 0 || rule.Burst <= 0 {
		return nil, fmt.Errorf("httpapi: %s rate limit must be positive", prefix)
	}

	limiter := shared
	if limiter == nil && factory != nil {
		created, err := factory(prefix, rule.PerMinute, rule.Burst)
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
			return prefix + ":" + httpx.RequestIP(r)
		},
		FailOpen: false,
	})
	if err != nil {
		return nil, fmt.Errorf("httpapi: create %s rate limit middleware: %w", prefix, err)
	}
	return middleware, nil
}

func passThrough(next http.Handler) http.Handler {
	return next
}

func sanitizeIP(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return addr.Unmap().String()
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

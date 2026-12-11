package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"

	"golang.org/x/time/rate"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

const maxUserAgentRunes = 512

type identity struct {
	user     domain.User
	session  domain.Session
	rawToken string
}

type identityKey struct{}

func identityFrom(ctx context.Context) (identity, bool) {
	value, ok := ctx.Value(identityKey{}).(identity)
	return value, ok
}

func (h *Handler) noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawToken := h.cookies.read(r)
		if rawToken == "" {
			h.cookies.clear(w)
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}

		result, err := h.service.Authenticate(r.Context(), rawToken)
		if err != nil {
			if apperrors.IsCode(err, apperrors.CodeUnauthorized) {
				h.cookies.clear(w)
			}
			httpx.WriteError(w, r, err)
			return
		}

		ctx := context.WithValue(r.Context(), identityKey{}, identity{
			user:     result.User,
			session:  result.Session,
			rawToken: result.RawToken,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func newRateLimit(prefix string, rule RateLimitRule, shared httpx.RateLimiter, disabled bool) (func(http.Handler) http.Handler, error) {
	if disabled {
		return passThrough, nil
	}
	if rule.PerMinute <= 0 || rule.Burst <= 0 {
		return nil, fmt.Errorf("httpapi: %s rate limit must be positive", prefix)
	}

	limiter := shared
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

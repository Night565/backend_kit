package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
)

func rateLimitHandler(t *testing.T, cfg httpx.RateLimitConfig) http.Handler {
	t.Helper()
	middleware, err := httpx.RateLimit(cfg)
	if err != nil {
		t.Fatalf("RateLimit: %v", err)
	}
	return middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func TestRateLimitRejectsAfterBurst(t *testing.T) {
	handler := rateLimitHandler(t, httpx.RateLimitConfig{Rate: 1, Burst: 1})
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.1:1000"

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request)
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d", first.Code)
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, request)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("Retry-After header is missing")
	}
	if !strings.Contains(second.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("unexpected body: %s", second.Body.String())
	}
}

func TestRateLimitIsPerKey(t *testing.T) {
	handler := rateLimitHandler(t, httpx.RateLimitConfig{
		Rate:  1,
		Burst: 1,
		KeyFunc: func(r *http.Request) string {
			return r.Header.Get("X-Client")
		},
	})

	request := func(client string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-Client", client)
		return r
	}

	if rec := serve(handler, request("a")); rec.Code != http.StatusOK {
		t.Fatalf("first key status = %d", rec.Code)
	}
	if rec := serve(handler, request("b")); rec.Code != http.StatusOK {
		t.Fatalf("second key status = %d", rec.Code)
	}
	if rec := serve(handler, request("a")); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("repeated key status = %d", rec.Code)
	}
}

func TestRateLimitRefillsOverTime(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	handler := rateLimitHandler(t, httpx.RateLimitConfig{
		Rate:  1,
		Burst: 1,
		Now:   clock,
	})
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.1:1000"

	if rec := serve(handler, request); rec.Code != http.StatusOK {
		t.Fatalf("first status = %d", rec.Code)
	}
	if rec := serve(handler, request); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d", rec.Code)
	}

	now = now.Add(2 * time.Second)

	if rec := serve(handler, request); rec.Code != http.StatusOK {
		t.Fatalf("after refill status = %d", rec.Code)
	}
}

func serve(handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestRateLimitConfigValidation(t *testing.T) {
	if _, err := httpx.RateLimit(httpx.RateLimitConfig{Burst: 1}); err == nil {
		t.Fatal("expected an error for a non-positive rate")
	}
	if _, err := httpx.RateLimit(httpx.RateLimitConfig{Rate: rate.Limit(1)}); err == nil {
		t.Fatal("expected an error for a non-positive burst")
	}
	if _, err := httpx.RateLimitWith(nil, httpx.RateLimitMiddlewareConfig{}); err == nil {
		t.Fatal("expected an error for a nil limiter")
	}
}

type stubLimiter struct {
	allowed bool
	retry   time.Duration
	err     error
}

func (s stubLimiter) Allow(context.Context, string) (bool, time.Duration, error) {
	return s.allowed, s.retry, s.err
}

func rateLimitWithHandler(t *testing.T, limiter httpx.RateLimiter, cfg httpx.RateLimitMiddlewareConfig) http.Handler {
	t.Helper()
	middleware, err := httpx.RateLimitWith(limiter, cfg)
	if err != nil {
		t.Fatalf("RateLimitWith: %v", err)
	}
	return middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func TestRateLimitWithRejects(t *testing.T) {
	handler := rateLimitWithHandler(t, stubLimiter{allowed: false, retry: 2 * time.Second}, httpx.RateLimitMiddlewareConfig{})

	recorder := serve(handler, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", recorder.Code)
	}
	if recorder.Header().Get("Retry-After") != "2" {
		t.Fatalf("Retry-After = %q", recorder.Header().Get("Retry-After"))
	}
}

func TestRateLimitWithFailsClosed(t *testing.T) {
	handler := rateLimitWithHandler(t, stubLimiter{err: errors.New("redis down")}, httpx.RateLimitMiddlewareConfig{})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))
	recorder := serve(handler, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"unavailable"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestRateLimitWithFailsOpen(t *testing.T) {
	handler := rateLimitWithHandler(t, stubLimiter{err: errors.New("redis down")}, httpx.RateLimitMiddlewareConfig{FailOpen: true})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))
	recorder := serve(handler, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestRateLimitWithObservesOutcomes(t *testing.T) {
	var outcomes []string
	observe := func(event httpx.RateLimitEvent) {
		outcomes = append(outcomes, event.Outcome)
	}

	denied := rateLimitWithHandler(t, stubLimiter{allowed: false, retry: time.Second}, httpx.RateLimitMiddlewareConfig{Observe: observe})
	serve(denied, httptest.NewRequest(http.MethodGet, "/", nil))

	allowed := rateLimitWithHandler(t, stubLimiter{allowed: true}, httpx.RateLimitMiddlewareConfig{Observe: observe})
	serve(allowed, httptest.NewRequest(http.MethodGet, "/", nil))

	if strings.Join(outcomes, ",") != "denied,allowed" {
		t.Fatalf("outcomes = %v", outcomes)
	}
}

package httpx_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
)

type idempotentHandler struct {
	handler http.Handler
	calls   atomic.Int64
}

func newIdempotentHandler(t *testing.T, cfg httpx.IdempotencyConfig) *idempotentHandler {
	t.Helper()
	h := &idempotentHandler{}
	middleware, err := httpx.Idempotency(cfg)
	if err != nil {
		t.Fatalf("Idempotency: %v", err)
	}
	h.handler = middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"body": string(body),
		})
	}))
	return h
}

func idempotentRequest(key, body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/payments", strings.NewReader(body))
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))
	return request
}

func TestIdempotencyReplaysResponse(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store:      httpx.NewMemoryIdempotencyStore(),
		RequireKey: true,
	})

	first := httptest.NewRecorder()
	handler.handler.ServeHTTP(first, idempotentRequest("key-1", `{"amount":10}`))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d", first.Code)
	}

	second := httptest.NewRecorder()
	handler.handler.ServeHTTP(second, idempotentRequest("key-1", `{"amount":10}`))
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d", second.Code)
	}

	if handler.calls.Load() != 1 {
		t.Fatalf("handler calls = %d", handler.calls.Load())
	}
	if second.Body.String() != first.Body.String() {
		t.Fatalf("replayed body differs:\nfirst:  %s\nsecond: %s", first.Body.String(), second.Body.String())
	}
	if second.Header().Get(httpx.IdempotencyReplayHeader) != "true" {
		t.Fatal("replay header is missing")
	}
}

func TestIdempotencyConflictsOnDifferentBody(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store:      httpx.NewMemoryIdempotencyStore(),
		RequireKey: true,
	})

	handler.handler.ServeHTTP(httptest.NewRecorder(), idempotentRequest("key-1", `{"amount":10}`))

	second := httptest.NewRecorder()
	handler.handler.ServeHTTP(second, idempotentRequest("key-1", `{"amount":20}`))

	if second.Code != http.StatusConflict {
		t.Fatalf("status = %d", second.Code)
	}
	if handler.calls.Load() != 1 {
		t.Fatalf("handler calls = %d", handler.calls.Load())
	}
}

func TestIdempotencyRejectsConcurrentRequest(t *testing.T) {
	store := httpx.NewMemoryIdempotencyStore()
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int64

	middleware, err := httpx.Idempotency(httpx.IdempotencyConfig{Store: store, RequireKey: true})
	if err != nil {
		t.Fatalf("Idempotency: %v", err)
	}
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		w.WriteHeader(http.StatusOK)
	}))

	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		handler.ServeHTTP(httptest.NewRecorder(), idempotentRequest("key-1", `{}`))
	}()

	<-started

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, idempotentRequest("key-1", `{}`))

	close(release)
	<-firstDone

	if second.Code != http.StatusConflict {
		t.Fatalf("status = %d", second.Code)
	}
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d", calls.Load())
	}
}

func TestIdempotencyRetriesAfterServerError(t *testing.T) {
	store := httpx.NewMemoryIdempotencyStore()
	var calls atomic.Int64

	middleware, err := httpx.Idempotency(httpx.IdempotencyConfig{Store: store, RequireKey: true})
	if err != nil {
		t.Fatalf("Idempotency: %v", err)
	}
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			httpx.WriteError(w, r, apperrors.Internal(errors.New("boom")))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, idempotentRequest("key-1", `{}`))
	if first.Code != http.StatusInternalServerError {
		t.Fatalf("first status = %d", first.Code)
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, idempotentRequest("key-1", `{}`))
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d", second.Code)
	}
	if calls.Load() != 2 {
		t.Fatalf("handler calls = %d", calls.Load())
	}
}

func TestIdempotencyRequiresKeyWhenConfigured(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store:      httpx.NewMemoryIdempotencyStore(),
		RequireKey: true,
	})

	recorder := httptest.NewRecorder()
	handler.handler.ServeHTTP(recorder, idempotentRequest("", `{}`))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestIdempotencyOptionalKeyPassesThrough(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store: httpx.NewMemoryIdempotencyStore(),
	})

	handler.handler.ServeHTTP(httptest.NewRecorder(), idempotentRequest("", `{}`))
	handler.handler.ServeHTTP(httptest.NewRecorder(), idempotentRequest("", `{}`))

	if handler.calls.Load() != 2 {
		t.Fatalf("handler calls = %d", handler.calls.Load())
	}
}

func TestIdempotencySkipsReadRequests(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store: httpx.NewMemoryIdempotencyStore(),
	})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/payments", nil)
	request.Header.Set("Idempotency-Key", "key-1")
	handler.handler.ServeHTTP(httptest.NewRecorder(), request)
	handler.handler.ServeHTTP(httptest.NewRecorder(), request)

	if handler.calls.Load() != 2 {
		t.Fatalf("handler calls = %d", handler.calls.Load())
	}
}

func TestIdempotencyRejectsInvalidKey(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store:      httpx.NewMemoryIdempotencyStore(),
		RequireKey: true,
	})

	recorder := httptest.NewRecorder()
	handler.handler.ServeHTTP(recorder, idempotentRequest("bad key", `{}`))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestIdempotencyRequiresStore(t *testing.T) {
	if _, err := httpx.Idempotency(httpx.IdempotencyConfig{}); err == nil {
		t.Fatal("expected an error for a missing store")
	}
}

func TestIdempotencyDoesNotStoreOversizedResponse(t *testing.T) {
	store := httpx.NewMemoryIdempotencyStore()
	var calls atomic.Int64

	middleware, err := httpx.Idempotency(httpx.IdempotencyConfig{
		Store:           store,
		RequireKey:      true,
		MaxResponseBody: 8,
	})
	if err != nil {
		t.Fatalf("Idempotency: %v", err)
	}
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
	}))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, idempotentRequest("key-1", `{}`))
	if first.Body.Len() != 100 {
		t.Fatalf("first body length = %d", first.Body.Len())
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, idempotentRequest("key-1", `{}`))

	if calls.Load() != 2 {
		t.Fatalf("handler calls = %d", calls.Load())
	}
}

func TestMemoryIdempotencyStoreExpiresRecords(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	store := httpx.NewMemoryIdempotencyStoreWithClock(func() time.Time { return now })
	ctx := context.Background()

	record, created, err := store.Begin(ctx, "key", "fp", time.Minute)
	if err != nil || !created {
		t.Fatalf("Begin = %v, %v", created, err)
	}
	if err := store.Complete(ctx, "key", httpx.IdempotencyRecord{Fingerprint: "fp", Attempt: record.Attempt, Status: 200}, time.Minute); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	now = now.Add(2 * time.Minute)

	if _, created, err := store.Begin(ctx, "key", "fp", time.Minute); err != nil || !created {
		t.Fatalf("Begin after expiry = %v, %v", created, err)
	}
}

func TestIdempotencyDoesNotReplaySetCookie(t *testing.T) {
	store := httpx.NewMemoryIdempotencyStore()
	var calls atomic.Int64

	middleware, err := httpx.Idempotency(httpx.IdempotencyConfig{Store: store, RequireKey: true})
	if err != nil {
		t.Fatalf("Idempotency: %v", err)
	}
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "secret"})
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, idempotentRequest("key-1", `{}`))
	if len(first.Result().Cookies()) != 1 {
		t.Fatal("first response must set a cookie")
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, idempotentRequest("key-1", `{}`))
	if len(second.Result().Cookies()) != 0 {
		t.Fatalf("replayed cookies = %v", second.Result().Cookies())
	}
	if second.Header().Get(httpx.IdempotencyReplayHeader) != "true" {
		t.Fatal("replay header is missing")
	}
}

func TestIdempotencyPayloadTooLarge(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store:          httpx.NewMemoryIdempotencyStore(),
		RequireKey:     true,
		MaxRequestBody: 8,
	})
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("x", 32)))
	request.Header.Set("Idempotency-Key", "key-1")
	request.Body = http.MaxBytesReader(httptest.NewRecorder(), request.Body, 4)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	recorder := httptest.NewRecorder()
	handler.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestIdempotencyDoesNotCacheTransientStatus(t *testing.T) {
	store := httpx.NewMemoryIdempotencyStore()
	var calls atomic.Int64

	middleware, err := httpx.Idempotency(httpx.IdempotencyConfig{Store: store, RequireKey: true})
	if err != nil {
		t.Fatalf("Idempotency: %v", err)
	}
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if calls.Load() == 1 {
			httpx.WriteError(w, r, apperrors.RateLimited("slow down"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, idempotentRequest("key-1", `{}`))
	if first.Code != http.StatusTooManyRequests {
		t.Fatalf("first status = %d", first.Code)
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, idempotentRequest("key-1", `{}`))
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d", second.Code)
	}
	if calls.Load() != 2 {
		t.Fatalf("handler calls = %d", calls.Load())
	}
}

func TestMemoryIdempotencyStoreRejectsStaleAttempt(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	store := httpx.NewMemoryIdempotencyStoreWithClock(func() time.Time { return now })
	ctx := context.Background()

	first, created, err := store.Begin(ctx, "key", "fp", time.Minute)
	if err != nil || !created {
		t.Fatalf("first Begin = %v, %v", created, err)
	}

	now = now.Add(2 * time.Minute)
	second, created, err := store.Begin(ctx, "key", "fp", time.Minute)
	if err != nil || !created {
		t.Fatalf("second Begin = %v, %v", created, err)
	}
	if second.Attempt == first.Attempt {
		t.Fatal("attempt id was not rotated")
	}

	if err := store.Complete(ctx, "key", httpx.IdempotencyRecord{Fingerprint: "fp", Attempt: first.Attempt, Status: 200}, time.Minute); err == nil {
		t.Fatal("stale attempt must not complete the record")
	}
	if err := store.Complete(ctx, "key", httpx.IdempotencyRecord{Fingerprint: "fp", Attempt: second.Attempt, Status: 200}, time.Minute); err != nil {
		t.Fatalf("Complete current attempt: %v", err)
	}
}

func TestIdempotencyObservesOutcomes(t *testing.T) {
	var outcomes []string
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store:      httpx.NewMemoryIdempotencyStore(),
		RequireKey: true,
		Observe: func(event httpx.IdempotencyEvent) {
			outcomes = append(outcomes, event.Outcome)
		},
	})

	handler.handler.ServeHTTP(httptest.NewRecorder(), idempotentRequest("key-1", `{}`))
	handler.handler.ServeHTTP(httptest.NewRecorder(), idempotentRequest("key-1", `{}`))

	if strings.Join(outcomes, ",") != "stored,replayed" {
		t.Fatalf("outcomes = %v", outcomes)
	}
}

func TestIdempotencyKeyFuncScopesKeys(t *testing.T) {
	handler := newIdempotentHandler(t, httpx.IdempotencyConfig{
		Store:      httpx.NewMemoryIdempotencyStore(),
		RequireKey: true,
		KeyFunc: func(r *http.Request, key string) string {
			return r.Header.Get("X-Scope") + ":" + key
		},
	})

	first := idempotentRequest("key-1", `{"amount":10}`)
	first.Header.Set("X-Scope", "user-a")
	handler.handler.ServeHTTP(httptest.NewRecorder(), first)

	second := idempotentRequest("key-1", `{"amount":10}`)
	second.Header.Set("X-Scope", "user-b")
	handler.handler.ServeHTTP(httptest.NewRecorder(), second)

	if handler.calls.Load() != 2 {
		t.Fatalf("handler calls = %d, want 2", handler.calls.Load())
	}

	replay := idempotentRequest("key-1", `{"amount":10}`)
	replay.Header.Set("X-Scope", "user-a")
	recorder := httptest.NewRecorder()
	handler.handler.ServeHTTP(recorder, replay)
	if recorder.Header().Get(httpx.IdempotencyReplayHeader) != "true" {
		t.Fatal("scoped replay header is missing")
	}
	if handler.calls.Load() != 2 {
		t.Fatalf("handler calls after replay = %d", handler.calls.Load())
	}
}

package httpx_test

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
)

type healthBody struct {
	Data struct {
		Status string `json:"status"`
		Checks []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"checks"`
	} `json:"data"`
}

func TestLiveness(t *testing.T) {
	handler := httpx.Health()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/live", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body healthBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Status != "ok" {
		t.Fatalf("status = %q", body.Data.Status)
	}
}

func TestReadinessOK(t *testing.T) {
	handler := httpx.Health(httpx.Check{
		Name:  "postgres",
		Check: func(ctx context.Context) error { return nil },
	})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body healthBody
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	if body.Data.Status != "ok" || len(body.Data.Checks) != 1 || body.Data.Checks[0].Status != "ok" {
		t.Fatalf("unexpected report: %+v", body)
	}
}

func TestReadinessFailure(t *testing.T) {
	handler := httpx.Health(
		httpx.Check{
			Name:  "postgres",
			Check: func(ctx context.Context) error { return stderrors.New("connection refused by 10.0.0.5") },
		},
		httpx.Check{
			Name:  "storage",
			Check: func(ctx context.Context) error { return nil },
		},
	)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	if strings.Contains(body, "10.0.0.5") {
		t.Fatalf("check error leaked: %s", body)
	}
	if !strings.Contains(body, `"status":"failed"`) {
		t.Fatalf("unexpected report: %s", body)
	}
}

func TestReadinessPanicDoesNotCrash(t *testing.T) {
	handler := httpx.Health(httpx.Check{
		Name:  "broken",
		Check: func(context.Context) error { panic("boom") },
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"status":"failed"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestReadinessNilCheckFails(t *testing.T) {
	handler := httpx.Health(httpx.Check{Name: "missing"})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestReadinessRespectsTotalTimeout(t *testing.T) {
	handler := httpx.HealthWithConfig(httpx.HealthConfig{TotalTimeout: 50 * time.Millisecond}, httpx.Check{
		Name:    "slow",
		Timeout: time.Second,
		Check: func(context.Context) error {
			time.Sleep(500 * time.Millisecond)
			return nil
		},
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	start := time.Now()
	handler.ServeHTTP(recorder, request)
	if elapsed := time.Since(start); elapsed > 400*time.Millisecond {
		t.Fatalf("readiness took %s", elapsed)
	}
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestReadinessCache(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	calls := 0
	handler := httpx.HealthWithConfig(httpx.HealthConfig{
		CacheTTL: time.Minute,
		Now:      func() time.Time { return now },
	}, httpx.Check{
		Name: "postgres",
		Check: func(context.Context) error {
			calls++
			return nil
		},
	})

	serve := func() {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d", recorder.Code)
		}
	}

	serve()
	serve()
	if calls != 1 {
		t.Fatalf("cached check calls = %d", calls)
	}

	now = now.Add(2 * time.Minute)
	serve()
	if calls != 2 {
		t.Fatalf("check calls after expiry = %d", calls)
	}
}

func TestReadinessRequiresAuth(t *testing.T) {
	guard, err := httpx.BearerAuth("ready-secret")
	if err != nil {
		t.Fatalf("BearerAuth: %v", err)
	}
	calls := 0
	handler := httpx.HealthWithConfig(httpx.HealthConfig{ReadyAuth: guard}, httpx.Check{
		Name: "postgres",
		Check: func(context.Context) error {
			calls++
			return nil
		},
	})

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", unauthorized.Code)
	}
	if calls != 0 {
		t.Fatal("readiness check ran for an unauthorized request")
	}

	authorized := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	authorized.Header.Set("Authorization", "Bearer ready-secret")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, authorized)
	if recorder.Code != http.StatusOK {
		t.Fatalf("authorized status = %d", recorder.Code)
	}
	if calls != 1 {
		t.Fatalf("check calls = %d", calls)
	}
}

func TestReadinessDisabled(t *testing.T) {
	handler := httpx.HealthWithConfig(httpx.HealthConfig{DisableReady: true})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestHealthRejectsWrongMethod(t *testing.T) {
	handler := httpx.Health()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/health/live", nil))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"method_not_allowed"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestHealthUnknownPathUsesJSONContract(t *testing.T) {
	handler := httpx.Health()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/nope", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"not_found"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

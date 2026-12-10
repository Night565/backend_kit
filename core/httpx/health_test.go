package httpx_test

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

package httpx_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
)

func TestWriteJSON(t *testing.T) {
	recorder := httptest.NewRecorder()

	httpx.WriteJSON(recorder, http.StatusCreated, map[string]any{"id": 7})

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("content type = %q", got)
	}
	if body := strings.TrimSpace(recorder.Body.String()); body != `{"data":{"id":7}}` {
		t.Fatalf("body = %s", body)
	}
}

func TestNoContent(t *testing.T) {
	recorder := httptest.NewRecorder()

	httpx.NoContent(recorder)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q", recorder.Body.String())
	}
}

type errorBody struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Details   []struct {
			Field string `json:"field"`
			Code  string `json:"code"`
		} `json:"details"`
	} `json:"error"`
}

func TestWriteErrorUsesContract(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	request = request.WithContext(logger.WithRequestID(request.Context(), "req-1"))

	err := apperrors.Validation(
		apperrors.Detail{Field: "email", Code: "invalid_format"},
	)
	httpx.WriteError(recorder, request, err)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", recorder.Code)
	}

	var body errorBody
	if decodeErr := json.Unmarshal(recorder.Body.Bytes(), &body); decodeErr != nil {
		t.Fatalf("decode body: %v\n%s", decodeErr, recorder.Body.String())
	}
	if body.Error.Code != "validation_failed" || body.Error.RequestID != "req-1" {
		t.Fatalf("unexpected error body: %+v", body)
	}
	if len(body.Error.Details) != 1 || body.Error.Details[0].Field != "email" {
		t.Fatalf("details = %+v", body.Error.Details)
	}
}

func TestWriteErrorHidesUnknownCause(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	httpx.WriteError(recorder, request, errorString("select * from auth_users failed"))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	if strings.Contains(body, "auth_users") {
		t.Fatalf("internal detail leaked: %s", body)
	}
	if !strings.Contains(body, `"code":"internal_error"`) {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestWriteErrorRendersApplicationCodes(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{apperrors.InvalidRequest("bad body"), 400},
		{apperrors.Unauthorized("no session"), 401},
		{apperrors.Forbidden("no access"), 403},
		{apperrors.NotFound("missing"), 404},
		{apperrors.Conflict("duplicate"), 409},
		{apperrors.RateLimited("slow down"), 429},
		{apperrors.Unavailable("down"), 503},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))
		httpx.WriteError(recorder, request, tc.err)
		if recorder.Code != tc.want {
			t.Errorf("status for %v = %d, want %d", tc.err, recorder.Code, tc.want)
		}
	}
}

func TestWriteJSONEncodingFailureReturns500(t *testing.T) {
	recorder := httptest.NewRecorder()
	httpx.WriteJSON(recorder, http.StatusOK, map[string]any{"bad": make(chan int)})

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"internal_error"`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestWriteErrorSetsRetryAfterForUnavailable(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	httpx.WriteError(recorder, request, apperrors.Unavailable("down"))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Retry-After"); got == "" {
		t.Fatal("Retry-After header is missing")
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

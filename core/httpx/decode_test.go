package httpx_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Night565/backend_kit/core/httpx"
)

type echoPayload struct {
	Name string `json:"name"`
}

func decodeHandler(limit int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload echoPayload
		var err error
		if limit > 0 {
			err = httpx.DecodeJSONWithLimit(w, r, &payload, limit)
		} else {
			err = httpx.DecodeJSON(w, r, &payload)
		}
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, payload)
	})
}

func postJSON(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestDecodeJSON(t *testing.T) {
	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, postJSON(`{"name":"widget"}`))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Data echoPayload `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Name != "widget" {
		t.Fatalf("name = %q", body.Data.Name)
	}
}

func TestDecodeJSONRejectsMalformedBody(t *testing.T) {
	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, postJSON(`{"name":`))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "unexpected EOF") {
		t.Fatalf("parser detail leaked: %s", recorder.Body.String())
	}
}

func TestDecodeJSONRejectsInvalidMediaType(t *testing.T) {
	request := postJSON(`{"name":"widget"}`)
	request.Header.Set("Content-Type", "application/jsonx")
	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestDecodeJSONAcceptsJSONSuffix(t *testing.T) {
	request := postJSON(`{"name":"widget"}`)
	request.Header.Set("Content-Type", "application/vnd.company+json; charset=utf-8")
	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestDecodeJSONRejectsEmptyBody(t *testing.T) {
	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, postJSON(""))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestDecodeJSONRejectsWrongContentType(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"x"}`))
	request.Header.Set("Content-Type", "text/plain")

	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"unsupported_media_type"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestDecodeJSONAcceptsContentTypeWithCharset(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"x"}`))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")

	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestDecodeJSONEnforcesLimit(t *testing.T) {
	recorder := httptest.NewRecorder()
	decodeHandler(16).ServeHTTP(recorder, postJSON(`{"name":"a very long value that exceeds the limit"}`))

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"payload_too_large"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

func TestDecodeJSONRejectsTrailingValue(t *testing.T) {
	recorder := httptest.NewRecorder()
	decodeHandler(0).ServeHTTP(recorder, postJSON(`{"name":"a"} {"name":"b"}`))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

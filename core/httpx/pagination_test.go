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

func TestParsePageDefaults(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/items", nil)

	page, err := httpx.ParsePage(request, 0, 0)
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	if page.Limit != httpx.DefaultPageLimit || page.Cursor != "" {
		t.Fatalf("page = %+v", page)
	}
}

func TestParsePageValues(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/items?limit=50&cursor=abc123", nil)

	page, err := httpx.ParsePage(request, 20, 100)
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	if page.Limit != 50 || page.Cursor != "abc123" {
		t.Fatalf("page = %+v", page)
	}
}

func TestParsePageValidation(t *testing.T) {
	cases := []struct {
		query string
		code  string
	}{
		{"?limit=abc", "integer"},
		{"?limit=0", "min"},
		{"?limit=-1", "min"},
		{"?limit=101", "max"},
		{"?cursor=" + strings.Repeat("x", 600), "max"},
	}

	for _, tc := range cases {
		request := httptest.NewRequest(http.MethodGet, "/items"+tc.query, nil)
		_, err := httpx.ParsePage(request, 20, 100)

		appErr, ok := apperrors.From(err)
		if !ok {
			t.Fatalf("%s: expected an application error, got %v", tc.query, err)
		}
		if appErr.Code != apperrors.CodeValidation || len(appErr.Details) != 1 || appErr.Details[0].Code != tc.code {
			t.Fatalf("%s: unexpected error %+v", tc.query, appErr)
		}
	}
}

func TestParsePageClampsDefaultLimit(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/items", nil)

	page, err := httpx.ParsePage(request, 500, 100)
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	if page.Limit != 100 {
		t.Fatalf("limit = %d", page.Limit)
	}
}

func TestWritePage(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/items", nil)
	request = request.WithContext(logger.WithLogger(request.Context(), logger.Nop()))

	httpx.WritePage(recorder, request, http.StatusOK, []string{"a", "b"}, httpx.NewPagination(2, "next"))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body struct {
		Data       []string `json:"data"`
		Pagination struct {
			Limit      int     `json:"limit"`
			NextCursor *string `json:"next_cursor"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Data) != 2 || body.Pagination.Limit != 2 {
		t.Fatalf("body = %+v", body)
	}
	if body.Pagination.NextCursor == nil || *body.Pagination.NextCursor != "next" {
		t.Fatalf("next cursor = %v", body.Pagination.NextCursor)
	}
}

func TestWritePageWithoutCursor(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/items", nil)

	httpx.WritePage(recorder, request, http.StatusOK, []string{}, httpx.NewPagination(20, ""))

	if !strings.Contains(recorder.Body.String(), `"next_cursor":null`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
}

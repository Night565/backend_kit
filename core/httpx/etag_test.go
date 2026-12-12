package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
)

func TestETagFromBytes(t *testing.T) {
	first := httpx.ETagFromBytes([]byte("hello"))
	second := httpx.ETagFromBytes([]byte("hello"))
	other := httpx.ETagFromBytes([]byte("world"))

	if first != second {
		t.Fatalf("etag is not deterministic: %q vs %q", first, second)
	}
	if first == other {
		t.Fatal("different payloads produced the same etag")
	}
	if len(first) < 3 || first[0] != '"' || first[len(first)-1] != '"' {
		t.Fatalf("etag is not quoted: %q", first)
	}
}

func TestETagFromVersion(t *testing.T) {
	etag, err := httpx.ETagFromVersion("v1")
	if err != nil {
		t.Fatalf("ETagFromVersion: %v", err)
	}
	if etag != `"v1"` {
		t.Fatalf("etag = %q", etag)
	}

	for _, invalid := range []string{"", `a"b`, "a b", "a\x7f"} {
		if _, err := httpx.ETagFromVersion(invalid); err == nil {
			t.Errorf("expected an error for %q", invalid)
		}
	}
}

func TestSetETag(t *testing.T) {
	recorder := httptest.NewRecorder()
	httpx.SetETag(recorder, `"v1"`)

	if got := recorder.Header().Get(httpx.ETagHeader); got != `"v1"` {
		t.Fatalf("etag = %q", got)
	}
}

func TestCheckIfMatch(t *testing.T) {
	cases := []struct {
		name    string
		headers []string
		current string
		want    int
		code    apperrors.Code
	}{
		{name: "no header", current: `"v1"`, want: 0},
		{name: "exact", headers: []string{`"v1"`}, current: `"v1"`, want: 0},
		{name: "mismatch", headers: []string{`"v2"`}, current: `"v1"`, want: 412, code: apperrors.CodePreconditionFailed},
		{name: "weak tag does not match", headers: []string{`W/"v1"`}, current: `"v1"`, want: 412, code: apperrors.CodePreconditionFailed},
		{name: "list", headers: []string{`"v0", "v1"`}, current: `"v1"`, want: 0},
		{name: "comma inside tag", headers: []string{`"v0,part"`}, current: `"v0,part"`, want: 0},
		{name: "wildcard", headers: []string{"*"}, current: `"v1"`, want: 0},
		{name: "wildcard without resource", headers: []string{"*"}, current: "", want: 412, code: apperrors.CodePreconditionFailed},
		{name: "missing resource", headers: []string{`"v1"`}, current: "", want: 412, code: apperrors.CodePreconditionFailed},
		{name: "multiple headers", headers: []string{`"v0"`, `"v1"`}, current: `"v1"`, want: 0},
		{name: "malformed", headers: []string{"v1"}, current: `"v1"`, want: 400, code: apperrors.CodeInvalidRequest},
		{name: "empty", headers: []string{""}, current: `"v1"`, want: 400, code: apperrors.CodeInvalidRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, "/", nil)
			for _, header := range tc.headers {
				request.Header.Add(httpx.IfMatchHeader, header)
			}

			err := httpx.CheckIfMatch(request, tc.current)
			if tc.want == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := apperrors.HTTPStatus(err); got != tc.want {
				t.Fatalf("status = %d, want %d", got, tc.want)
			}
			if !apperrors.IsCode(err, tc.code) {
				t.Fatalf("error = %v, want code %s", err, tc.code)
			}
		})
	}
}

func TestCheckIfNoneMatch(t *testing.T) {
	cases := []struct {
		name    string
		headers []string
		current string
		want    bool
		invalid bool
	}{
		{name: "no header", current: `"v1"`, want: false},
		{name: "exact", headers: []string{`"v1"`}, current: `"v1"`, want: true},
		{name: "weak matches", headers: []string{`W/"v1"`}, current: `"v1"`, want: true},
		{name: "mismatch", headers: []string{`"v2"`}, current: `"v1"`, want: false},
		{name: "wildcard", headers: []string{"*"}, current: `"v1"`, want: true},
		{name: "wildcard without resource", headers: []string{"*"}, current: "", want: false},
		{name: "malformed", headers: []string{"v1"}, current: `"v1"`, invalid: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			for _, header := range tc.headers {
				request.Header.Add(httpx.IfNoneMatchHeader, header)
			}

			matched, err := httpx.CheckIfNoneMatch(request, tc.current)
			if tc.invalid {
				if err == nil || apperrors.HTTPStatus(err) != 400 {
					t.Fatalf("expected a 400 error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if matched != tc.want {
				t.Fatalf("matched = %v, want %v", matched, tc.want)
			}
		})
	}
}

func TestNotModified(t *testing.T) {
	recorder := httptest.NewRecorder()
	httpx.SetETag(recorder, `"v1"`)
	httpx.NotModified(recorder)

	if recorder.Code != http.StatusNotModified {
		t.Fatalf("status = %d", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q", recorder.Body.String())
	}
	if got := recorder.Header().Get(httpx.ETagHeader); got != `"v1"` {
		t.Fatalf("etag = %q", got)
	}
}

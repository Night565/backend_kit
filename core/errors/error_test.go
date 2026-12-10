package errors_test

import (
	"encoding/json"
	stderrors "errors"
	"testing"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

func TestNewUsesDefaultMessage(t *testing.T) {
	err := apperrors.New(apperrors.CodeNotFound, "")

	if err.Code != apperrors.CodeNotFound {
		t.Fatalf("code = %q, want %q", err.Code, apperrors.CodeNotFound)
	}
	if err.Message != "Resource not found" {
		t.Fatalf("message = %q, want default message", err.Message)
	}
}

func TestNewKeepsCustomMessage(t *testing.T) {
	err := apperrors.New(apperrors.CodeConflict, "Email already registered")

	if err.Message != "Email already registered" {
		t.Fatalf("message = %q, want custom message", err.Message)
	}
}

func TestHTTPStatusMapping(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{apperrors.InvalidRequest(""), 400},
		{apperrors.Validation(), 422},
		{apperrors.Unauthorized(""), 401},
		{apperrors.Forbidden(""), 403},
		{apperrors.NotFound(""), 404},
		{apperrors.Conflict(""), 409},
		{apperrors.PreconditionFailed(""), 412},
		{apperrors.RateLimited(""), 429},
		{apperrors.PayloadTooLarge(""), 413},
		{apperrors.UnsupportedMediaType(""), 415},
		{apperrors.RequestTimeout(""), 504},
		{apperrors.Unavailable(""), 503},
		{apperrors.Internal(stderrors.New("db down")), 500},
		{stderrors.New("plain error"), 500},
		{nil, 500},
		{apperrors.New("custom_code", ""), 500},
	}

	for _, tc := range cases {
		if got := apperrors.HTTPStatus(tc.err); got != tc.want {
			t.Errorf("HTTPStatus(%v) = %d, want %d", tc.err, got, tc.want)
		}
	}
}

func TestCauseIsPreservedButNotExposed(t *testing.T) {
	cause := stderrors.New("unique constraint on auth_users.email")
	err := apperrors.Internal(cause)

	if !stderrors.Is(err, cause) {
		t.Fatal("cause is not reachable through errors.Is")
	}
	if err.Error() == cause.Error() {
		t.Fatal("Error() must not expose the internal cause")
	}
	if err.Error() != "Internal server error" {
		t.Fatalf("Error() = %q, want safe message", err.Error())
	}
}

func TestWithCauseDoesNotMutateOriginal(t *testing.T) {
	base := apperrors.NotFound("")
	cause := stderrors.New("row not found")

	withCause := base.WithCause(cause)

	if base.Unwrap() != nil {
		t.Fatal("original error was mutated")
	}
	if !stderrors.Is(withCause, cause) {
		t.Fatal("copy does not wrap the cause")
	}
}

func TestWithDetailsDoesNotMutateOriginal(t *testing.T) {
	base := apperrors.Validation(apperrors.Detail{Field: "email", Code: "required"})

	withDetails := base.WithDetails(apperrors.Detail{Field: "password", Code: "min"})

	if len(base.Details) != 1 {
		t.Fatalf("original details = %d, want 1", len(base.Details))
	}
	if len(withDetails.Details) != 2 {
		t.Fatalf("copy details = %d, want 2", len(withDetails.Details))
	}
}

func TestJSONShape(t *testing.T) {
	err := apperrors.Validation(
		apperrors.Detail{Field: "email", Code: "invalid_format"},
		apperrors.Detail{Field: "password", Code: "min"},
	)

	data, mErr := json.Marshal(err)
	if mErr != nil {
		t.Fatalf("marshal: %v", mErr)
	}

	want := `{"code":"validation_failed","message":"Validation failed","details":[{"field":"email","code":"invalid_format"},{"field":"password","code":"min"}]}`
	if string(data) != want {
		t.Fatalf("json = %s, want %s", data, want)
	}
}

func TestFromAndIsCodeThroughWrapping(t *testing.T) {
	inner := apperrors.NotFound("")
	wrapped := stderrors.Join(stderrors.New("context"), inner)

	appErr, ok := apperrors.From(wrapped)
	if !ok || appErr.Code != apperrors.CodeNotFound {
		t.Fatalf("From() = %v, %v", appErr, ok)
	}
	if !apperrors.IsCode(wrapped, apperrors.CodeNotFound) {
		t.Fatal("IsCode did not match a wrapped error")
	}
	if apperrors.IsCode(wrapped, apperrors.CodeConflict) {
		t.Fatal("IsCode matched an unrelated code")
	}
	if _, ok := apperrors.From(stderrors.New("plain")); ok {
		t.Fatal("From matched a plain error")
	}
}

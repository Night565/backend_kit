package validation_test

import (
	"testing"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/validation"
)

type registerRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8"`
	Age      int    `json:"age" validate:"gte=18"`
}

func TestStructReportsJSONFieldNames(t *testing.T) {
	vl := validation.New()

	err := vl.Struct(registerRequest{Email: "not-an-email", Password: "short", Age: 10})
	if err == nil {
		t.Fatal("expected validation error")
	}

	appErr, ok := apperrors.From(err)
	if !ok {
		t.Fatalf("error is not an application error: %v", err)
	}
	if appErr.Code != apperrors.CodeValidation {
		t.Fatalf("code = %q, want %q", appErr.Code, apperrors.CodeValidation)
	}
	if got := apperrors.HTTPStatus(err); got != 422 {
		t.Fatalf("status = %d, want 422", got)
	}

	want := map[string]string{
		"email":    "email",
		"password": "min",
		"age":      "gte",
	}
	if len(appErr.Details) != len(want) {
		t.Fatalf("details = %v, want %d entries", appErr.Details, len(want))
	}
	for _, detail := range appErr.Details {
		if want[detail.Field] != detail.Code {
			t.Errorf("detail %q = %q, want %q", detail.Field, detail.Code, want[detail.Field])
		}
	}
}

func TestStructAcceptsValidValue(t *testing.T) {
	vl := validation.New()

	if err := vl.Struct(registerRequest{Email: "user@example.com", Password: "long-enough", Age: 20}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStructAcceptsNil(t *testing.T) {
	if err := validation.New().Struct(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVarUsesProvidedFieldName(t *testing.T) {
	err := validation.New().Var("limit", 0, "min=1,max=100")

	appErr, ok := apperrors.From(err)
	if !ok {
		t.Fatalf("error is not an application error: %v", err)
	}
	if len(appErr.Details) != 1 || appErr.Details[0].Field != "limit" || appErr.Details[0].Code != "min" {
		t.Fatalf("details = %v", appErr.Details)
	}
}

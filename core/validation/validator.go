// Package validation wraps go-playground/validator and translates validation
// failures into the application error contract. Modules must return the same
// error shape to the HTTP layer regardless of which rules they use.
package validation

import (
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

// Validator is a reusable, concurrency-safe validation facade.
type Validator struct {
	v *validator.Validate
}

// New builds a Validator that reports field names using their json tags, so the
// API exposes the same names as the request contract.
func New() *Validator {
	v := validator.New()
	v.RegisterTagNameFunc(jsonFieldName)
	return &Validator{v: v}
}

// Struct validates a struct and returns an *apperrors.Error with
// CodeValidation on failure. A nil value is considered valid.
func (vl *Validator) Struct(s any) error {
	if s == nil {
		return nil
	}
	if err := vl.v.Struct(s); err != nil {
		return toAppError(err)
	}
	return nil
}

// Var validates a single value against a tag, for example
// Var("limit", limit, "min=1,max=100"). The field name is used in details.
func (vl *Validator) Var(field string, value any, tag string) error {
	if err := vl.v.Var(value, tag); err != nil {
		if ve, ok := err.(validator.ValidationErrors); ok {
			details := make([]apperrors.Detail, 0, len(ve))
			for _, fe := range ve {
				details = append(details, apperrors.Detail{
					Field: field,
					Code:  fe.Tag(),
				})
			}
			return apperrors.Validation(details...)
		}
		return apperrors.Internal(err)
	}
	return nil
}

// RegisterValidation adds a custom validation rule. It must be called during
// construction, before the Validator is used concurrently.
func (vl *Validator) RegisterValidation(tag string, fn validator.Func) error {
	return vl.v.RegisterValidation(tag, fn)
}

func toAppError(err error) error {
	ve, ok := err.(validator.ValidationErrors)
	if !ok {
		// InvalidValidationError means the code misused the library; expose it
		// as an internal error rather than blaming the client.
		return apperrors.Internal(err)
	}
	details := make([]apperrors.Detail, 0, len(ve))
	for _, fe := range ve {
		details = append(details, apperrors.Detail{
			Field: fe.Field(),
			Code:  fe.Tag(),
		})
	}
	return apperrors.Validation(details...)
}

// jsonFieldName resolves the public name of a field from its json tag.
func jsonFieldName(field reflect.StructField) string {
	name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
	if name == "" || name == "-" {
		return field.Name
	}
	return name
}

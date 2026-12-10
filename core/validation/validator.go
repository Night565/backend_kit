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
	v            *validator.Validate
	namespaceTag string
}

// Option customizes the validator during construction.
type Option func(*Validator)

// WithTagNameFunc overrides how public field names are resolved. For example,
// configuration structs use YAML names while API DTOs use JSON names.
func WithTagNameFunc(fn func(reflect.StructField) string) Option {
	return func(vl *Validator) {
		vl.v.RegisterTagNameFunc(fn)
	}
}

// WithNamespaceTag makes validation details report the full path of a nested
// field using the given struct tag, for example "app.http_addr" instead of just
// "http_addr". The tag name must match WithTagNameFunc.
func WithNamespaceTag(tag string) Option {
	return func(vl *Validator) {
		vl.namespaceTag = tag
	}
}

// New builds a Validator that reports field names using their json tags, so the
// API exposes the same names as the request contract.
func New(opts ...Option) *Validator {
	vl := &Validator{v: validator.New()}
	vl.v.RegisterTagNameFunc(jsonFieldName)
	for _, opt := range opts {
		opt(vl)
	}
	return vl
}

// Struct validates a struct and returns an *apperrors.Error with
// CodeValidation on failure. A nil value is considered valid.
func (vl *Validator) Struct(s any) error {
	if s == nil {
		return nil
	}
	if err := vl.v.Struct(s); err != nil {
		return vl.toAppError(s, err)
	}
	return nil
}

// Var validates a single value against a tag, for example
// Var("limit", limit, "min=1,max=100"). The field name is used in details.
func (vl *Validator) Var(field string, value any, tag string) error {
	if err := vl.v.Var(value, tag); err != nil {
		if validationErrs, ok := err.(validator.ValidationErrors); ok {
			details := make([]apperrors.Detail, 0, len(validationErrs))
			for _, fe := range validationErrs {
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

func (vl *Validator) toAppError(s any, err error) error {
	validationErrs, ok := err.(validator.ValidationErrors)
	if !ok {
		// InvalidValidationError means the code misused the library; expose it
		// as an internal error rather than blaming the client.
		return apperrors.Internal(err)
	}

	root := reflect.TypeOf(s)
	details := make([]apperrors.Detail, 0, len(validationErrs))
	for _, fe := range validationErrs {
		field := fe.Field()
		if vl.namespaceTag != "" {
			if path := structPath(root, fe.StructNamespace(), vl.namespaceTag); path != "" {
				field = path
			}
		}
		details = append(details, apperrors.Detail{
			Field: field,
			Code:  fe.Tag(),
		})
	}
	return apperrors.Validation(details...)
}

// structPath converts a validator struct namespace such as
// "App.Postgres.DSN" into a path built from struct tag names, for example
// "app.postgres.dsn".
func structPath(root reflect.Type, namespace, tag string) string {
	parts := strings.Split(namespace, ".")
	if len(parts) <= 1 {
		return ""
	}
	// Drop the root struct type name.
	parts = parts[1:]

	current := root
	for current.Kind() == reflect.Ptr {
		current = current.Elem()
	}

	names := make([]string, 0, len(parts))
	for _, goName := range parts {
		for current.Kind() == reflect.Ptr {
			current = current.Elem()
		}
		if current.Kind() != reflect.Struct {
			return ""
		}
		field, ok := current.FieldByName(goName)
		if !ok {
			return ""
		}
		name := strings.SplitN(field.Tag.Get(tag), ",", 2)[0]
		if name == "" || name == "-" {
			name = field.Name
		}
		names = append(names, name)
		current = field.Type
	}
	return strings.Join(names, ".")
}

// jsonFieldName resolves the public name of a field from its json tag.
func jsonFieldName(field reflect.StructField) string {
	name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
	if name == "" || name == "-" {
		return field.Name
	}
	return name
}

package validation

import (
	stderrors "errors"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

type Validator struct {
	v            *validator.Validate
	namespaceTag string
}

type Option func(*Validator)

func WithTagNameFunc(fn func(reflect.StructField) string) Option {
	return func(vl *Validator) {
		vl.v.RegisterTagNameFunc(fn)
	}
}

func WithNamespaceTag(tag string) Option {
	return func(vl *Validator) {
		vl.namespaceTag = tag
	}
}

func New(opts ...Option) *Validator {
	vl := &Validator{v: validator.New()}
	vl.v.RegisterTagNameFunc(jsonFieldName)
	for _, opt := range opts {
		opt(vl)
	}
	return vl
}

func (vl *Validator) Struct(s any) error {
	if s == nil {
		return nil
	}
	if err := vl.v.Struct(s); err != nil {
		return vl.toAppError(s, err)
	}
	return nil
}

func (vl *Validator) Var(field string, value any, tag string) error {
	if err := vl.v.Var(value, tag); err != nil {
		var validationErrs validator.ValidationErrors
		if stderrors.As(err, &validationErrs) {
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

func (vl *Validator) RegisterValidation(tag string, fn validator.Func) error {
	return vl.v.RegisterValidation(tag, fn)
}

func (vl *Validator) toAppError(s any, err error) error {
	var validationErrs validator.ValidationErrors
	if !stderrors.As(err, &validationErrs) {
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

func structPath(root reflect.Type, namespace, tag string) string {
	parts := strings.Split(namespace, ".")
	if len(parts) <= 1 {
		return ""
	}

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

func jsonFieldName(field reflect.StructField) string {
	name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
	if name == "" || name == "-" {
		return field.Name
	}
	return name
}

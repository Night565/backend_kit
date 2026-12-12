package domain

import (
	"regexp"
	"strings"

	"github.com/google/uuid"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$`)
	skuPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

func NormalizeSlug(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &FieldError{Field: "slug", Code: "required"}
	}
	if len(value) > MaxSlugLength || !slugPattern.MatchString(value) {
		return "", &FieldError{Field: "slug", Code: "invalid"}
	}
	return value, nil
}

func NormalizeSKU(raw, field string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &FieldError{Field: field, Code: "required"}
	}
	if len(value) > MaxSKULength || !skuPattern.MatchString(value) {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	return value, nil
}

func NormalizeCurrency(raw string) (string, error) {
	value := strings.ToUpper(strings.TrimSpace(raw))
	if value == "" {
		value = DefaultCurrency
	}
	if !validCurrency(value) {
		return "", &FieldError{Field: "currency", Code: "invalid"}
	}
	return value, nil
}

func normalizeOptionalUUID(value *uuid.UUID, field string) (*uuid.UUID, error) {
	if value == nil {
		return nil, nil
	}
	if *value == uuid.Nil {
		return nil, &FieldError{Field: field, Code: "invalid"}
	}
	return value, nil
}

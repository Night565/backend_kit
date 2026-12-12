package domain

import (
	"regexp"
	"strings"
)

const (
	DefaultCurrency = "RUB"

	MaxItems           = 200
	MaxQuantityPerLine = 999
	MaxCommentLength   = 2000
	MaxNameLength      = 200
	MaxEmailLength     = 254
	MaxPhoneLength     = 32
	MaxRegionLength    = 200
	MaxCityLength      = 120
	MaxPostalLength    = 20
	MaxAddressLength   = 200
	MaxPickupLength    = 200
	MaxNumberLength    = 40
)

var (
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	emailPattern    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phonePattern    = regexp.MustCompile(`^[0-9+()\-\s]{3,32}$`)
	postalPattern   = regexp.MustCompile(`^[0-9A-Za-z\- ]{2,20}$`)
	countryPattern  = regexp.MustCompile(`^[A-Z]{2}$`)
)

func NormalizeCurrency(raw string) (string, error) {
	value := strings.ToUpper(strings.TrimSpace(raw))
	if value == "" {
		value = DefaultCurrency
	}
	if !currencyPattern.MatchString(value) {
		return "", &FieldError{Field: "currency", Code: "invalid"}
	}
	return value, nil
}

func NormalizeText(value string, max int, field string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) > max {
		return "", &FieldError{Field: field, Code: "max"}
	}
	return value, nil
}

func NormalizeRequiredText(value string, max int, field string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", &FieldError{Field: field, Code: "required"}
	}
	if len(value) > max {
		return "", &FieldError{Field: field, Code: "max"}
	}
	return value, nil
}

func NormalizeEmail(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &FieldError{Field: "customer.email", Code: "required"}
	}
	if len(value) > MaxEmailLength || !emailPattern.MatchString(value) {
		return "", &FieldError{Field: "customer.email", Code: "email"}
	}
	return value, nil
}

func NormalizePhone(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &FieldError{Field: "customer.phone", Code: "required"}
	}
	if len(value) > MaxPhoneLength || !phonePattern.MatchString(value) {
		return "", &FieldError{Field: "customer.phone", Code: "tel"}
	}
	return value, nil
}

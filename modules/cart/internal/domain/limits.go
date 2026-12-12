package domain

import (
	"regexp"
	"strings"
	"time"
)

const (
	DefaultCurrency           = "RUB"
	DefaultMaxItems           = 100
	DefaultMaxQuantityPerLine = 99
	MaxItemsCeiling           = 1_000
	MaxQuantityCeiling        = 999
	DefaultGuestRetention     = 30 * 24 * time.Hour
	DefaultEmptyRetention     = 90 * 24 * time.Hour
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

type Limits struct {
	MaxItems           int
	MaxQuantityPerLine int
}

func (l Limits) WithDefaults() Limits {
	if l.MaxItems <= 0 {
		l.MaxItems = DefaultMaxItems
	}
	if l.MaxQuantityPerLine <= 0 {
		l.MaxQuantityPerLine = DefaultMaxQuantityPerLine
	}
	return l
}

func (l Limits) ValidateQuantity(quantity int) error {
	if quantity < 1 {
		return &FieldError{Field: "quantity", Code: "min"}
	}
	if quantity > l.MaxQuantityPerLine {
		return &FieldError{Field: "quantity", Code: "max"}
	}
	return nil
}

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

package domain

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const numberAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var numberPattern = regexp.MustCompile(`^ORD-[0-9]{8}-[0-9A-HJKMNP-TV-Z]{6}$`)

func NewNumber(now time.Time) (string, error) {
	suffix, err := randomSuffix(6)
	if err != nil {
		return "", err
	}
	return "ORD-" + now.UTC().Format("20060102") + "-" + suffix, nil
}

func ValidateNumber(number string) error {
	value := strings.TrimSpace(number)
	if value == "" {
		return &FieldError{Field: "number", Code: "required"}
	}
	if len(value) > MaxNumberLength {
		return &FieldError{Field: "number", Code: "max"}
	}
	if !numberPattern.MatchString(value) {
		return &FieldError{Field: "number", Code: "invalid"}
	}
	return nil
}

func randomSuffix(length int) (string, error) {
	buf := make([]byte, length)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("orders: generate order number: %w", err)
	}
	out := make([]byte, length)
	for index, value := range buf {
		out[index] = numberAlphabet[int(value)%len(numberAlphabet)]
	}
	return string(out), nil
}

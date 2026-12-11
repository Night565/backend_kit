package domain

import (
	"net/url"
	"strings"
	"unicode"
)

func normalizeSingleLine(raw, field string, maxLength int) (string, error) {
	value := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(raw)
	value = strings.Join(strings.Fields(value), " ")
	if err := checkText(value, field, maxLength); err != nil {
		return "", err
	}
	return value, nil
}

func normalizeText(raw, field string, maxLength int) (string, error) {
	value := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(raw)
	value = strings.TrimSpace(value)
	if err := checkText(value, field, maxLength); err != nil {
		return "", err
	}
	return value, nil
}

func checkText(value, field string, maxLength int) error {
	if len([]rune(value)) > maxLength {
		return &FieldError{Field: field, Code: "max"}
	}
	for _, current := range value {
		if current == '\n' || current == '\t' {
			continue
		}
		if unicode.IsControl(current) {
			return &FieldError{Field: field, Code: "invalid"}
		}
	}
	return nil
}

func normalizeLinkURL(raw, field string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if err := checkText(value, field, MaxLinkURLLength); err != nil {
		return "", err
	}
	if strings.Contains(value, `\`) {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	if strings.HasPrefix(value, "/") {
		if strings.HasPrefix(value, "//") {
			return "", &FieldError{Field: field, Code: "invalid"}
		}
		return value, nil
	}
	return normalizeAbsoluteURL(value, field)
}

func normalizeCanonicalURL(raw, field string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if err := checkText(value, field, MaxCanonicalURLLength); err != nil {
		return "", err
	}
	if strings.Contains(value, `\`) {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	return normalizeAbsoluteURL(value, field)
}

func normalizeAbsoluteURL(value, field string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	return value, nil
}

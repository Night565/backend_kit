package domain

import "strings"

const maxEmailLength = 254

type Email string

func NewEmail(raw string) (Email, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return "", ErrEmailRequired
	}
	if len(normalized) > maxEmailLength {
		return "", ErrEmailTooLong
	}
	if strings.Count(normalized, "@") != 1 {
		return "", ErrEmailInvalid
	}
	at := strings.Index(normalized, "@")
	if at == 0 || at == len(normalized)-1 {
		return "", ErrEmailInvalid
	}
	if strings.ContainsAny(normalized, " \t\r\n") {
		return "", ErrEmailInvalid
	}
	return Email(normalized), nil
}

func (e Email) String() string {
	return string(e)
}

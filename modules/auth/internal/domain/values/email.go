package values

import "strings"

const maxEmailLength = 254

type Email struct {
	value string
}

func NewEmail(raw string) (Email, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return Email{}, ErrEmailRequired
	}
	if len(normalized) > maxEmailLength {
		return Email{}, ErrEmailTooLong
	}
	if strings.Count(normalized, "@") != 1 {
		return Email{}, ErrEmailInvalid
	}

	at := strings.Index(normalized, "@")
	if at == 0 || at == len(normalized)-1 {
		return Email{}, ErrEmailInvalid
	}
	if strings.ContainsAny(normalized, " \t\r\n") || hasControlChar(normalized) {
		return Email{}, ErrEmailInvalid
	}

	return Email{value: normalized}, nil
}

func hasControlChar(value string) bool {
	for _, char := range value {
		if char < 0x20 || (char >= 0x7f && char <= 0x9f) {
			return true
		}
	}
	return false
}

func (e Email) String() string {
	return e.value
}

func (e Email) IsZero() bool {
	return e.value == ""
}

func (e Email) Equal(other Email) bool {
	return e.value == other.value
}

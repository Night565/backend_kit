package domain

import (
	"fmt"
	"net/mail"
	"strings"
)

const (
	MaxAddressLength     = 254
	MaxAddressNameLength = 200
)

type Address struct {
	Email string
	Name  string
}

func ParseAddress(raw string) (Address, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return Address{}, fmt.Errorf("address is required")
	}
	if len(value) > MaxAddressLength*2 {
		return Address{}, fmt.Errorf("address is too long")
	}
	if strings.ContainsAny(value, "\r\n") {
		return Address{}, fmt.Errorf("address contains a line break")
	}

	parsed, err := mail.ParseAddress(value)
	if err != nil {
		return Address{}, fmt.Errorf("address is invalid")
	}
	if parsed.Address == "" || len(parsed.Address) > MaxAddressLength {
		return Address{}, fmt.Errorf("address is invalid")
	}
	if strings.ContainsAny(parsed.Name, "\r\n") {
		return Address{}, fmt.Errorf("address name contains a line break")
	}
	if len(parsed.Name) > MaxAddressNameLength {
		return Address{}, fmt.Errorf("address name is too long")
	}
	return Address{Email: parsed.Address, Name: parsed.Name}, nil
}

func (a Address) String() string {
	return (&mail.Address{Name: a.Name, Address: a.Email}).String()
}

func (a Address) Key() string {
	return strings.ToLower(strings.TrimSpace(a.Email))
}

func (a Address) Valid() bool {
	if a.Email == "" || len(a.Email) > MaxAddressLength || len(a.Name) > MaxAddressNameLength {
		return false
	}
	if strings.ContainsAny(a.Email, "\r\n") || strings.ContainsAny(a.Name, "\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(a.Email)
	return err == nil && parsed.Address == a.Email
}

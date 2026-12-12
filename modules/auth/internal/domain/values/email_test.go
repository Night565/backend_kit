package values

import (
	stderrors "errors"
	"strings"
	"testing"
)

func TestNewEmailNormalizes(t *testing.T) {
	email, err := NewEmail("  User@Example.COM  ")
	if err != nil {
		t.Fatalf("NewEmail() error = %v", err)
	}
	if got, want := email.String(), "user@example.com"; got != want {
		t.Fatalf("email = %q, want %q", got, want)
	}
	if email.IsZero() {
		t.Fatal("valid email must not be zero")
	}
}

func TestEmailEqual(t *testing.T) {
	first, err := NewEmail("User@Example.com")
	if err != nil {
		t.Fatalf("NewEmail() error = %v", err)
	}
	second, err := NewEmail("user@example.com")
	if err != nil {
		t.Fatalf("NewEmail() error = %v", err)
	}
	if !first.Equal(second) {
		t.Fatal("normalized emails must be equal")
	}
	if first == (Email{}) {
		t.Fatal("valid email must not be zero")
	}
}

func TestNewEmailRejectsInvalid(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want error
	}{
		{name: "empty", raw: "   ", want: ErrEmailRequired},
		{name: "too long", raw: strings.Repeat("a", 251) + "@b.c", want: ErrEmailTooLong},
		{name: "without at", raw: "userexample.com", want: ErrEmailInvalid},
		{name: "two at", raw: "user@@example.com", want: ErrEmailInvalid},
		{name: "empty local", raw: "@example.com", want: ErrEmailInvalid},
		{name: "empty domain", raw: "user@", want: ErrEmailInvalid},
		{name: "spaces", raw: "us er@example.com", want: ErrEmailInvalid},
		{name: "nul", raw: "user\x00@example.com", want: ErrEmailInvalid},
		{name: "control", raw: "user\x1f@example.com", want: ErrEmailInvalid},
		{name: "c1 control", raw: "user\u0085@example.com", want: ErrEmailInvalid},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewEmail(test.raw)
			if !stderrors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func FuzzNewEmail(f *testing.F) {
	f.Add("user@example.com")
	f.Add(" User@Example.COM ")
	f.Add("")
	f.Add("user@@example.com")

	f.Fuzz(func(t *testing.T, raw string) {
		email, err := NewEmail(raw)
		if err != nil {
			return
		}

		normalized := email.String()
		if normalized != strings.ToLower(strings.TrimSpace(normalized)) {
			t.Fatalf("email is not normalized: %q", normalized)
		}

		again, err := NewEmail(normalized)
		if err != nil || !again.Equal(email) {
			t.Fatalf("normalization is not idempotent: %q -> %q, %v", email, again, err)
		}
	})
}

package application

import (
	stderrors "errors"
	"strings"
	"unicode/utf8"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
)

func parseEmail(raw string) (values.Email, error) {
	email, err := values.NewEmail(raw)
	if err == nil {
		return email, nil
	}

	code := "email"
	switch {
	case stderrors.Is(err, values.ErrEmailRequired):
		code = "required"
	case stderrors.Is(err, values.ErrEmailTooLong):
		code = "max"
	}
	return values.Email{}, apperrors.Validation(apperrors.Detail{Field: "email", Code: code})
}

func parseRole(raw domain.Role) (domain.Role, error) {
	role, err := domain.ParseRole(raw.String())
	if err != nil {
		return "", apperrors.Validation(apperrors.Detail{Field: "role", Code: "oneof"})
	}
	return role, nil
}

func validatePassword(password, field string) error {
	switch {
	case password == "":
		return apperrors.Validation(apperrors.Detail{Field: field, Code: "required"})
	case strings.ContainsRune(password, '\x00'):
		return apperrors.Validation(apperrors.Detail{Field: field, Code: "invalid"})
	case utf8.RuneCountInString(password) < MinPasswordRunes:
		return apperrors.Validation(apperrors.Detail{Field: field, Code: "min"})
	case len(password) > MaxPasswordBytes:
		return apperrors.Validation(apperrors.Detail{Field: field, Code: "max"})
	default:
		return nil
	}
}

func invalidCredentials() error {
	return apperrors.Unauthorized("Invalid email or password")
}

func authenticationRequired() error {
	return apperrors.Unauthorized("Authentication required")
}

func internalError(err error) error {
	return apperrors.Internal(err)
}

func notFoundSession() error {
	return apperrors.NotFound("Session not found")
}

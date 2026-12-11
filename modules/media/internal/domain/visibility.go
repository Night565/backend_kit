package domain

import "strings"

type Visibility string

const (
	VisibilityPublic  Visibility = "public"
	VisibilityPrivate Visibility = "private"
)

func ParseVisibility(raw string) (Visibility, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return VisibilityPrivate, nil
	}
	switch Visibility(value) {
	case VisibilityPublic, VisibilityPrivate:
		return Visibility(value), nil
	default:
		return "", ErrVisibility
	}
}

func (v Visibility) String() string {
	return string(v)
}

func (v Visibility) Public() bool {
	return v == VisibilityPublic
}

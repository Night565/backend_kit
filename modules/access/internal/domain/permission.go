package domain

import (
	stderrors "errors"
	"regexp"
	"slices"
	"strings"
)

const (
	MaxPermissionLength = 128
	MaxPermissions      = 200
)

var (
	ErrPermissionRequired  = stderrors.New("permission is required")
	ErrPermissionInvalid   = stderrors.New("permission is invalid")
	ErrPermissionTooLong   = stderrors.New("permission is too long")
	ErrPermissionTooMany   = stderrors.New("too many permissions")
	ErrPermissionDuplicate = stderrors.New("duplicate permission")
)

var permissionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

type Permission string

func NewPermission(raw string) (Permission, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", ErrPermissionRequired
	}
	if len(value) > MaxPermissionLength {
		return "", ErrPermissionTooLong
	}
	if !permissionPattern.MatchString(value) {
		return "", ErrPermissionInvalid
	}
	return Permission(value), nil
}

func (p Permission) String() string {
	return string(p)
}

func (p Permission) Valid() bool {
	return permissionPattern.MatchString(string(p)) && len(p) <= MaxPermissionLength
}

func ParsePermissions(raw []string) ([]Permission, error) {
	if len(raw) > MaxPermissions {
		return nil, ErrPermissionTooMany
	}

	permissions := make([]Permission, 0, len(raw))
	seen := make(map[Permission]struct{}, len(raw))
	for _, value := range raw {
		permission, err := NewPermission(value)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[permission]; ok {
			return nil, ErrPermissionDuplicate
		}
		seen[permission] = struct{}{}
		permissions = append(permissions, permission)
	}

	slices.Sort(permissions)
	return permissions, nil
}

func PermissionStrings(permissions []Permission) []string {
	values := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		values = append(values, permission.String())
	}
	return values
}

package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type MatchType string

const (
	MatchTypeExact  MatchType = "exact"
	MatchTypePrefix MatchType = "prefix"
)

func ParseMatchType(raw string) (MatchType, error) {
	value := MatchType(strings.ToLower(strings.TrimSpace(raw)))
	switch value {
	case "", MatchTypeExact:
		return MatchTypeExact, nil
	case MatchTypePrefix:
		return MatchTypePrefix, nil
	default:
		return "", &FieldError{Field: "match_type", Code: "oneof"}
	}
}

func (m MatchType) Valid() bool {
	return m == MatchTypeExact || m == MatchTypePrefix
}

func (m MatchType) String() string {
	return string(m)
}

type Redirect struct {
	ID         uuid.UUID
	FromPath   string
	ToPath     string
	MatchType  MatchType
	StatusCode int
	Enabled    bool
	Version    int64
	CreatedBy  *uuid.UUID
	UpdatedBy  *uuid.UUID
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type RedirectDraft struct {
	FromPath   string
	ToPath     string
	MatchType  MatchType
	StatusCode int
	Enabled    bool
}

func NormalizeRedirect(draft RedirectDraft) (RedirectDraft, error) {
	matchType := draft.MatchType
	if matchType == "" {
		matchType = MatchTypeExact
	}
	if !matchType.Valid() {
		return RedirectDraft{}, &FieldError{Field: "match_type", Code: "oneof"}
	}

	fromPath, err := NormalizePath(draft.FromPath, "from_path")
	if err != nil {
		return RedirectDraft{}, err
	}
	if matchType == MatchTypePrefix && fromPath != "/" && !strings.HasSuffix(fromPath, "/") {
		return RedirectDraft{}, &FieldError{Field: "from_path", Code: "invalid"}
	}

	toPath, err := NormalizeTarget(draft.ToPath, matchType)
	if err != nil {
		return RedirectDraft{}, err
	}
	if relativeTargetPath(toPath) == fromPath {
		return RedirectDraft{}, &FieldError{Field: "to_path", Code: "invalid"}
	}

	statusCode := draft.StatusCode
	if statusCode == 0 {
		statusCode = 301
	}
	if !validStatusCode(statusCode) {
		return RedirectDraft{}, &FieldError{Field: "status_code", Code: "oneof"}
	}

	return RedirectDraft{
		FromPath:   fromPath,
		ToPath:     toPath,
		MatchType:  matchType,
		StatusCode: statusCode,
		Enabled:    draft.Enabled,
	}, nil
}

func (r Redirect) Location(requestPath string) string {
	if r.MatchType != MatchTypePrefix {
		return r.ToPath
	}

	prefix := strings.TrimSuffix(r.FromPath, "/")
	if !strings.HasPrefix(requestPath, r.FromPath) && !strings.HasPrefix(requestPath, prefix) {
		return r.ToPath
	}
	remainder := strings.TrimPrefix(requestPath, prefix)
	return joinLocation(r.ToPath, remainder)
}

func (r Redirect) Permanent() bool {
	return r.StatusCode == 301 || r.StatusCode == 308
}

func validStatusCode(code int) bool {
	switch code {
	case 301, 302, 307, 308:
		return true
	default:
		return false
	}
}

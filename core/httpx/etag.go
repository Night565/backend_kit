package httpx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

const (
	ETagHeader        = "ETag"
	IfMatchHeader     = "If-Match"
	IfNoneMatchHeader = "If-None-Match"
)

type etagValue struct {
	tag  string
	weak bool
}

func ETagFromBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func ETagFromString(value string) string {
	return ETagFromBytes([]byte(value))
}

func ETagFromVersion(version string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("httpx: etag version is empty")
	}
	etag := `"` + version + `"`
	if !validETag(etag) {
		return "", fmt.Errorf("httpx: invalid etag version")
	}
	return etag, nil
}

func SetETag(w http.ResponseWriter, etag string) {
	if etag != "" {
		w.Header().Set(ETagHeader, etag)
	}
}

func NotModified(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotModified)
}

func CheckIfMatch(r *http.Request, current string) error {
	values := r.Header.Values(IfMatchHeader)
	if len(values) == 0 {
		return nil
	}

	tags, wildcard, err := parseETagValues(values)
	if err != nil {
		return apperrors.InvalidRequest("If-Match header is invalid").WithCause(err)
	}
	if wildcard {
		if current == "" {
			return apperrors.PreconditionFailed("")
		}
		return nil
	}
	if current == "" {
		return apperrors.PreconditionFailed("")
	}

	currentTag, currentWeak, ok := parseSingleETag(current)
	if !ok || currentWeak {
		return apperrors.PreconditionFailed("")
	}
	for _, tag := range tags {
		if tag.weak {
			continue
		}
		if tag.tag == currentTag {
			return nil
		}
	}
	return apperrors.PreconditionFailed("")
}

func CheckIfNoneMatch(r *http.Request, current string) (bool, error) {
	values := r.Header.Values(IfNoneMatchHeader)
	if len(values) == 0 {
		return false, nil
	}

	tags, wildcard, err := parseETagValues(values)
	if err != nil {
		return false, apperrors.InvalidRequest("If-None-Match header is invalid").WithCause(err)
	}
	if current == "" {
		return false, nil
	}
	if wildcard {
		return true, nil
	}

	currentTag, _, ok := parseSingleETag(current)
	if !ok {
		return false, nil
	}
	for _, tag := range tags {
		if tag.tag == currentTag {
			return true, nil
		}
	}
	return false, nil
}

func parseETagValues(values []string) ([]etagValue, bool, error) {
	tags := make([]etagValue, 0, len(values))
	wildcard := false

	for _, value := range values {
		parts, err := splitETagList(value)
		if err != nil {
			return nil, false, err
		}
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if part == "*" {
				wildcard = true
				continue
			}

			weak := false
			if strings.HasPrefix(part, "W/") {
				weak = true
				part = strings.TrimSpace(part[2:])
			}
			if !validETag(part) {
				return nil, false, fmt.Errorf("invalid etag %q", part)
			}
			tags = append(tags, etagValue{tag: part, weak: weak})
		}
	}

	if len(tags) == 0 && !wildcard {
		return nil, false, fmt.Errorf("empty etag list")
	}
	return tags, wildcard, nil
}

func splitETagList(value string) ([]string, error) {
	var (
		parts   []string
		current strings.Builder
		inQuote bool
	)
	for i := 0; i < len(value); i++ {
		char := value[i]
		switch {
		case char == '"':
			inQuote = !inQuote
			current.WriteByte(char)
		case char == ',' && !inQuote:
			parts = append(parts, current.String())
			current.Reset()
		default:
			current.WriteByte(char)
		}
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated etag")
	}
	parts = append(parts, current.String())
	return parts, nil
}

func parseSingleETag(value string) (string, bool, bool) {
	value = strings.TrimSpace(value)
	weak := false
	if strings.HasPrefix(value, "W/") {
		weak = true
		value = strings.TrimSpace(value[2:])
	}
	if !validETag(value) {
		return "", false, false
	}
	return value, weak, true
}

func validETag(value string) bool {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return false
	}
	for i := 1; i < len(value)-1; i++ {
		c := value[i]
		if c == '"' || c < 0x21 || c == 0x7f {
			return false
		}
	}
	return true
}

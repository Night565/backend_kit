package domain

import (
	"net/url"
	"strings"
	"unicode"
)

func NormalizePath(raw, field string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &FieldError{Field: field, Code: "required"}
	}
	if len([]rune(value)) > MaxPathLength {
		return "", &FieldError{Field: field, Code: "max"}
	}
	if err := checkPathBytes(value, field); err != nil {
		return "", err
	}

	lower := strings.ToLower(value)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%2e") ||
		strings.Contains(lower, "%00") || strings.Contains(lower, "%0d") || strings.Contains(lower, "%0a") {
		return "", &FieldError{Field: field, Code: "invalid"}
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", &FieldError{Field: field, Code: "invalid"}
	}

	path := parsed.Path
	if path == "" || path[0] != '/' || strings.HasPrefix(path, "//") {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	if strings.Contains(path, "//") || hasDotSegments(path) {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	return path, nil
}

func NormalizeTarget(raw string, matchType MatchType) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &FieldError{Field: "to_path", Code: "required"}
	}
	if len([]rune(value)) > MaxPathLength {
		return "", &FieldError{Field: "to_path", Code: "max"}
	}
	if err := checkPathBytes(value, "to_path"); err != nil {
		return "", err
	}

	lower := strings.ToLower(value)
	if strings.Contains(lower, "%0d") || strings.Contains(lower, "%0a") || strings.Contains(lower, "%00") {
		return "", &FieldError{Field: "to_path", Code: "invalid"}
	}

	parsed, err := url.Parse(value)
	if err != nil {
		return "", &FieldError{Field: "to_path", Code: "invalid"}
	}
	if parsed.Scheme == "" {
		if parsed.Host != "" || parsed.User != nil {
			return "", &FieldError{Field: "to_path", Code: "invalid"}
		}
		if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
			return "", &FieldError{Field: "to_path", Code: "invalid"}
		}
		path := parsed.Path
		if path == "" || path[0] != '/' || strings.Contains(path, "//") || hasDotSegments(path) {
			return "", &FieldError{Field: "to_path", Code: "invalid"}
		}
		if matchType == MatchTypePrefix && (parsed.RawQuery != "" || parsed.Fragment != "") {
			return "", &FieldError{Field: "to_path", Code: "invalid"}
		}
		return value, nil
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", &FieldError{Field: "to_path", Code: "invalid"}
	}
	if parsed.Host == "" || parsed.User != nil {
		return "", &FieldError{Field: "to_path", Code: "invalid"}
	}
	if matchType == MatchTypePrefix && (parsed.RawQuery != "" || parsed.Fragment != "") {
		return "", &FieldError{Field: "to_path", Code: "invalid"}
	}
	return value, nil
}

func MatchCandidates(path string) []string {
	if path == "" || path[0] != '/' {
		return nil
	}

	candidates := make([]string, 0, strings.Count(path, "/")+1)
	seen := make(map[string]struct{}, cap(candidates))
	add := func(value string) {
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		candidates = append(candidates, value)
	}

	add(path)
	if path != "/" {
		for i := 1; i < len(path); i++ {
			if path[i] == '/' {
				add(path[:i+1])
			}
		}
		add("/")
	}
	return candidates
}

func joinLocation(target, remainder string) string {
	if remainder == "" {
		return target
	}

	parsed, err := url.Parse(target)
	if err == nil && parsed.Scheme != "" {
		parsed.Path = joinPath(parsed.Path, remainder)
		parsed.RawPath = ""
		return parsed.String()
	}
	return joinPath(target, remainder)
}

func joinPath(base, remainder string) string {
	if base == "" {
		return remainder
	}
	if base == "/" {
		return remainder
	}
	return strings.TrimSuffix(base, "/") + remainder
}

func relativeTargetPath(value string) string {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" {
		return ""
	}
	if parsed.Path == "" {
		return "/"
	}
	return parsed.Path
}

func hasDotSegments(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

func checkPathBytes(value, field string) error {
	if strings.Contains(value, `\`) {
		return &FieldError{Field: field, Code: "invalid"}
	}
	for _, current := range value {
		if unicode.IsControl(current) {
			return &FieldError{Field: field, Code: "invalid"}
		}
	}
	return nil
}

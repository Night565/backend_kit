package domain

import (
	"encoding/json"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var telPattern = regexp.MustCompile(`^[0-9+()\-\s]{3,32}$`)

type Submission struct {
	ID          uuid.UUID
	FormID      uuid.UUID
	FormSlug    string
	FormTitle   string
	FormVersion int64
	Schema      []Field
	Data        map[string]any
	Status      SubmissionStatus
	SourceURL   string
	UserAgent   string
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}

func (s Submission) Spam() bool {
	return s.Status == SubmissionStatusSpam
}

func HoneypotFilled(form Form, data map[string]any) bool {
	key := form.Settings.HoneypotField
	if key == "" {
		return false
	}
	value, ok := data[key]
	if !ok {
		return false
	}
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(typed) != ""
	case bool:
		return typed
	case float64:
		return typed != 0
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case []any:
		return len(typed) > 0
	case []string:
		return len(typed) > 0
	default:
		return true
	}
}

func NormalizeSubmissionData(form Form, input map[string]any) (map[string]any, error) {
	byKey := make(map[string]Field, len(form.Fields))
	for _, field := range form.Fields {
		byKey[field.Key] = field
	}

	for key := range input {
		if key == form.Settings.HoneypotField {
			continue
		}
		if _, ok := byKey[key]; !ok {
			return nil, &FieldError{Field: "data." + key, Code: "unknown"}
		}
	}

	normalized := make(map[string]any, len(form.Fields))
	for _, field := range form.Fields {
		value, ok := input[field.Key]
		if !ok {
			if field.Required {
				return nil, &FieldError{Field: "data." + field.Key, Code: "required"}
			}
			continue
		}
		result, present, err := normalizeValue(field, value)
		if err != nil {
			return nil, err
		}
		if present {
			normalized[field.Key] = result
		}
	}
	return normalized, nil
}

func normalizeValue(field Field, value any) (any, bool, error) {
	fieldPath := "data." + field.Key
	switch field.Type {
	case FieldTypeText, FieldTypeEmail, FieldTypeTel, FieldTypeURL, FieldTypeTextarea:
		return normalizeTextValue(field, value, fieldPath)
	case FieldTypeSelect, FieldTypeRadio:
		text, ok := value.(string)
		if !ok {
			return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
		}
		text = strings.TrimSpace(text)
		if text == "" {
			if field.Required {
				return nil, false, &FieldError{Field: fieldPath, Code: "required"}
			}
			return nil, false, nil
		}
		if !optionExists(field.Options, text) {
			return nil, false, &FieldError{Field: fieldPath, Code: "oneof"}
		}
		return text, true, nil
	case FieldTypeCheckbox:
		checked, ok := value.(bool)
		if !ok {
			return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
		}
		if field.Required && !checked {
			return nil, false, &FieldError{Field: fieldPath, Code: "required"}
		}
		return checked, true, nil
	case FieldTypeCheckboxGroup:
		items, ok := value.([]any)
		if !ok {
			return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
		}
		selected := make([]string, 0, len(items))
		seen := make(map[string]bool, len(items))
		for _, item := range items {
			text, ok := item.(string)
			if !ok {
				return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
			}
			text = strings.TrimSpace(text)
			if !optionExists(field.Options, text) {
				return nil, false, &FieldError{Field: fieldPath, Code: "oneof"}
			}
			if seen[text] {
				return nil, false, &FieldError{Field: fieldPath, Code: "duplicate"}
			}
			seen[text] = true
			selected = append(selected, text)
		}
		if len(selected) == 0 {
			if field.Required {
				return nil, false, &FieldError{Field: fieldPath, Code: "required"}
			}
			return nil, false, nil
		}
		return selected, true, nil
	case FieldTypeNumber:
		number, ok := toFloat(value)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
		}
		if field.Min != nil && number < *field.Min {
			return nil, false, &FieldError{Field: fieldPath, Code: "min"}
		}
		if field.Max != nil && number > *field.Max {
			return nil, false, &FieldError{Field: fieldPath, Code: "max"}
		}
		return number, true, nil
	case FieldTypeDate:
		text, ok := value.(string)
		if !ok {
			return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
		}
		text = strings.TrimSpace(text)
		if text == "" {
			if field.Required {
				return nil, false, &FieldError{Field: fieldPath, Code: "required"}
			}
			return nil, false, nil
		}
		parsed, err := time.Parse("2006-01-02", text)
		if err != nil {
			return nil, false, &FieldError{Field: fieldPath, Code: "date"}
		}
		return parsed.Format("2006-01-02"), true, nil
	default:
		return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
	}
}

func normalizeTextValue(field Field, value any, fieldPath string) (any, bool, error) {
	text, ok := value.(string)
	if !ok {
		return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
	}
	if field.Type == FieldTypeTextarea {
		text = strings.TrimSpace(text)
	} else {
		text = strings.TrimSpace(text)
		if strings.ContainsAny(text, "\r\n") {
			return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
		}
	}
	if text == "" {
		if field.Required {
			return nil, false, &FieldError{Field: fieldPath, Code: "required"}
		}
		return nil, false, nil
	}
	if hasControl(text) {
		return nil, false, &FieldError{Field: fieldPath, Code: "invalid"}
	}

	length := len([]rune(text))
	maxLength := field.MaxLength
	if maxLength <= 0 || maxLength > MaxValueLength {
		maxLength = MaxValueLength
	}
	if length > maxLength {
		return nil, false, &FieldError{Field: fieldPath, Code: "max"}
	}
	if field.MinLength > 0 && length < field.MinLength {
		return nil, false, &FieldError{Field: fieldPath, Code: "min"}
	}

	switch field.Type {
	case FieldTypeEmail:
		address, err := mail.ParseAddress(text)
		if err != nil || address.Address != text {
			return nil, false, &FieldError{Field: fieldPath, Code: "email"}
		}
	case FieldTypeURL:
		parsed, err := url.Parse(text)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
			return nil, false, &FieldError{Field: fieldPath, Code: "url"}
		}
	case FieldTypeTel:
		if !telPattern.MatchString(text) {
			return nil, false, &FieldError{Field: fieldPath, Code: "tel"}
		}
	}
	return text, true, nil
}

func optionExists(options []Option, value string) bool {
	for _, option := range options {
		if option.Value == value {
			return true
		}
	}
	return false
}

func toFloat(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case json.Number:
		number, err := typed.Float64()
		return number, err == nil
	default:
		return 0, false
	}
}

func NormalizeSourceURL(raw string) string {
	return normalizeRequestText(raw, MaxSourceURLLength)
}

func NormalizeUserAgent(raw string) string {
	return normalizeRequestText(raw, MaxUserAgentLength)
}

func normalizeRequestText(raw string, max int) string {
	value := strings.TrimSpace(raw)
	if hasControl(value) {
		return ""
	}
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max])
	}
	return value
}

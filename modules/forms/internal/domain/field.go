package domain

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

const (
	MaxFields            = 50
	MaxOptions           = 100
	MaxFieldKeyLength    = 64
	MaxLabelLength       = 200
	MaxPlaceholderLength = 500
	MaxHelpLength        = 500
	MaxOptionLength      = 200
	MaxValueLength       = 10_000

	MaxTitleLength          = 200
	MaxDescriptionLength    = 2_000
	MaxSuccessMessageLength = 500
	MaxSubmitLabelLength    = 100
	MaxRedirectURLLength    = 2_048
	MaxSourceURLLength      = 2_048
	MaxUserAgentLength      = 512
	MaxDataLength           = 64 << 10
)

var (
	fieldKeyPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	honeypotKeyPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,63}$`)
)

type FieldType string

const (
	FieldTypeText          FieldType = "text"
	FieldTypeEmail         FieldType = "email"
	FieldTypeTel           FieldType = "tel"
	FieldTypeURL           FieldType = "url"
	FieldTypeTextarea      FieldType = "textarea"
	FieldTypeSelect        FieldType = "select"
	FieldTypeRadio         FieldType = "radio"
	FieldTypeCheckbox      FieldType = "checkbox"
	FieldTypeCheckboxGroup FieldType = "checkbox_group"
	FieldTypeNumber        FieldType = "number"
	FieldTypeDate          FieldType = "date"
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Field struct {
	Key         string    `json:"key"`
	Type        FieldType `json:"type"`
	Label       string    `json:"label"`
	Placeholder string    `json:"placeholder,omitempty"`
	Help        string    `json:"help,omitempty"`
	Required    bool      `json:"required"`
	Options     []Option  `json:"options,omitempty"`
	MinLength   int       `json:"min_length,omitempty"`
	MaxLength   int       `json:"max_length,omitempty"`
	Min         *float64  `json:"min,omitempty"`
	Max         *float64  `json:"max,omitempty"`
}

func ParseFieldType(raw string) (FieldType, error) {
	value := FieldType(strings.ToLower(strings.TrimSpace(raw)))
	switch value {
	case FieldTypeText, FieldTypeEmail, FieldTypeTel, FieldTypeURL, FieldTypeTextarea,
		FieldTypeSelect, FieldTypeRadio, FieldTypeCheckbox, FieldTypeCheckboxGroup,
		FieldTypeNumber, FieldTypeDate:
		return value, nil
	default:
		return "", &FieldError{Field: "type", Code: "oneof"}
	}
}

func (t FieldType) TextLike() bool {
	switch t {
	case FieldTypeText, FieldTypeEmail, FieldTypeTel, FieldTypeURL, FieldTypeTextarea:
		return true
	default:
		return false
	}
}

func (t FieldType) HasOptions() bool {
	switch t {
	case FieldTypeSelect, FieldTypeRadio, FieldTypeCheckboxGroup:
		return true
	default:
		return false
	}
}

func NormalizeFields(fields []Field) ([]Field, error) {
	if len(fields) > MaxFields {
		return nil, &FieldError{Field: "fields", Code: "max"}
	}

	normalized := make([]Field, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for index, field := range fields {
		value, err := normalizeField(field, fmt.Sprintf("fields[%d]", index))
		if err != nil {
			return nil, err
		}
		if seen[value.Key] {
			return nil, &FieldError{Field: fmt.Sprintf("fields[%d].key", index), Code: "duplicate"}
		}
		seen[value.Key] = true
		normalized = append(normalized, value)
	}
	return normalized, nil
}

func normalizeField(field Field, prefix string) (Field, error) {
	key := strings.TrimSpace(field.Key)
	if !fieldKeyPattern.MatchString(key) {
		return Field{}, &FieldError{Field: prefix + ".key", Code: "invalid"}
	}
	field.Key = key

	fieldType, err := ParseFieldType(string(field.Type))
	if err != nil {
		return Field{}, &FieldError{Field: prefix + ".type", Code: "oneof"}
	}
	field.Type = fieldType

	label, err := normalizeText(field.Label, MaxLabelLength, prefix+".label")
	if err != nil {
		return Field{}, err
	}
	if label == "" {
		return Field{}, &FieldError{Field: prefix + ".label", Code: "required"}
	}
	field.Label = label

	placeholder, err := normalizeText(field.Placeholder, MaxPlaceholderLength, prefix+".placeholder")
	if err != nil {
		return Field{}, err
	}
	field.Placeholder = placeholder

	help, err := normalizeText(field.Help, MaxHelpLength, prefix+".help")
	if err != nil {
		return Field{}, err
	}
	field.Help = help

	options, err := normalizeOptions(field.Options, fieldType, prefix+".options")
	if err != nil {
		return Field{}, err
	}
	field.Options = options

	if field.MinLength < 0 {
		return Field{}, &FieldError{Field: prefix + ".min_length", Code: "min"}
	}
	if field.MaxLength < 0 {
		return Field{}, &FieldError{Field: prefix + ".max_length", Code: "min"}
	}
	if field.MinLength > MaxValueLength || field.MaxLength > MaxValueLength {
		return Field{}, &FieldError{Field: prefix + ".max_length", Code: "max"}
	}
	if field.MinLength > 0 && field.MaxLength > 0 && field.MinLength > field.MaxLength {
		return Field{}, &FieldError{Field: prefix + ".min_length", Code: "gt"}
	}
	if field.Type != FieldTypeText && field.Type != FieldTypeTextarea &&
		(field.MinLength != 0 || field.MaxLength != 0) {
		return Field{}, &FieldError{Field: prefix + ".min_length", Code: "unexpected"}
	}

	if field.Min != nil || field.Max != nil {
		if field.Type != FieldTypeNumber {
			return Field{}, &FieldError{Field: prefix + ".min", Code: "unexpected"}
		}
		if field.Min != nil && (math.IsNaN(*field.Min) || math.IsInf(*field.Min, 0)) {
			return Field{}, &FieldError{Field: prefix + ".min", Code: "invalid"}
		}
		if field.Max != nil && (math.IsNaN(*field.Max) || math.IsInf(*field.Max, 0)) {
			return Field{}, &FieldError{Field: prefix + ".max", Code: "invalid"}
		}
		if field.Min != nil && field.Max != nil && *field.Min > *field.Max {
			return Field{}, &FieldError{Field: prefix + ".min", Code: "gt"}
		}
	}

	return field, nil
}

func normalizeOptions(options []Option, fieldType FieldType, prefix string) ([]Option, error) {
	if !fieldType.HasOptions() {
		if len(options) != 0 {
			return nil, &FieldError{Field: prefix, Code: "unexpected"}
		}
		return nil, nil
	}
	if len(options) == 0 {
		return nil, &FieldError{Field: prefix, Code: "required"}
	}
	if len(options) > MaxOptions {
		return nil, &FieldError{Field: prefix, Code: "max"}
	}

	normalized := make([]Option, 0, len(options))
	seen := make(map[string]bool, len(options))
	for index, option := range options {
		value, err := normalizeText(option.Value, MaxOptionLength, fmt.Sprintf("%s[%d].value", prefix, index))
		if err != nil {
			return nil, err
		}
		if value == "" {
			return nil, &FieldError{Field: fmt.Sprintf("%s[%d].value", prefix, index), Code: "required"}
		}
		if seen[value] {
			return nil, &FieldError{Field: fmt.Sprintf("%s[%d].value", prefix, index), Code: "duplicate"}
		}
		seen[value] = true

		label, err := normalizeText(option.Label, MaxOptionLength, fmt.Sprintf("%s[%d].label", prefix, index))
		if err != nil {
			return nil, err
		}
		if label == "" {
			return nil, &FieldError{Field: fmt.Sprintf("%s[%d].label", prefix, index), Code: "required"}
		}
		normalized = append(normalized, Option{Value: value, Label: label})
	}
	return normalized, nil
}

func normalizeText(raw string, max int, field string) (string, error) {
	value := strings.TrimSpace(raw)
	if hasControl(value) {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	if len([]rune(value)) > max {
		return "", &FieldError{Field: field, Code: "max"}
	}
	return value, nil
}

func normalizeSingleLine(raw string, max int, field string) (string, error) {
	value, err := normalizeText(raw, max, field)
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(value, "\r\n") {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	return value, nil
}

func hasControl(value string) bool {
	for _, char := range value {
		if char == '\n' || char == '\t' || char == '\r' {
			continue
		}
		if char < 0x20 || char == 0x7f {
			return true
		}
	}
	return false
}

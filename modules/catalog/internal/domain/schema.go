package domain

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
)

const (
	MaxSchemaOptions      = 50
	MaxSchemaOptionValues = 100
	MaxSchemaAttributes   = 100

	MaxOptionKeyLength       = 32
	MaxOptionValueLength     = 64
	MaxAttributeKeyLength    = 64
	MaxSchemaTitleLength     = 100
	MaxSchemaUnitLength      = 32
	MaxAttributeStringLength = 10_000

	DefaultAttributeMaxLength = 1_000
)

var (
	optionKeyPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	optionValuePattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	attributeKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

type OptionValue struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

type OptionDefinition struct {
	Key    string        `json:"key"`
	Title  string        `json:"title"`
	Values []OptionValue `json:"values"`
}

type AttributeType string

const (
	AttributeString  AttributeType = "string"
	AttributeNumber  AttributeType = "number"
	AttributeBoolean AttributeType = "boolean"
	AttributeEnum    AttributeType = "enum"
)

type AttributeDefinition struct {
	Key       string        `json:"key"`
	Title     string        `json:"title"`
	Type      AttributeType `json:"type"`
	Required  bool          `json:"required,omitempty"`
	Values    []string      `json:"values,omitempty"`
	Min       *float64      `json:"min,omitempty"`
	Max       *float64      `json:"max,omitempty"`
	MaxLength int           `json:"max_length,omitempty"`
	Unit      string        `json:"unit,omitempty"`
}

type Schema struct {
	Options    []OptionDefinition    `json:"options"`
	Attributes []AttributeDefinition `json:"attributes"`
}

type schemaFieldError struct {
	Field string
	Code  string
}

func (e *schemaFieldError) Error() string {
	if e == nil {
		return ""
	}
	return e.Field + ": " + e.Code
}

func NormalizeSchema(schema Schema) (Schema, error) {
	if len(schema.Options) > MaxSchemaOptions {
		return Schema{}, &schemaFieldError{Field: "options", Code: "max"}
	}
	if len(schema.Attributes) > MaxSchemaAttributes {
		return Schema{}, &schemaFieldError{Field: "attributes", Code: "max"}
	}

	normalized := Schema{
		Options:    make([]OptionDefinition, 0, len(schema.Options)),
		Attributes: make([]AttributeDefinition, 0, len(schema.Attributes)),
	}

	optionKeys := make(map[string]struct{}, len(schema.Options))
	for index, option := range schema.Options {
		value, err := normalizeSchemaOption(index, option)
		if err != nil {
			return Schema{}, err
		}
		if _, exists := optionKeys[value.Key]; exists {
			return Schema{}, &schemaFieldError{Field: fmt.Sprintf("options.%s.key", value.Key), Code: "duplicate"}
		}
		optionKeys[value.Key] = struct{}{}
		normalized.Options = append(normalized.Options, value)
	}

	attributeKeys := make(map[string]struct{}, len(schema.Attributes))
	for index, attribute := range schema.Attributes {
		value, err := normalizeSchemaAttribute(index, attribute)
		if err != nil {
			return Schema{}, err
		}
		if _, exists := attributeKeys[value.Key]; exists {
			return Schema{}, &schemaFieldError{Field: fmt.Sprintf("attributes.%s.key", value.Key), Code: "duplicate"}
		}
		if _, exists := optionKeys[value.Key]; exists {
			return Schema{}, &schemaFieldError{Field: fmt.Sprintf("attributes.%s.key", value.Key), Code: "conflict"}
		}
		attributeKeys[value.Key] = struct{}{}
		normalized.Attributes = append(normalized.Attributes, value)
	}

	return normalized, nil
}

func normalizeSchemaOption(index int, option OptionDefinition) (OptionDefinition, error) {
	field := fmt.Sprintf("options.%d", index)

	key, err := normalizeOptionKey(option.Key, field+".key")
	if err != nil {
		return OptionDefinition{}, err
	}
	title, err := normalizeSchemaTitle(option.Title, field+".title")
	if err != nil {
		return OptionDefinition{}, err
	}
	if len(option.Values) == 0 {
		return OptionDefinition{}, &schemaFieldError{Field: field + ".values", Code: "required"}
	}
	if len(option.Values) > MaxSchemaOptionValues {
		return OptionDefinition{}, &schemaFieldError{Field: field + ".values", Code: "max"}
	}

	values := make([]OptionValue, 0, len(option.Values))
	seen := make(map[string]struct{}, len(option.Values))
	for valueIndex, value := range option.Values {
		valueField := fmt.Sprintf("%s.values.%d", field, valueIndex)
		normalizedValue, err := normalizeOptionValue(value.Value, valueField+".value")
		if err != nil {
			return OptionDefinition{}, err
		}
		normalizedTitle, err := normalizeSchemaTitle(value.Title, valueField+".title")
		if err != nil {
			return OptionDefinition{}, err
		}
		if _, exists := seen[normalizedValue]; exists {
			return OptionDefinition{}, &schemaFieldError{Field: valueField + ".value", Code: "duplicate"}
		}
		seen[normalizedValue] = struct{}{}
		values = append(values, OptionValue{Value: normalizedValue, Title: normalizedTitle})
	}

	return OptionDefinition{Key: key, Title: title, Values: values}, nil
}

func normalizeSchemaAttribute(index int, attribute AttributeDefinition) (AttributeDefinition, error) {
	field := fmt.Sprintf("attributes.%d", index)

	key, err := normalizeAttributeKey(attribute.Key, field+".key")
	if err != nil {
		return AttributeDefinition{}, err
	}
	title, err := normalizeSchemaTitle(attribute.Title, field+".title")
	if err != nil {
		return AttributeDefinition{}, err
	}

	attributeType := AttributeType(strings.ToLower(strings.TrimSpace(string(attribute.Type))))
	switch attributeType {
	case AttributeString, AttributeNumber, AttributeBoolean, AttributeEnum:
	default:
		return AttributeDefinition{}, &schemaFieldError{Field: field + ".type", Code: "oneof"}
	}

	normalized := AttributeDefinition{
		Key:       key,
		Title:     title,
		Type:      attributeType,
		Required:  attribute.Required,
		Values:    []string{},
		Min:       cloneFloatPointer(attribute.Min),
		Max:       cloneFloatPointer(attribute.Max),
		MaxLength: 0,
		Unit:      "",
	}

	switch attributeType {
	case AttributeString:
		if len(attribute.Values) > 0 {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".values", Code: "invalid"}
		}
		if attribute.Min != nil || attribute.Max != nil {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".min", Code: "invalid"}
		}
		if strings.TrimSpace(attribute.Unit) != "" {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".unit", Code: "invalid"}
		}
		maxLength := attribute.MaxLength
		if maxLength == 0 {
			maxLength = DefaultAttributeMaxLength
		}
		if maxLength < 1 || maxLength > MaxAttributeStringLength {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".max_length", Code: "invalid"}
		}
		normalized.MaxLength = maxLength
	case AttributeNumber:
		if len(attribute.Values) > 0 {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".values", Code: "invalid"}
		}
		if attribute.MaxLength != 0 {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".max_length", Code: "invalid"}
		}
		if !validFloatPointer(normalized.Min) || !validFloatPointer(normalized.Max) {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".min", Code: "invalid"}
		}
		if normalized.Min != nil && normalized.Max != nil && *normalized.Min > *normalized.Max {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".min", Code: "invalid"}
		}
		unit, err := normalizeSchemaUnit(attribute.Unit, field+".unit")
		if err != nil {
			return AttributeDefinition{}, err
		}
		normalized.Unit = unit
	case AttributeBoolean:
		if len(attribute.Values) > 0 {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".values", Code: "invalid"}
		}
		if attribute.Min != nil || attribute.Max != nil {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".min", Code: "invalid"}
		}
		if attribute.MaxLength != 0 {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".max_length", Code: "invalid"}
		}
		if strings.TrimSpace(attribute.Unit) != "" {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".unit", Code: "invalid"}
		}
		normalized.Min = nil
		normalized.Max = nil
	case AttributeEnum:
		if attribute.Min != nil || attribute.Max != nil {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".min", Code: "invalid"}
		}
		if attribute.MaxLength != 0 {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".max_length", Code: "invalid"}
		}
		if strings.TrimSpace(attribute.Unit) != "" {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".unit", Code: "invalid"}
		}
		if len(attribute.Values) == 0 {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".values", Code: "required"}
		}
		if len(attribute.Values) > MaxSchemaOptionValues {
			return AttributeDefinition{}, &schemaFieldError{Field: field + ".values", Code: "max"}
		}
		values := make([]string, 0, len(attribute.Values))
		seen := make(map[string]struct{}, len(attribute.Values))
		for valueIndex, value := range attribute.Values {
			valueField := fmt.Sprintf("%s.values.%d", field, valueIndex)
			normalizedValue, err := normalizeEnumValue(value, valueField)
			if err != nil {
				return AttributeDefinition{}, err
			}
			if _, exists := seen[normalizedValue]; exists {
				return AttributeDefinition{}, &schemaFieldError{Field: valueField, Code: "duplicate"}
			}
			seen[normalizedValue] = struct{}{}
			values = append(values, normalizedValue)
		}
		normalized.Values = values
		normalized.Min = nil
		normalized.Max = nil
	}

	return normalized, nil
}

func normalizeOptionKey(raw, field string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &schemaFieldError{Field: field, Code: "required"}
	}
	if len(value) > MaxOptionKeyLength || !optionKeyPattern.MatchString(value) {
		return "", &schemaFieldError{Field: field, Code: "invalid"}
	}
	return value, nil
}

func normalizeOptionValue(raw, field string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &schemaFieldError{Field: field, Code: "required"}
	}
	if len(value) > MaxOptionValueLength || !optionValuePattern.MatchString(value) {
		return "", &schemaFieldError{Field: field, Code: "invalid"}
	}
	return value, nil
}

func normalizeAttributeKey(raw, field string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &schemaFieldError{Field: field, Code: "required"}
	}
	if len(value) > MaxAttributeKeyLength || !attributeKeyPattern.MatchString(value) {
		return "", &schemaFieldError{Field: field, Code: "invalid"}
	}
	return value, nil
}

func normalizeSchemaTitle(raw, field string) (string, error) {
	value := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(raw)
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return "", &schemaFieldError{Field: field, Code: "required"}
	}
	if len([]rune(value)) > MaxSchemaTitleLength {
		return "", &schemaFieldError{Field: field, Code: "max"}
	}
	for _, current := range value {
		if unicode.IsControl(current) {
			return "", &schemaFieldError{Field: field, Code: "invalid"}
		}
	}
	return value, nil
}

func normalizeSchemaUnit(raw, field string) (string, error) {
	value := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if len([]rune(value)) > MaxSchemaUnitLength {
		return "", &schemaFieldError{Field: field, Code: "max"}
	}
	for _, current := range value {
		if unicode.IsControl(current) {
			return "", &schemaFieldError{Field: field, Code: "invalid"}
		}
	}
	return value, nil
}

func normalizeEnumValue(raw, field string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &schemaFieldError{Field: field, Code: "required"}
	}
	if len([]rune(value)) > MaxSchemaTitleLength {
		return "", &schemaFieldError{Field: field, Code: "max"}
	}
	for _, current := range value {
		if unicode.IsControl(current) {
			return "", &schemaFieldError{Field: field, Code: "invalid"}
		}
	}
	return value, nil
}

func validFloatPointer(value *float64) bool {
	if value == nil {
		return true
	}
	return !math.IsNaN(*value) && !math.IsInf(*value, 0)
}

func cloneFloatPointer(value *float64) *float64 {
	if value == nil {
		return nil
	}
	clone := *value
	return &clone
}

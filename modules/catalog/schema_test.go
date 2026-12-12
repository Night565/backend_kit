package catalog

import (
	"math"
	"testing"
)

func TestNormalizeSchema(t *testing.T) {
	input := Schema{
		Options: []OptionDefinition{
			{
				Key:   " Color ",
				Title: " Цвет ",
				Values: []OptionValue{
					{Value: " Black ", Title: " Чёрный "},
					{Value: " white ", Title: "Белый"},
				},
			},
		},
		Attributes: []AttributeDefinition{
			{Key: " Material ", Title: " Материал ", Type: "STRING", Required: true},
			{Key: "weight", Title: "Вес", Type: AttributeNumber, Min: floatPointer(0), Max: floatPointer(1000), Unit: " г "},
			{Key: "active", Title: "Активен", Type: AttributeBoolean},
			{Key: "season", Title: "Сезон", Type: AttributeEnum, Values: []string{" summer ", "winter"}},
		},
	}

	got, err := normalizeSchema(input)
	if err != nil {
		t.Fatalf("normalizeSchema() error = %v", err)
	}

	if len(got.Options) != 1 {
		t.Fatalf("options = %d, want 1", len(got.Options))
	}
	option := got.Options[0]
	if option.Key != "color" || option.Title != "Цвет" {
		t.Fatalf("option = %+v", option)
	}
	if len(option.Values) != 2 || option.Values[0].Value != "black" || option.Values[0].Title != "Чёрный" {
		t.Fatalf("option values = %+v", option.Values)
	}
	if len(got.Attributes) != 4 {
		t.Fatalf("attributes = %d, want 4", len(got.Attributes))
	}
	material := got.Attributes[0]
	if material.Key != "material" || material.Type != AttributeString || !material.Required {
		t.Fatalf("material = %+v", material)
	}
	if material.MaxLength != DefaultAttributeMaxLength {
		t.Fatalf("material max length = %d, want %d", material.MaxLength, DefaultAttributeMaxLength)
	}
	weight := got.Attributes[1]
	if weight.Type != AttributeNumber || weight.Unit != "г" {
		t.Fatalf("weight = %+v", weight)
	}
	if weight.Min == nil || *weight.Min != 0 || weight.Max == nil || *weight.Max != 1000 {
		t.Fatalf("weight bounds = %+v", weight)
	}
	season := got.Attributes[3]
	if season.Type != AttributeEnum || len(season.Values) != 2 || season.Values[0] != "summer" {
		t.Fatalf("season = %+v", season)
	}
}

func TestNormalizeSchemaRejectsInvalid(t *testing.T) {
	tests := []struct {
		name   string
		schema Schema
	}{
		{
			name:   "too many options",
			schema: Schema{Options: make([]OptionDefinition, MaxSchemaOptions+1)},
		},
		{
			name:   "too many attributes",
			schema: Schema{Attributes: make([]AttributeDefinition, MaxSchemaAttributes+1)},
		},
		{
			name: "invalid option key",
			schema: Schema{Options: []OptionDefinition{{
				Key: "1color", Title: "Цвет", Values: []OptionValue{{Value: "black", Title: "Чёрный"}},
			}}},
		},
		{
			name: "empty option title",
			schema: Schema{Options: []OptionDefinition{{
				Key: "color", Values: []OptionValue{{Value: "black", Title: "Чёрный"}},
			}}},
		},
		{
			name: "empty option values",
			schema: Schema{Options: []OptionDefinition{{
				Key: "color", Title: "Цвет",
			}}},
		},
		{
			name: "too many option values",
			schema: Schema{Options: []OptionDefinition{{
				Key: "color", Title: "Цвет", Values: make([]OptionValue, MaxSchemaOptionValues+1),
			}}},
		},
		{
			name: "duplicate option keys",
			schema: Schema{Options: []OptionDefinition{
				{Key: "color", Title: "Цвет", Values: []OptionValue{{Value: "black", Title: "Чёрный"}}},
				{Key: "color", Title: "Цвет", Values: []OptionValue{{Value: "white", Title: "Белый"}}},
			}},
		},
		{
			name: "duplicate option values",
			schema: Schema{Options: []OptionDefinition{{
				Key: "color", Title: "Цвет", Values: []OptionValue{
					{Value: "black", Title: "Чёрный"},
					{Value: " black ", Title: "Чёрный"},
				},
			}}},
		},
		{
			name: "invalid option value",
			schema: Schema{Options: []OptionDefinition{{
				Key: "color", Title: "Цвет", Values: []OptionValue{{Value: "black/white", Title: "Чёрно-белый"}},
			}}},
		},
		{
			name: "invalid attribute key",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "material!", Title: "Материал", Type: AttributeString,
			}}},
		},
		{
			name: "duplicate attribute keys",
			schema: Schema{Attributes: []AttributeDefinition{
				{Key: "material", Title: "Материал", Type: AttributeString},
				{Key: "material", Title: "Материал", Type: AttributeString},
			}},
		},
		{
			name: "option and attribute conflict",
			schema: Schema{
				Options: []OptionDefinition{{
					Key: "color", Title: "Цвет", Values: []OptionValue{{Value: "black", Title: "Чёрный"}},
				}},
				Attributes: []AttributeDefinition{{Key: "color", Title: "Цвет", Type: AttributeString}},
			},
		},
		{
			name: "invalid attribute type",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "material", Title: "Материал", Type: "date",
			}}},
		},
		{
			name: "string with values",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "material", Title: "Материал", Type: AttributeString, Values: []string{"cotton"},
			}}},
		},
		{
			name: "string max length too large",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "material", Title: "Материал", Type: AttributeString, MaxLength: MaxAttributeStringLength + 1,
			}}},
		},
		{
			name: "number with values",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "weight", Title: "Вес", Type: AttributeNumber, Values: []string{"heavy"},
			}}},
		},
		{
			name: "number min above max",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "weight", Title: "Вес", Type: AttributeNumber, Min: floatPointer(10), Max: floatPointer(1),
			}}},
		},
		{
			name: "number NaN",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "weight", Title: "Вес", Type: AttributeNumber, Min: floatPointer(math.NaN()),
			}}},
		},
		{
			name: "boolean with bounds",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "active", Title: "Активен", Type: AttributeBoolean, Min: floatPointer(0),
			}}},
		},
		{
			name: "enum without values",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "season", Title: "Сезон", Type: AttributeEnum,
			}}},
		},
		{
			name: "enum duplicate values",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "season", Title: "Сезон", Type: AttributeEnum, Values: []string{"summer", " summer "},
			}}},
		},
		{
			name: "unit on boolean",
			schema: Schema{Attributes: []AttributeDefinition{{
				Key: "active", Title: "Активен", Type: AttributeBoolean, Unit: "г",
			}}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeSchema(test.schema); err == nil {
				t.Fatal("expected a schema error")
			}
		})
	}
}

func TestNormalizeSchemaDeepCopy(t *testing.T) {
	min := 1.0
	input := Schema{
		Options: []OptionDefinition{{
			Key: "color", Title: "Цвет", Values: []OptionValue{{Value: "black", Title: "Чёрный"}},
		}},
		Attributes: []AttributeDefinition{{
			Key: "weight", Title: "Вес", Type: AttributeNumber, Min: &min,
		}},
	}

	got, err := normalizeSchema(input)
	if err != nil {
		t.Fatalf("normalizeSchema() error = %v", err)
	}

	input.Options[0].Values[0].Value = "white"
	input.Options[0].Values[0].Title = "Белый"
	min = 99

	if got.Options[0].Values[0].Value != "black" || got.Options[0].Values[0].Title != "Чёрный" {
		t.Fatalf("option value was not copied: %+v", got.Options[0].Values[0])
	}
	if got.Attributes[0].Min == nil || *got.Attributes[0].Min != 1 {
		t.Fatalf("min was not copied: %+v", got.Attributes[0].Min)
	}
}

func TestNormalizeSchemaEmpty(t *testing.T) {
	got, err := normalizeSchema(Schema{})
	if err != nil {
		t.Fatalf("normalizeSchema() error = %v", err)
	}
	if got.Options == nil || got.Attributes == nil {
		t.Fatal("empty slices must not be nil")
	}
	if len(got.Options) != 0 || len(got.Attributes) != 0 {
		t.Fatalf("unexpected schema: %+v", got)
	}
}

func floatPointer(value float64) *float64 {
	return &value
}

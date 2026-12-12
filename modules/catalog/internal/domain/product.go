package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ProductLimits struct {
	MaxVariants        int
	MaxImages          int
	MaxAttributesBytes int
}

func (l ProductLimits) withDefaults() ProductLimits {
	if l.MaxVariants <= 0 {
		l.MaxVariants = DefaultMaxVariants
	}
	if l.MaxImages <= 0 {
		l.MaxImages = DefaultMaxImages
	}
	if l.MaxAttributesBytes <= 0 {
		l.MaxAttributesBytes = DefaultMaxAttributesBytes
	}
	return l
}

type ProductOption struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

type Image struct {
	AssetID  uuid.UUID `json:"asset_id"`
	Alt      string    `json:"alt"`
	Position int       `json:"position"`
}

type CategorySummary struct {
	ID    uuid.UUID
	Slug  string
	Title string
}

type Variant struct {
	ID              uuid.UUID
	ProductID       uuid.UUID
	SKU             string
	Title           string
	OptionValues    map[string]string
	PriceAmount     int64
	CompareAtAmount *int64
	Available       bool
	Position        int
	ArchivedAt      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type VariantDraft struct {
	ID              *uuid.UUID
	SKU             string
	Title           string
	OptionValues    map[string]string
	PriceAmount     int64
	CompareAtAmount *int64
	Available       bool
	Position        int
}

type Product struct {
	ID               uuid.UUID
	Slug             string
	Title            string
	ShortDescription string
	Description      string
	Status           Status
	Currency         string
	Featured         bool
	Attributes       map[string]any
	SEO              SEO
	PriceFromAmount  *int64
	PriceToAmount    *int64
	PublishedAt      *time.Time
	Version          int64
	CreatedBy        *uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
	ArchivedAt       *time.Time
	Options          []ProductOption
	Images           []Image
	Variants         []Variant
	CategoryIDs      []uuid.UUID
	Categories       []CategorySummary
}

type ProductDraft struct {
	Slug             string
	Title            string
	ShortDescription string
	Description      string
	Featured         bool
	Attributes       map[string]any
	SEO              SEO
	CategoryIDs      []uuid.UUID
	Images           []Image
	Options          []ProductOption
	Variants         []VariantDraft
}

func (p *Product) ApplyDraft(draft ProductDraft) {
	p.Slug = draft.Slug
	p.Title = draft.Title
	p.ShortDescription = draft.ShortDescription
	p.Description = draft.Description
	p.Featured = draft.Featured
	p.Attributes = draft.Attributes
	p.SEO = draft.SEO
	p.CategoryIDs = draft.CategoryIDs
	p.Images = draft.Images
	p.Options = draft.Options
}

func (p Product) Draft() ProductDraft {
	categoryIDs := append([]uuid.UUID(nil), p.CategoryIDs...)
	images := make([]Image, 0, len(p.Images))
	images = append(images, p.Images...)
	options := make([]ProductOption, 0, len(p.Options))
	for _, option := range p.Options {
		options = append(options, ProductOption{
			Key:    option.Key,
			Values: append([]string(nil), option.Values...),
		})
	}
	attributes := make(map[string]any, len(p.Attributes))
	for key, value := range p.Attributes {
		attributes[key] = value
	}
	variants := make([]VariantDraft, 0, len(p.Variants))
	for _, variant := range p.Variants {
		if variant.ArchivedAt != nil {
			continue
		}
		id := variant.ID
		optionValues := make(map[string]string, len(variant.OptionValues))
		for key, value := range variant.OptionValues {
			optionValues[key] = value
		}
		variants = append(variants, VariantDraft{
			ID:              &id,
			SKU:             variant.SKU,
			Title:           variant.Title,
			OptionValues:    optionValues,
			PriceAmount:     variant.PriceAmount,
			CompareAtAmount: variant.CompareAtAmount,
			Available:       variant.Available,
			Position:        variant.Position,
		})
	}
	return ProductDraft{
		Slug:             p.Slug,
		Title:            p.Title,
		ShortDescription: p.ShortDescription,
		Description:      p.Description,
		Featured:         p.Featured,
		Attributes:       attributes,
		SEO:              p.SEO,
		CategoryIDs:      categoryIDs,
		Images:           images,
		Options:          options,
		Variants:         variants,
	}
}

func (p Product) ActiveVariants() []Variant {
	variants := make([]Variant, 0, len(p.Variants))
	for _, variant := range p.Variants {
		if variant.ArchivedAt == nil {
			variants = append(variants, variant)
		}
	}
	return variants
}

func (p Product) PriceRange() (*int64, *int64) {
	var from, to *int64
	for _, variant := range p.Variants {
		if variant.ArchivedAt != nil {
			continue
		}
		price := variant.PriceAmount
		if from == nil || price < *from {
			from = &price
		}
		if to == nil || price > *to {
			to = &price
		}
	}
	return from, to
}

func (p Product) Available() bool {
	for _, variant := range p.Variants {
		if variant.ArchivedAt == nil && variant.Available {
			return true
		}
	}
	return false
}

func (p Product) ValidatePublish(schema Schema) error {
	if p.Status == StatusArchived {
		return &FieldError{Field: "status", Code: "invalid"}
	}
	if strings.TrimSpace(p.Slug) == "" {
		return &FieldError{Field: "slug", Code: "required"}
	}
	if strings.TrimSpace(p.Title) == "" {
		return &FieldError{Field: "title", Code: "required"}
	}
	if !validCurrency(p.Currency) {
		return &FieldError{Field: "currency", Code: "invalid"}
	}

	active := p.ActiveVariants()
	if len(active) == 0 {
		return &FieldError{Field: "variants", Code: "required"}
	}
	if err := validateRequiredAttributes(p.Attributes, schema); err != nil {
		return err
	}
	options, err := normalizeProductOptions(p.Options, schema)
	if err != nil {
		return err
	}
	optionSet := optionValueSet(options)
	for index, variant := range active {
		if _, err := normalizeVariantOptionValues(
			variant.OptionValues,
			options,
			optionSet,
			fmt.Sprintf("variants.%d.option_values", index),
		); err != nil {
			return err
		}
	}
	if err := validateVariantCombinations(active); err != nil {
		return err
	}
	if from, to := p.PriceRange(); from == nil || to == nil {
		return &FieldError{Field: "variants", Code: "required"}
	}
	return nil
}

func NormalizeProductDraft(draft ProductDraft, schema Schema, limits ProductLimits) (ProductDraft, error) {
	limits = limits.withDefaults()

	slug, err := NormalizeSlug(draft.Slug)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.Slug = slug

	title, err := normalizeSingleLine(draft.Title, "title", MaxTitleLength)
	if err != nil {
		return ProductDraft{}, err
	}
	if title == "" {
		return ProductDraft{}, &FieldError{Field: "title", Code: "required"}
	}
	draft.Title = title

	shortDescription, err := normalizeText(draft.ShortDescription, "short_description", MaxShortDescriptionLength)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.ShortDescription = shortDescription

	description, err := normalizeText(draft.Description, "description", MaxDescriptionLength)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.Description = description

	seo, err := NormalizeSEO(draft.SEO)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.SEO = seo

	attributes, err := normalizeAttributes(draft.Attributes, schema, limits.MaxAttributesBytes)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.Attributes = attributes

	categoryIDs, err := normalizeCategoryIDs(draft.CategoryIDs)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.CategoryIDs = categoryIDs

	images, err := normalizeImages(draft.Images, limits.MaxImages)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.Images = images

	options, err := normalizeProductOptions(draft.Options, schema)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.Options = options

	variants, err := normalizeVariants(draft.Variants, options, limits.MaxVariants)
	if err != nil {
		return ProductDraft{}, err
	}
	draft.Variants = variants

	return draft, nil
}

func normalizeAttributes(attributes map[string]any, schema Schema, maxBytes int) (map[string]any, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxAttributesBytes
	}
	definitions := make(map[string]AttributeDefinition, len(schema.Attributes))
	for _, definition := range schema.Attributes {
		definitions[definition.Key] = definition
	}

	normalized := make(map[string]any, len(attributes))
	for rawKey, rawValue := range attributes {
		key, err := normalizeAttributeKey(rawKey, "attributes."+rawKey+".key")
		if err != nil {
			return nil, err
		}
		definition, ok := definitions[key]
		if !ok {
			return nil, &FieldError{Field: "attributes." + key, Code: "invalid"}
		}
		if _, exists := normalized[key]; exists {
			return nil, &FieldError{Field: "attributes." + key, Code: "duplicate"}
		}
		value, err := normalizeAttributeValue(definition, rawValue, "attributes."+key)
		if err != nil {
			return nil, err
		}
		normalized[key] = value
	}

	encoded, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxBytes {
		return nil, &FieldError{Field: "attributes", Code: "max"}
	}
	return normalized, nil
}

func normalizeAttributeValue(definition AttributeDefinition, raw any, field string) (any, error) {
	if raw == nil {
		return nil, &FieldError{Field: field, Code: "invalid"}
	}
	switch definition.Type {
	case AttributeString:
		value, ok := raw.(string)
		if !ok {
			return nil, &FieldError{Field: field, Code: "invalid"}
		}
		normalized, err := normalizeText(value, field, definition.MaxLength)
		if err != nil {
			return nil, err
		}
		return normalized, nil
	case AttributeNumber:
		value, ok := toFloat64(raw)
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, &FieldError{Field: field, Code: "invalid"}
		}
		if definition.Min != nil && value < *definition.Min {
			return nil, &FieldError{Field: field, Code: "min"}
		}
		if definition.Max != nil && value > *definition.Max {
			return nil, &FieldError{Field: field, Code: "max"}
		}
		return value, nil
	case AttributeBoolean:
		value, ok := raw.(bool)
		if !ok {
			return nil, &FieldError{Field: field, Code: "invalid"}
		}
		return value, nil
	case AttributeEnum:
		value, ok := raw.(string)
		if !ok {
			return nil, &FieldError{Field: field, Code: "invalid"}
		}
		value = strings.TrimSpace(value)
		for _, allowed := range definition.Values {
			if value == allowed {
				return value, nil
			}
		}
		return nil, &FieldError{Field: field, Code: "oneof"}
	default:
		return nil, &FieldError{Field: field, Code: "invalid"}
	}
}

func validateRequiredAttributes(attributes map[string]any, schema Schema) error {
	for _, definition := range schema.Attributes {
		if !definition.Required {
			continue
		}
		value, ok := attributes[definition.Key]
		if !ok || value == nil {
			return &FieldError{Field: "attributes." + definition.Key, Code: "required"}
		}
		switch definition.Type {
		case AttributeString, AttributeEnum:
			text, ok := value.(string)
			if !ok {
				return &FieldError{Field: "attributes." + definition.Key, Code: "invalid"}
			}
			if strings.TrimSpace(text) == "" {
				return &FieldError{Field: "attributes." + definition.Key, Code: "required"}
			}
		case AttributeNumber:
			if _, ok := toFloat64(value); !ok {
				return &FieldError{Field: "attributes." + definition.Key, Code: "invalid"}
			}
		case AttributeBoolean:
			if _, ok := value.(bool); !ok {
				return &FieldError{Field: "attributes." + definition.Key, Code: "invalid"}
			}
		default:
			return &FieldError{Field: "attributes." + definition.Key, Code: "invalid"}
		}
	}
	return nil
}

func normalizeCategoryIDs(ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) > MaxProductCategories {
		return nil, &FieldError{Field: "category_ids", Code: "max"}
	}
	result := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for index, id := range ids {
		if id == uuid.Nil {
			return nil, &FieldError{Field: fmt.Sprintf("category_ids.%d", index), Code: "invalid"}
		}
		if _, exists := seen[id]; exists {
			return nil, &FieldError{Field: fmt.Sprintf("category_ids.%d", index), Code: "duplicate"}
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}

func normalizeImages(images []Image, maxImages int) ([]Image, error) {
	if maxImages <= 0 {
		maxImages = DefaultMaxImages
	}
	if len(images) > maxImages {
		return nil, &FieldError{Field: "images", Code: "max"}
	}
	result := make([]Image, 0, len(images))
	seen := make(map[uuid.UUID]struct{}, len(images))
	for index, image := range images {
		field := fmt.Sprintf("images.%d", index)
		if image.AssetID == uuid.Nil {
			return nil, &FieldError{Field: field + ".asset_id", Code: "invalid"}
		}
		if _, exists := seen[image.AssetID]; exists {
			return nil, &FieldError{Field: field + ".asset_id", Code: "duplicate"}
		}
		seen[image.AssetID] = struct{}{}
		alt, err := normalizeSingleLine(image.Alt, field+".alt", MaxImageAltLength)
		if err != nil {
			return nil, err
		}
		if image.Position < 0 {
			return nil, &FieldError{Field: field + ".position", Code: "invalid"}
		}
		result = append(result, Image{AssetID: image.AssetID, Alt: alt, Position: image.Position})
	}
	return result, nil
}

func normalizeProductOptions(options []ProductOption, schema Schema) ([]ProductOption, error) {
	if len(options) > MaxProductOptions {
		return nil, &FieldError{Field: "options", Code: "max"}
	}
	definitions := make(map[string]OptionDefinition, len(schema.Options))
	for _, definition := range schema.Options {
		definitions[definition.Key] = definition
	}

	result := make([]ProductOption, 0, len(options))
	seenKeys := make(map[string]struct{}, len(options))
	for index, option := range options {
		field := fmt.Sprintf("options.%d", index)
		key, err := normalizeOptionKey(option.Key, field+".key")
		if err != nil {
			return nil, err
		}
		if _, exists := seenKeys[key]; exists {
			return nil, &FieldError{Field: field + ".key", Code: "duplicate"}
		}
		seenKeys[key] = struct{}{}

		definition, ok := definitions[key]
		if !ok {
			return nil, &FieldError{Field: field + ".key", Code: "invalid"}
		}
		if len(option.Values) == 0 {
			return nil, &FieldError{Field: field + ".values", Code: "required"}
		}
		if len(option.Values) > MaxProductOptionValues {
			return nil, &FieldError{Field: field + ".values", Code: "max"}
		}
		allowed := make(map[string]struct{}, len(definition.Values))
		for _, value := range definition.Values {
			allowed[value.Value] = struct{}{}
		}

		values := make([]string, 0, len(option.Values))
		seenValues := make(map[string]struct{}, len(option.Values))
		for valueIndex, rawValue := range option.Values {
			valueField := fmt.Sprintf("%s.values.%d", field, valueIndex)
			value, err := normalizeOptionValue(rawValue, valueField)
			if err != nil {
				return nil, err
			}
			if _, ok := allowed[value]; !ok {
				return nil, &FieldError{Field: valueField, Code: "invalid"}
			}
			if _, exists := seenValues[value]; exists {
				return nil, &FieldError{Field: valueField, Code: "duplicate"}
			}
			seenValues[value] = struct{}{}
			values = append(values, value)
		}
		result = append(result, ProductOption{Key: key, Values: values})
	}
	return result, nil
}

func normalizeVariants(variants []VariantDraft, options []ProductOption, maxVariants int) ([]VariantDraft, error) {
	if maxVariants <= 0 {
		maxVariants = DefaultMaxVariants
	}
	if len(variants) > maxVariants {
		return nil, &FieldError{Field: "variants", Code: "max"}
	}

	optionSet := optionValueSet(options)
	result := make([]VariantDraft, 0, len(variants))
	seenSKU := make(map[string]struct{}, len(variants))
	seenIDs := make(map[uuid.UUID]struct{}, len(variants))
	seenCombinations := make(map[string]struct{}, len(variants))

	for index, variant := range variants {
		field := fmt.Sprintf("variants.%d", index)

		sku, err := NormalizeSKU(variant.SKU, field+".sku")
		if err != nil {
			return nil, err
		}
		skuKey := strings.ToLower(sku)
		if _, exists := seenSKU[skuKey]; exists {
			return nil, &FieldError{Field: field + ".sku", Code: "duplicate"}
		}
		seenSKU[skuKey] = struct{}{}

		var id *uuid.UUID
		if variant.ID != nil {
			if *variant.ID == uuid.Nil {
				return nil, &FieldError{Field: field + ".id", Code: "invalid"}
			}
			if _, exists := seenIDs[*variant.ID]; exists {
				return nil, &FieldError{Field: field + ".id", Code: "duplicate"}
			}
			seenIDs[*variant.ID] = struct{}{}
			value := *variant.ID
			id = &value
		}

		title, err := normalizeSingleLine(variant.Title, field+".title", MaxVariantTitleLength)
		if err != nil {
			return nil, err
		}

		optionValues, err := normalizeVariantOptionValues(
			variant.OptionValues,
			options,
			optionSet,
			field+".option_values",
		)
		if err != nil {
			return nil, err
		}

		if variant.PriceAmount < 0 || variant.PriceAmount > MaxPriceAmount {
			return nil, &FieldError{Field: field + ".price_amount", Code: "invalid"}
		}
		var compareAt *int64
		if variant.CompareAtAmount != nil {
			if *variant.CompareAtAmount <= variant.PriceAmount || *variant.CompareAtAmount > MaxPriceAmount {
				return nil, &FieldError{Field: field + ".compare_at_amount", Code: "invalid"}
			}
			value := *variant.CompareAtAmount
			compareAt = &value
		}
		if variant.Position < 0 {
			return nil, &FieldError{Field: field + ".position", Code: "invalid"}
		}

		combination := optionValuesKey(optionValues)
		if _, exists := seenCombinations[combination]; exists {
			return nil, &FieldError{Field: field + ".option_values", Code: "duplicate"}
		}
		seenCombinations[combination] = struct{}{}

		result = append(result, VariantDraft{
			ID:              id,
			SKU:             sku,
			Title:           title,
			OptionValues:    optionValues,
			PriceAmount:     variant.PriceAmount,
			CompareAtAmount: compareAt,
			Available:       variant.Available,
			Position:        variant.Position,
		})
	}
	return result, nil
}

func normalizeVariantOptionValues(
	raw map[string]string,
	options []ProductOption,
	optionSet map[string]map[string]struct{},
	field string,
) (map[string]string, error) {
	normalized := make(map[string]string, len(raw))
	if len(options) == 0 {
		if len(raw) > 0 {
			return nil, &FieldError{Field: field, Code: "invalid"}
		}
		return normalized, nil
	}
	if len(raw) != len(options) {
		return nil, &FieldError{Field: field, Code: "required"}
	}

	for rawKey, rawValue := range raw {
		key, err := normalizeOptionKey(rawKey, field+"."+rawKey+".key")
		if err != nil {
			return nil, err
		}
		allowed, ok := optionSet[key]
		if !ok {
			return nil, &FieldError{Field: field + "." + key, Code: "invalid"}
		}
		value, err := normalizeOptionValue(rawValue, field+"."+key+".value")
		if err != nil {
			return nil, err
		}
		if _, ok := allowed[value]; !ok {
			return nil, &FieldError{Field: field + "." + key, Code: "invalid"}
		}
		if _, exists := normalized[key]; exists {
			return nil, &FieldError{Field: field + "." + key, Code: "duplicate"}
		}
		normalized[key] = value
	}

	for key := range optionSet {
		if _, ok := normalized[key]; !ok {
			return nil, &FieldError{Field: field + "." + key, Code: "required"}
		}
	}
	return normalized, nil
}

func optionValueSet(options []ProductOption) map[string]map[string]struct{} {
	set := make(map[string]map[string]struct{}, len(options))
	for _, option := range options {
		values := make(map[string]struct{}, len(option.Values))
		for _, value := range option.Values {
			values[value] = struct{}{}
		}
		set[option.Key] = values
	}
	return set
}

func optionValuesKey(values map[string]string) string {
	encoded, err := json.Marshal(values)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func validateVariantCombinations(variants []Variant) error {
	seen := make(map[string]struct{}, len(variants))
	for index, variant := range variants {
		key := optionValuesKey(variant.OptionValues)
		if _, exists := seen[key]; exists {
			return &FieldError{Field: fmt.Sprintf("variants.%d.option_values", index), Code: "duplicate"}
		}
		seen[key] = struct{}{}
	}
	return nil
}

func ValidateActiveVariants(options []ProductOption, variants []Variant) error {
	active := make([]Variant, 0, len(variants))
	for _, variant := range variants {
		if variant.ArchivedAt == nil {
			active = append(active, variant)
		}
	}
	optionSet := optionValueSet(options)
	for index, variant := range active {
		if _, err := normalizeVariantOptionValues(
			variant.OptionValues,
			options,
			optionSet,
			fmt.Sprintf("variants.%d.option_values", index),
		); err != nil {
			return err
		}
	}
	return validateVariantCombinations(active)
}

func validCurrency(value string) bool {
	if len(value) != 3 {
		return false
	}
	for _, current := range value {
		if current < 'A' || current > 'Z' {
			return false
		}
	}
	return true
}

func toFloat64(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case json.Number:
		value, err := typed.Float64()
		return value, err == nil
	default:
		return 0, false
	}
}

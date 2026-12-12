package httpapi

import (
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type categoryRequest struct {
	Slug         string     `json:"slug" validate:"required"`
	Title        string     `json:"title" validate:"required"`
	Description  string     `json:"description"`
	ParentID     *string    `json:"parent_id"`
	Position     int        `json:"position"`
	Status       string     `json:"status"`
	CoverAssetID *string    `json:"cover_asset_id"`
	SEO          seoRequest `json:"seo"`
}

type productRequest struct {
	Slug                   string                 `json:"slug" validate:"required"`
	Title                  string                 `json:"title" validate:"required"`
	ShortDescription       string                 `json:"short_description"`
	Description            string                 `json:"description"`
	Featured               bool                   `json:"featured"`
	Attributes             map[string]any         `json:"attributes"`
	SEO                    seoRequest             `json:"seo"`
	CategoryIDs            []string               `json:"category_ids"`
	Images                 []imageRequest         `json:"images"`
	Options                []productOptionRequest `json:"options"`
	Variants               []variantRequest       `json:"variants"`
	ArchiveMissingVariants bool                   `json:"archive_missing_variants"`
}

type productOptionRequest struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

type variantRequest struct {
	ID              *string           `json:"id"`
	SKU             string            `json:"sku" validate:"required"`
	Title           string            `json:"title"`
	OptionValues    map[string]string `json:"option_values"`
	PriceAmount     int64             `json:"price_amount"`
	CompareAtAmount *int64            `json:"compare_at_amount"`
	Available       *bool             `json:"available"`
	Position        int               `json:"position"`
}

type imageRequest struct {
	AssetID  string `json:"asset_id"`
	Alt      string `json:"alt"`
	Position int    `json:"position"`
}

type seoRequest struct {
	Title        string  `json:"title"`
	Description  string  `json:"description"`
	CanonicalURL string  `json:"canonical_url"`
	OGAssetID    *string `json:"og_asset_id"`
	NoIndex      bool    `json:"noindex"`
}

type publishRequest struct {
	PublishedAt *string `json:"published_at"`
}

type categoryResponse struct {
	ID           string      `json:"id"`
	Slug         string      `json:"slug"`
	Title        string      `json:"title"`
	Description  string      `json:"description"`
	ParentID     *string     `json:"parent_id"`
	Position     int         `json:"position"`
	Status       string      `json:"status"`
	CoverAssetID *string     `json:"cover_asset_id,omitempty"`
	SEO          seoResponse `json:"seo"`
	Version      int64       `json:"version"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
	ArchivedAt   *time.Time  `json:"archived_at,omitempty"`
}

type categoryRef struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type categoryTreeNode struct {
	ID           string             `json:"id"`
	Slug         string             `json:"slug"`
	Title        string             `json:"title"`
	Description  string             `json:"description"`
	CoverAssetID *string            `json:"cover_asset_id,omitempty"`
	SEO          seoResponse        `json:"seo"`
	Children     []categoryTreeNode `json:"children"`
}

type breadcrumbResponse struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type publicCategoryResponse struct {
	ID           string               `json:"id"`
	Slug         string               `json:"slug"`
	Title        string               `json:"title"`
	Description  string               `json:"description"`
	CoverAssetID *string              `json:"cover_asset_id,omitempty"`
	SEO          seoResponse          `json:"seo"`
	Breadcrumbs  []breadcrumbResponse `json:"breadcrumbs"`
	Children     []categoryTreeNode   `json:"children"`
}

type categoryListResponse struct {
	Categories []categoryResponse `json:"categories"`
}

type categoryTreeResponse struct {
	Categories []categoryTreeNode `json:"categories"`
}

type optionValueResponse struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

type productOptionResponse struct {
	Key    string                `json:"key"`
	Title  string                `json:"title"`
	Values []optionValueResponse `json:"values"`
}

type imageResponse struct {
	AssetID  string `json:"asset_id"`
	Alt      string `json:"alt"`
	Position int    `json:"position"`
}

type variantResponse struct {
	ID              string            `json:"id"`
	SKU             string            `json:"sku"`
	Title           string            `json:"title"`
	OptionValues    map[string]string `json:"option_values"`
	PriceAmount     int64             `json:"price_amount"`
	CompareAtAmount *int64            `json:"compare_at_amount"`
	Available       bool              `json:"available"`
	Position        int               `json:"position"`
	ArchivedAt      *time.Time        `json:"archived_at,omitempty"`
}

type productSummary struct {
	ID               string     `json:"id"`
	Slug             string     `json:"slug"`
	Title            string     `json:"title"`
	ShortDescription string     `json:"short_description"`
	Status           string     `json:"status,omitempty"`
	Version          int64      `json:"version,omitempty"`
	Currency         string     `json:"currency"`
	Featured         bool       `json:"featured"`
	PriceFromAmount  *int64     `json:"price_from_amount"`
	PriceToAmount    *int64     `json:"price_to_amount"`
	Available        bool       `json:"available"`
	CoverAssetID     *string    `json:"cover_asset_id,omitempty"`
	PublishedAt      *time.Time `json:"published_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type productResponse struct {
	productSummary
	Description string                  `json:"description"`
	Attributes  map[string]any          `json:"attributes"`
	SEO         seoResponse             `json:"seo"`
	Options     []productOptionResponse `json:"options"`
	Variants    []variantResponse       `json:"variants"`
	Images      []imageResponse         `json:"images"`
	Categories  []categoryRef           `json:"categories"`
	CreatedBy   *string                 `json:"created_by,omitempty"`
	CreatedAt   *time.Time              `json:"created_at,omitempty"`
	ArchivedAt  *time.Time              `json:"archived_at,omitempty"`
}

type productListResponse struct {
	Products []productSummary `json:"products"`
}

type seoResponse struct {
	Title        string  `json:"title,omitempty"`
	Description  string  `json:"description,omitempty"`
	CanonicalURL string  `json:"canonical_url,omitempty"`
	OGAssetID    *string `json:"og_asset_id,omitempty"`
	NoIndex      bool    `json:"noindex"`
}

func categoryDraftFromRequest(request categoryRequest) (domain.CategoryDraft, error) {
	parentID, err := parseOptionalUUID(request.ParentID, "parent_id")
	if err != nil {
		return domain.CategoryDraft{}, err
	}
	coverAssetID, err := parseOptionalUUID(request.CoverAssetID, "cover_asset_id")
	if err != nil {
		return domain.CategoryDraft{}, err
	}
	seo, err := seoFromRequest(request.SEO)
	if err != nil {
		return domain.CategoryDraft{}, err
	}
	return domain.CategoryDraft{
		Slug:         request.Slug,
		Title:        request.Title,
		Description:  request.Description,
		ParentID:     parentID,
		CoverAssetID: coverAssetID,
		SEO:          seo,
		Position:     request.Position,
		Status:       domain.CategoryStatus(request.Status),
	}, nil
}

func productDraftFromRequest(request productRequest) (domain.ProductDraft, error) {
	seo, err := seoFromRequest(request.SEO)
	if err != nil {
		return domain.ProductDraft{}, err
	}
	categoryIDs, err := parseUUIDList(request.CategoryIDs, "category_ids")
	if err != nil {
		return domain.ProductDraft{}, err
	}
	images, err := imagesFromRequest(request.Images)
	if err != nil {
		return domain.ProductDraft{}, err
	}
	options := optionsFromRequest(request.Options)
	variants, err := variantsFromRequest(request.Variants)
	if err != nil {
		return domain.ProductDraft{}, err
	}
	attributes := request.Attributes
	if attributes == nil {
		attributes = map[string]any{}
	}
	return domain.ProductDraft{
		Slug:             request.Slug,
		Title:            request.Title,
		ShortDescription: request.ShortDescription,
		Description:      request.Description,
		Featured:         request.Featured,
		Attributes:       attributes,
		SEO:              seo,
		CategoryIDs:      categoryIDs,
		Images:           images,
		Options:          options,
		Variants:         variants,
	}, nil
}

func imagesFromRequest(values []imageRequest) ([]domain.Image, error) {
	images := make([]domain.Image, 0, len(values))
	for index, value := range values {
		assetID, err := parseUUIDValue(value.AssetID, "images."+strconv.Itoa(index)+".asset_id")
		if err != nil {
			return nil, err
		}
		images = append(images, domain.Image{
			AssetID:  assetID,
			Alt:      value.Alt,
			Position: value.Position,
		})
	}
	return images, nil
}

func optionsFromRequest(values []productOptionRequest) []domain.ProductOption {
	options := make([]domain.ProductOption, 0, len(values))
	for _, value := range values {
		options = append(options, domain.ProductOption{
			Key:    value.Key,
			Values: value.Values,
		})
	}
	return options
}

func variantsFromRequest(values []variantRequest) ([]domain.VariantDraft, error) {
	variants := make([]domain.VariantDraft, 0, len(values))
	for index, value := range values {
		var id *uuid.UUID
		if value.ID != nil && strings.TrimSpace(*value.ID) != "" {
			parsed, err := uuid.Parse(strings.TrimSpace(*value.ID))
			if err != nil {
				return nil, apperrors.Validation(apperrors.Detail{
					Field: "variants." + strconv.Itoa(index) + ".id",
					Code:  "invalid",
				})
			}
			id = &parsed
		}
		available := true
		if value.Available != nil {
			available = *value.Available
		}
		optionValues := value.OptionValues
		if optionValues == nil {
			optionValues = map[string]string{}
		}
		variants = append(variants, domain.VariantDraft{
			ID:              id,
			SKU:             value.SKU,
			Title:           value.Title,
			OptionValues:    optionValues,
			PriceAmount:     value.PriceAmount,
			CompareAtAmount: value.CompareAtAmount,
			Available:       available,
			Position:        value.Position,
		})
	}
	return variants, nil
}

func seoFromRequest(request seoRequest) (domain.SEO, error) {
	ogAssetID, err := parseOptionalUUID(request.OGAssetID, "seo.og_asset_id")
	if err != nil {
		return domain.SEO{}, err
	}
	return domain.SEO{
		Title:        request.Title,
		Description:  request.Description,
		CanonicalURL: request.CanonicalURL,
		OGAssetID:    ogAssetID,
		NoIndex:      request.NoIndex,
	}, nil
}

func parseUUIDList(values []string, field string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(values))
	for index, value := range values {
		parsed, err := uuid.Parse(strings.TrimSpace(value))
		if err != nil {
			return nil, apperrors.Validation(apperrors.Detail{
				Field: field + "." + strconv.Itoa(index),
				Code:  "invalid",
			})
		}
		ids = append(ids, parsed)
	}
	return ids, nil
}

func parseUUIDValue(raw, field string) (uuid.UUID, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return uuid.Nil, nil
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, apperrors.Validation(apperrors.Detail{Field: field, Code: "invalid"})
	}
	return parsed, nil
}

func parseOptionalUUID(raw *string, field string) (*uuid.UUID, error) {
	if raw == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: field, Code: "invalid"})
	}
	return &parsed, nil
}

func categoryToResponse(category domain.Category) categoryResponse {
	return categoryResponse{
		ID:           category.ID.String(),
		Slug:         category.Slug,
		Title:        category.Title,
		Description:  category.Description,
		ParentID:     uuidStringPointer(category.ParentID),
		Position:     category.Position,
		Status:       category.Status.String(),
		CoverAssetID: uuidStringPointer(category.CoverAssetID),
		SEO:          seoToResponse(category.SEO),
		Version:      category.Version,
		CreatedAt:    category.CreatedAt,
		UpdatedAt:    category.UpdatedAt,
		ArchivedAt:   category.ArchivedAt,
	}
}

func categoryNodeToResponse(node ports.CategoryNode) categoryTreeNode {
	children := make([]categoryTreeNode, 0, len(node.Children))
	for _, child := range node.Children {
		children = append(children, categoryNodeToResponse(child))
	}
	return categoryTreeNode{
		ID:           node.Category.ID.String(),
		Slug:         node.Category.Slug,
		Title:        node.Category.Title,
		Description:  node.Category.Description,
		CoverAssetID: uuidStringPointer(node.Category.CoverAssetID),
		SEO:          seoToResponse(node.Category.SEO),
		Children:     children,
	}
}

func publicCategoryToResponse(category ports.PublicCategory) publicCategoryResponse {
	breadcrumbs := make([]breadcrumbResponse, 0, len(category.Breadcrumbs))
	for _, item := range category.Breadcrumbs {
		breadcrumbs = append(breadcrumbs, breadcrumbResponse{
			ID:    item.ID.String(),
			Slug:  item.Slug,
			Title: item.Title,
		})
	}
	children := make([]categoryTreeNode, 0, len(category.Children))
	for _, child := range category.Children {
		children = append(children, categoryNodeToResponse(child))
	}
	return publicCategoryResponse{
		ID:           category.Category.ID.String(),
		Slug:         category.Category.Slug,
		Title:        category.Category.Title,
		Description:  category.Category.Description,
		CoverAssetID: uuidStringPointer(category.Category.CoverAssetID),
		SEO:          seoToResponse(category.Category.SEO),
		Breadcrumbs:  breadcrumbs,
		Children:     children,
	}
}

func productToSummary(item ports.ProductListItem, admin bool, now time.Time) productSummary {
	summary := productSummary{
		ID:               item.ID.String(),
		Slug:             item.Slug,
		Title:            item.Title,
		ShortDescription: item.ShortDescription,
		Currency:         item.Currency,
		Featured:         item.Featured,
		PriceFromAmount:  item.PriceFromAmount,
		PriceToAmount:    item.PriceToAmount,
		Available:        item.Available,
		CoverAssetID:     uuidStringPointer(item.CoverAssetID),
		PublishedAt:      item.PublishedAt,
		UpdatedAt:        item.UpdatedAt,
	}
	if admin {
		summary.Status = effectiveProductStatus(item.Status, item.PublishedAt, now).String()
		summary.Version = item.Version
	}
	return summary
}

func effectiveProductStatus(status domain.Status, publishedAt *time.Time, now time.Time) domain.EffectiveStatus {
	switch status {
	case domain.StatusArchived:
		return domain.EffectiveStatusArchived
	case domain.StatusPublished:
		if publishedAt != nil && publishedAt.After(now) {
			return domain.EffectiveStatusScheduled
		}
		return domain.EffectiveStatusPublished
	default:
		return domain.EffectiveStatusDraft
	}
}

func productToResponse(product domain.Product, admin bool, schema domain.Schema, now time.Time) productResponse {
	images := imagesToResponse(product.Images)
	response := productResponse{
		productSummary: productSummary{
			ID:               product.ID.String(),
			Slug:             product.Slug,
			Title:            product.Title,
			ShortDescription: product.ShortDescription,
			Currency:         product.Currency,
			Featured:         product.Featured,
			PriceFromAmount:  product.PriceFromAmount,
			PriceToAmount:    product.PriceToAmount,
			Available:        product.Available(),
			CoverAssetID:     firstImageID(product.Images),
			PublishedAt:      product.PublishedAt,
			UpdatedAt:        product.UpdatedAt,
		},
		Description: product.Description,
		Attributes:  product.Attributes,
		SEO:         seoToResponse(product.SEO),
		Options:     productOptionsToResponse(product.Options, schema),
		Variants:    variantsToResponse(product.Variants, admin),
		Images:      images,
		Categories:  categoriesToResponse(product.Categories),
	}
	if response.Attributes == nil {
		response.Attributes = map[string]any{}
	}
	if admin {
		response.Status = product.EffectiveStatus(now).String()
		response.Version = product.Version
		response.CreatedBy = uuidStringPointer(product.CreatedBy)
		createdAt := product.CreatedAt
		response.CreatedAt = &createdAt
		response.ArchivedAt = product.ArchivedAt
	}
	return response
}

func productOptionsToResponse(options []domain.ProductOption, schema domain.Schema) []productOptionResponse {
	definitions := make(map[string]domain.OptionDefinition, len(schema.Options))
	for _, definition := range schema.Options {
		definitions[definition.Key] = definition
	}
	response := make([]productOptionResponse, 0, len(options))
	for _, option := range options {
		definition, ok := definitions[option.Key]
		title := option.Key
		valueTitles := map[string]string{}
		if ok {
			title = definition.Title
			for _, value := range definition.Values {
				valueTitles[value.Value] = value.Title
			}
		}
		values := make([]optionValueResponse, 0, len(option.Values))
		for _, value := range option.Values {
			valueTitle := value
			if title, ok := valueTitles[value]; ok {
				valueTitle = title
			}
			values = append(values, optionValueResponse{Value: value, Title: valueTitle})
		}
		response = append(response, productOptionResponse{Key: option.Key, Title: title, Values: values})
	}
	return response
}

func variantsToResponse(variants []domain.Variant, admin bool) []variantResponse {
	response := make([]variantResponse, 0, len(variants))
	for _, variant := range variants {
		if !admin && variant.ArchivedAt != nil {
			continue
		}
		optionValues := make(map[string]string, len(variant.OptionValues))
		for key, value := range variant.OptionValues {
			optionValues[key] = value
		}
		item := variantResponse{
			ID:              variant.ID.String(),
			SKU:             variant.SKU,
			Title:           variant.Title,
			OptionValues:    optionValues,
			PriceAmount:     variant.PriceAmount,
			CompareAtAmount: variant.CompareAtAmount,
			Available:       variant.Available,
			Position:        variant.Position,
		}
		if admin {
			item.ArchivedAt = variant.ArchivedAt
		}
		response = append(response, item)
	}
	return response
}

func imagesToResponse(images []domain.Image) []imageResponse {
	response := make([]imageResponse, 0, len(images))
	for _, image := range images {
		response = append(response, imageResponse{
			AssetID:  image.AssetID.String(),
			Alt:      image.Alt,
			Position: image.Position,
		})
	}
	return response
}

func categoriesToResponse(categories []domain.CategorySummary) []categoryRef {
	response := make([]categoryRef, 0, len(categories))
	for _, category := range categories {
		response = append(response, categoryRef{
			ID:    category.ID.String(),
			Slug:  category.Slug,
			Title: category.Title,
		})
	}
	return response
}

func firstImageID(images []domain.Image) *string {
	if len(images) == 0 {
		return nil
	}
	value := images[0].AssetID.String()
	return &value
}

func seoToResponse(seo domain.SEO) seoResponse {
	return seoResponse{
		Title:        seo.Title,
		Description:  seo.Description,
		CanonicalURL: seo.CanonicalURL,
		OGAssetID:    uuidStringPointer(seo.OGAssetID),
		NoIndex:      seo.NoIndex,
	}
}

func uuidStringPointer(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	value := id.String()
	return &value
}

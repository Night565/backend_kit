package postgres

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type rowScanner interface {
	Scan(dest ...any) error
}

const (
	categoryColumns = `c.id, c.parent_id, c.slug, c.title, c.description,
		c.cover_asset_id, c.seo, c.position, c.status, c.version,
		c.created_at, c.updated_at, c.archived_at`

	productColumns = `p.id, p.slug, p.title, p.short_description, p.description,
		p.status, p.currency, p.featured, p.attributes, p.options, p.seo,
		p.price_from_amount, p.price_to_amount, p.published_at, p.version,
		p.created_by, p.created_at, p.updated_at, p.archived_at`

	variantColumns = `v.id, v.product_id, v.sku, v.title, v.option_values,
		v.price_amount, v.compare_at_amount, v.available, v.position,
		v.archived_at, v.created_at, v.updated_at`
)

func encodeJSON(value any) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("postgres: encode json: %w", err)
	}
	return encoded, nil
}

func decodeJSON(raw []byte, dst any) error {
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("postgres: decode json: %w", err)
	}
	return nil
}

func scanCategory(scanner rowScanner) (domain.Category, error) {
	var (
		category domain.Category
		status   string
		seoRaw   []byte
	)
	err := scanner.Scan(
		&category.ID,
		&category.ParentID,
		&category.Slug,
		&category.Title,
		&category.Description,
		&category.CoverAssetID,
		&seoRaw,
		&category.Position,
		&status,
		&category.Version,
		&category.CreatedAt,
		&category.UpdatedAt,
		&category.ArchivedAt,
	)
	if err != nil {
		return domain.Category{}, err
	}
	category.Status = domain.CategoryStatus(status)
	if err := decodeJSON(seoRaw, &category.SEO); err != nil {
		return domain.Category{}, err
	}
	return category, nil
}

func scanProduct(scanner rowScanner) (domain.Product, error) {
	var (
		product       domain.Product
		status        string
		attributesRaw []byte
		optionsRaw    []byte
		seoRaw        []byte
	)
	err := scanner.Scan(
		&product.ID,
		&product.Slug,
		&product.Title,
		&product.ShortDescription,
		&product.Description,
		&status,
		&product.Currency,
		&product.Featured,
		&attributesRaw,
		&optionsRaw,
		&seoRaw,
		&product.PriceFromAmount,
		&product.PriceToAmount,
		&product.PublishedAt,
		&product.Version,
		&product.CreatedBy,
		&product.CreatedAt,
		&product.UpdatedAt,
		&product.ArchivedAt,
	)
	if err != nil {
		return domain.Product{}, err
	}
	product.Status = domain.Status(status)
	if err := decodeJSON(attributesRaw, &product.Attributes); err != nil {
		return domain.Product{}, err
	}
	if product.Attributes == nil {
		product.Attributes = map[string]any{}
	}
	if err := decodeJSON(optionsRaw, &product.Options); err != nil {
		return domain.Product{}, err
	}
	if product.Options == nil {
		product.Options = []domain.ProductOption{}
	}
	if err := decodeJSON(seoRaw, &product.SEO); err != nil {
		return domain.Product{}, err
	}
	return product, nil
}

func scanVariant(scanner rowScanner) (domain.Variant, error) {
	var (
		variant   domain.Variant
		optionRaw []byte
	)
	err := scanner.Scan(
		&variant.ID,
		&variant.ProductID,
		&variant.SKU,
		&variant.Title,
		&optionRaw,
		&variant.PriceAmount,
		&variant.CompareAtAmount,
		&variant.Available,
		&variant.Position,
		&variant.ArchivedAt,
		&variant.CreatedAt,
		&variant.UpdatedAt,
	)
	if err != nil {
		return domain.Variant{}, err
	}
	if err := decodeJSON(optionRaw, &variant.OptionValues); err != nil {
		return domain.Variant{}, err
	}
	if variant.OptionValues == nil {
		variant.OptionValues = map[string]string{}
	}
	return variant, nil
}

func scanImage(scanner rowScanner) (domain.Image, error) {
	var image domain.Image
	if err := scanner.Scan(&image.AssetID, &image.Alt, &image.Position); err != nil {
		return domain.Image{}, err
	}
	return image, nil
}

func scanProductListItem(scanner rowScanner) (ports.ProductListItem, error) {
	var (
		item   ports.ProductListItem
		status string
	)
	err := scanner.Scan(
		&item.ID,
		&item.Slug,
		&item.Title,
		&item.ShortDescription,
		&status,
		&item.Currency,
		&item.Featured,
		&item.PriceFromAmount,
		&item.PriceToAmount,
		&item.PublishedAt,
		&item.UpdatedAt,
		&item.Version,
		&item.Available,
		&item.CoverAssetID,
	)
	if err != nil {
		return ports.ProductListItem{}, err
	}
	item.Status = domain.Status(status)
	return item, nil
}

func likePattern(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(value) + "%"
}

package catalog

import (
	"context"

	"github.com/Night565/backend_kit/modules/catalog/catalogcheck"
	"github.com/Night565/backend_kit/modules/catalog/internal/application"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

func (m *Module) CreateProduct(ctx context.Context, in CreateProductInput) (Product, error) {
	created, err := m.service.CreateProduct(ctx, application.CreateProductInput{
		ActorID: in.ActorID,
		Draft:   productDraft(in.ProductInput),
	})
	if err != nil {
		return Product{}, err
	}
	return productResult(created), nil
}

func (m *Module) CreateCategory(ctx context.Context, in CreateCategoryInput) (Category, error) {
	created, err := m.service.CreateCategory(ctx, application.CreateCategoryInput{
		ActorID: in.ActorID,
		Draft:   categoryDraft(in.CategoryInput),
	})
	if err != nil {
		return Category{}, err
	}
	return categoryResult(created), nil
}

func productDraft(in catalogcheck.ProductInput) domain.ProductDraft {
	return domain.ProductDraft{
		Slug:             in.Slug,
		Title:            in.Title,
		ShortDescription: in.ShortDescription,
		Description:      in.Description,
		Featured:         in.Featured,
		Attributes:       in.Attributes,
		SEO:              in.SEO,
		CategoryIDs:      in.CategoryIDs,
		Images:           in.Images,
		Options:          in.Options,
		Variants:         in.Variants,
	}
}

func categoryDraft(in catalogcheck.CategoryInput) domain.CategoryDraft {
	return domain.CategoryDraft{
		Slug:         in.Slug,
		Title:        in.Title,
		Description:  in.Description,
		ParentID:     in.ParentID,
		CoverAssetID: in.CoverAssetID,
		SEO:          in.SEO,
		Position:     in.Position,
		Status:       domain.CategoryStatus(in.Status),
	}
}

func productResult(product domain.Product) Product {
	return Product{
		ID:              product.ID,
		Slug:            product.Slug,
		Title:           product.Title,
		Status:          product.Status.String(),
		Currency:        product.Currency,
		Version:         product.Version,
		PriceFromAmount: product.PriceFromAmount,
		PriceToAmount:   product.PriceToAmount,
		CreatedAt:       product.CreatedAt,
		UpdatedAt:       product.UpdatedAt,
	}
}

func categoryResult(category domain.Category) Category {
	return Category{
		ID:        category.ID,
		Slug:      category.Slug,
		Title:     category.Title,
		Status:    category.Status.String(),
		Version:   category.Version,
		CreatedAt: category.CreatedAt,
		UpdatedAt: category.UpdatedAt,
	}
}

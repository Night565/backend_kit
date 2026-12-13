package catalogcheck

import (
	stderrors "errors"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type SEO = domain.SEO
type Image = domain.Image
type ProductOption = domain.ProductOption
type VariantDraft = domain.VariantDraft
type Schema = domain.Schema
type ProductLimits = domain.ProductLimits

type ProductInput struct {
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

type CategoryInput struct {
	Slug         string
	Title        string
	Description  string
	ParentID     *uuid.UUID
	CoverAssetID *uuid.UUID
	SEO          SEO
	Position     int
	Status       string
}

type Options struct {
	Schema Schema
	Limits ProductLimits
}

func ValidateProduct(in ProductInput, opts Options) error {
	_, err := NormalizeProduct(in, opts)
	return err
}

func NormalizeProduct(in ProductInput, opts Options) (ProductInput, error) {
	schema, err := domain.NormalizeSchema(opts.Schema)
	if err != nil {
		return ProductInput{}, mapError(err)
	}
	draft, err := domain.NormalizeProductDraft(toDraft(in), schema, opts.Limits)
	if err != nil {
		return ProductInput{}, mapError(err)
	}
	return fromDraft(draft), nil
}

func ValidateCategory(in CategoryInput) error {
	_, err := NormalizeCategory(in)
	return err
}

func NormalizeCategory(in CategoryInput) (CategoryInput, error) {
	draft, err := domain.NormalizeCategoryDraft(domain.CategoryDraft{
		Slug:         in.Slug,
		Title:        in.Title,
		Description:  in.Description,
		ParentID:     in.ParentID,
		CoverAssetID: in.CoverAssetID,
		SEO:          in.SEO,
		Position:     in.Position,
		Status:       domain.CategoryStatus(in.Status),
	})
	if err != nil {
		return CategoryInput{}, mapError(err)
	}
	return CategoryInput{
		Slug:         draft.Slug,
		Title:        draft.Title,
		Description:  draft.Description,
		ParentID:     draft.ParentID,
		CoverAssetID: draft.CoverAssetID,
		SEO:          draft.SEO,
		Position:     draft.Position,
		Status:       string(draft.Status),
	}, nil
}

func toDraft(in ProductInput) domain.ProductDraft {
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

func fromDraft(draft domain.ProductDraft) ProductInput {
	return ProductInput{
		Slug:             draft.Slug,
		Title:            draft.Title,
		ShortDescription: draft.ShortDescription,
		Description:      draft.Description,
		Featured:         draft.Featured,
		Attributes:       draft.Attributes,
		SEO:              draft.SEO,
		CategoryIDs:      draft.CategoryIDs,
		Images:           draft.Images,
		Options:          draft.Options,
		Variants:         draft.Variants,
	}
}

func mapError(err error) error {
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	return apperrors.Validation(apperrors.Detail{Field: "value", Code: "invalid"}).WithCause(err)
}

package application

import (
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

func validationError(err error) error {
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	return apperrors.Internal(err)
}

func mapCategoryStoreError(err error) error {
	if appErr, ok := apperrors.From(err); ok {
		return appErr
	}
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("Category not found")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Category was changed by another request")
	case stderrors.Is(err, ports.ErrSlugTaken):
		return apperrors.Conflict("Category slug is already in use")
	default:
		return apperrors.Internal(err)
	}
}

func mapProductStoreError(err error) error {
	if appErr, ok := apperrors.From(err); ok {
		return appErr
	}
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("Product not found")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Product was changed by another request")
	case stderrors.Is(err, ports.ErrSlugTaken):
		return apperrors.Conflict("Product slug is already in use")
	case stderrors.Is(err, ports.ErrSKUTaken):
		return apperrors.Conflict("Product SKU is already in use")
	case stderrors.Is(err, ports.ErrVariantsMissing):
		return apperrors.Conflict("Variants are missing from the request; set archive_missing_variants=true").
			WithDetails(apperrors.Detail{Field: "variants", Code: "missing"})
	case stderrors.Is(err, ports.ErrVariantNotFound):
		return apperrors.Validation(apperrors.Detail{Field: "variants", Code: "invalid"})
	case stderrors.Is(err, ports.ErrCategoryNotFound):
		return apperrors.Validation(apperrors.Detail{Field: "category_ids", Code: "invalid"})
	default:
		return apperrors.Internal(err)
	}
}

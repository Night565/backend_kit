package application

import (
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

func validationError(err error) error {
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	return apperrors.Internal(err)
}

func mapRedirectStoreError(err error) error {
	if appErr, ok := apperrors.From(err); ok {
		return appErr
	}
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("SEO redirect not found")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("SEO redirect was changed by another request")
	case stderrors.Is(err, ports.ErrRedirectTaken):
		return apperrors.Conflict("SEO redirect for this path already exists")
	default:
		return apperrors.Internal(err)
	}
}

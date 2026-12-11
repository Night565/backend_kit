package application

import (
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

func validationError(err error) error {
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	return apperrors.Internal(err)
}

func mapEntryStoreError(err error) error {
	if appErr, ok := apperrors.From(err); ok {
		return appErr
	}
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("Content entry not found")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Content entry was changed by another request")
	case stderrors.Is(err, ports.ErrSlugTaken):
		return apperrors.Conflict("Content slug is already in use")
	case stderrors.Is(err, ports.ErrPublishedSlugTaken):
		return apperrors.Conflict("Published slug is already in use")
	default:
		return apperrors.Internal(err)
	}
}

func mapRevisionStoreError(err error) error {
	if appErr, ok := apperrors.From(err); ok {
		return appErr
	}
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("Content revision not found")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Content entry was changed by another request")
	default:
		return apperrors.Internal(err)
	}
}

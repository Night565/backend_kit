package application

import (
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

func validationError(err error) error {
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	return apperrors.Internal(err)
}

func mapFormStoreError(err error) error {
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("Form not found")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Form was changed by another request")
	case stderrors.Is(err, ports.ErrSlugTaken):
		return apperrors.Conflict("Form slug is already in use")
	default:
		if appErr, ok := apperrors.From(err); ok {
			return appErr
		}
		return apperrors.Internal(err)
	}
}

func mapSubmissionStoreError(err error) error {
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("Submission not found")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Submission was changed by another request")
	default:
		if appErr, ok := apperrors.From(err); ok {
			return appErr
		}
		return apperrors.Internal(err)
	}
}

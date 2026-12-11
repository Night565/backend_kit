package application

import (
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

func validationError(err error) error {
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	return apperrors.Internal(err)
}

func mapTemplateError(err error, notFound string) error {
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound(notFound)
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Template was changed by another request")
	case stderrors.Is(err, ports.ErrTemplateKeyTaken):
		return apperrors.Conflict("Template key is already in use")
	case stderrors.Is(err, ports.ErrTemplateInUse):
		return apperrors.Conflict("Template is used by a rule")
	default:
		if appErr, ok := apperrors.From(err); ok {
			return appErr
		}
		return apperrors.Internal(err)
	}
}

func mapRuleError(err error, notFound string) error {
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound(notFound)
	case stderrors.Is(err, ports.ErrTemplateNotFound):
		return apperrors.Validation(apperrors.Detail{Field: "template_key", Code: "not_found"})
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.PreconditionFailed("Rule was changed by another request")
	default:
		if appErr, ok := apperrors.From(err); ok {
			return appErr
		}
		return apperrors.Internal(err)
	}
}

func mapDeliveryError(err error, notFound string) error {
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound(notFound)
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.Conflict("Delivery cannot be retried in its current state")
	default:
		if appErr, ok := apperrors.From(err); ok {
			return appErr
		}
		return apperrors.Internal(err)
	}
}

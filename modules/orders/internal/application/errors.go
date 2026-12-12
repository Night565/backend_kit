package application

import (
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

func validationError(err error) error {
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	return apperrors.Internal(err)
}

func mapStoreError(err error) error {
	if appErr, ok := apperrors.From(err); ok {
		return appErr
	}
	var fieldErr *domain.FieldError
	if stderrors.As(err, &fieldErr) {
		return apperrors.Validation(apperrors.Detail{Field: fieldErr.Field, Code: fieldErr.Code})
	}
	switch {
	case stderrors.Is(err, ports.ErrNotFound):
		return apperrors.NotFound("Order not found")
	case stderrors.Is(err, ports.ErrNumberConflict):
		return apperrors.Conflict("Order number collision")
	case stderrors.Is(err, ports.ErrConflict):
		return apperrors.Conflict("Order was changed by another request")
	default:
		return apperrors.Internal(err)
	}
}

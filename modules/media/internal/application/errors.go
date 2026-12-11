package application

import (
	"context"
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

func visibilityValidation(err error) error {
	return apperrors.Validation(apperrors.Detail{Field: "visibility", Code: "invalid"})
}

func textValidation(field string, err error) error {
	code := "invalid"
	if stderrors.Is(err, domain.ErrTextTooLong) {
		code = "max"
	}
	return apperrors.Validation(apperrors.Detail{Field: field, Code: code})
}

func mapProcessorError(err error) error {
	switch {
	case stderrors.Is(err, ports.ErrUnsupported):
		return apperrors.UnsupportedMediaType("Unsupported image type")
	case stderrors.Is(err, ports.ErrInvalidImage):
		return apperrors.UnsupportedMediaType("Invalid image")
	case stderrors.Is(err, ports.ErrImageTooLarge):
		return apperrors.Validation(apperrors.Detail{Field: "file", Code: "image_size"})
	case stderrors.Is(err, context.DeadlineExceeded), stderrors.Is(err, context.Canceled):
		return apperrors.RequestTimeout("")
	default:
		return apperrors.Internal(err)
	}
}

func mapStoreError(err error) error {
	switch {
	case stderrors.Is(err, ports.ErrNotFound), stderrors.Is(err, domain.ErrNotFound):
		return apperrors.NotFound("Asset not found")
	case stderrors.Is(err, ports.ErrConflict), stderrors.Is(err, domain.ErrConflict):
		return apperrors.PreconditionFailed("Asset was changed by another request")
	default:
		if appErr, ok := apperrors.From(err); ok {
			return appErr
		}
		return apperrors.Internal(err)
	}
}

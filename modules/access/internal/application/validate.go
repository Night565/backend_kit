package application

import (
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

func permissionValidation(err error) error {
	code := "invalid"
	switch {
	case stderrors.Is(err, domain.ErrPermissionRequired):
		code = "required"
	case stderrors.Is(err, domain.ErrPermissionTooLong), stderrors.Is(err, domain.ErrPermissionTooMany):
		code = "max"
	case stderrors.Is(err, domain.ErrPermissionDuplicate):
		code = "duplicate"
	}
	return apperrors.Validation(apperrors.Detail{Field: "permissions", Code: code})
}

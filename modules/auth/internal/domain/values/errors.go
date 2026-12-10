package values

import stderrors "errors"

var (
	ErrEmailRequired = stderrors.New("email is required")
	ErrEmailTooLong  = stderrors.New("email is too long")
	ErrEmailInvalid  = stderrors.New("email is invalid")
)

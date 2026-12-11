package domain

import stderrors "errors"

var (
	ErrNotFound      = stderrors.New("asset not found")
	ErrConflict      = stderrors.New("asset version conflict")
	ErrVisibility    = stderrors.New("visibility is invalid")
	ErrTextInvalid   = stderrors.New("text is invalid")
	ErrTextTooLong   = stderrors.New("text is too long")
	ErrVariantName   = stderrors.New("variant name is invalid")
	ErrVariantEdge   = stderrors.New("variant edge is invalid")
	ErrVariantRepeat = stderrors.New("variant name is duplicated")
	ErrVariantLimit  = stderrors.New("too many variants")
)

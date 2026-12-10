package errors

import stderrors "errors"

type Detail struct {
	Field   string `json:"field,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

type Error struct {
	Code    Code     `json:"code"`
	Message string   `json:"message"`
	Details []Detail `json:"details,omitempty"`

	cause error
}

func New(code Code, message string) *Error {
	if message == "" {
		message = DefaultMessage(code)
	}
	return &Error{Code: code, Message: message}
}

func InvalidRequest(message string) *Error {
	return New(CodeInvalidRequest, message)
}

func Validation(details ...Detail) *Error {
	return &Error{
		Code:    CodeValidation,
		Message: DefaultMessage(CodeValidation),
		Details: details,
	}
}

func Unauthorized(message string) *Error {
	return New(CodeUnauthorized, message)
}

func Forbidden(message string) *Error {
	return New(CodeForbidden, message)
}

func NotFound(message string) *Error {
	return New(CodeNotFound, message)
}

func Conflict(message string) *Error {
	return New(CodeConflict, message)
}

func PreconditionFailed(message string) *Error {
	return New(CodePreconditionFailed, message)
}

func RateLimited(message string) *Error {
	return New(CodeRateLimited, message)
}

func PayloadTooLarge(message string) *Error {
	return New(CodePayloadTooLarge, message)
}

func UnsupportedMediaType(message string) *Error {
	return New(CodeUnsupportedMediaType, message)
}

func RequestTimeout(message string) *Error {
	return New(CodeRequestTimeout, message)
}

func Unavailable(message string) *Error {
	return New(CodeUnavailable, message)
}

func Internal(cause error) *Error {
	return &Error{
		Code:    CodeInternal,
		Message: DefaultMessage(CodeInternal),
		cause:   cause,
	}
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return DefaultMessage(e.Code)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *Error) Cause() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *Error) WithCause(cause error) *Error {
	if e == nil {
		return nil
	}
	clone := *e
	clone.cause = cause
	return &clone
}

func (e *Error) WithDetails(details ...Detail) *Error {
	if e == nil {
		return nil
	}
	clone := *e
	clone.Details = append(append([]Detail(nil), e.Details...), details...)
	return &clone
}

func From(err error) (*Error, bool) {
	if err == nil {
		return nil, false
	}
	var appErr *Error
	if !stderrors.As(err, &appErr) {
		return nil, false
	}
	return appErr, true
}

func IsCode(err error, codes ...Code) bool {
	appErr, ok := From(err)
	if !ok {
		return false
	}
	for _, code := range codes {
		if appErr.Code == code {
			return true
		}
	}
	return false
}

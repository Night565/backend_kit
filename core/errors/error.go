package errors

import stderrors "errors"

// Detail describes a single field-level problem. Field names are the public
// (JSON) names, not Go struct names.
type Detail struct {
	Field   string `json:"field,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

// Error is the application-level error type. It implements error and unwraps to
// its cause so that standard errors.Is/errors.As keep working.
type Error struct {
	Code    Code     `json:"code"`
	Message string   `json:"message"`
	Details []Detail `json:"details,omitempty"`

	cause error
}

// New builds an error with the given code and message. An empty message is
// replaced with the code's default safe message.
func New(code Code, message string) *Error {
	if message == "" {
		message = DefaultMessage(code)
	}
	return &Error{Code: code, Message: message}
}

// InvalidRequest builds a 400 error for a malformed request.
func InvalidRequest(message string) *Error {
	return New(CodeInvalidRequest, message)
}

// Validation builds a 422 error carrying field-level details.
func Validation(details ...Detail) *Error {
	return &Error{
		Code:    CodeValidation,
		Message: DefaultMessage(CodeValidation),
		Details: details,
	}
}

// Unauthorized builds a 401 error.
func Unauthorized(message string) *Error {
	return New(CodeUnauthorized, message)
}

// Forbidden builds a 403 error.
func Forbidden(message string) *Error {
	return New(CodeForbidden, message)
}

// NotFound builds a 404 error.
func NotFound(message string) *Error {
	return New(CodeNotFound, message)
}

// Conflict builds a 409 error.
func Conflict(message string) *Error {
	return New(CodeConflict, message)
}

// RateLimited builds a 429 error.
func RateLimited(message string) *Error {
	return New(CodeRateLimited, message)
}

// Unavailable builds a 503 error for a temporarily unavailable dependency.
func Unavailable(message string) *Error {
	return New(CodeUnavailable, message)
}

// Internal builds a 500 error. The cause is kept for logs and must never be
// serialized into the HTTP response.
func Internal(cause error) *Error {
	return &Error{
		Code:    CodeInternal,
		Message: DefaultMessage(CodeInternal),
		cause:   cause,
	}
}

// Error implements the error interface. It returns the safe message only; the
// cause is intentionally excluded so that accidental logging of err.Error()
// does not leak internals.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return DefaultMessage(e.Code)
}

// Unwrap exposes the internal cause to errors.Is and errors.As.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// Cause returns the internal cause, if any. Use it for logging and for
// translating driver errors, not for building client responses.
func (e *Error) Cause() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// WithCause returns a copy of the error with the cause attached. The receiver
// is not mutated, so shared sentinel errors stay safe.
func (e *Error) WithCause(cause error) *Error {
	if e == nil {
		return nil
	}
	clone := *e
	clone.cause = cause
	return &clone
}

// WithDetails returns a copy of the error with the given details attached.
func (e *Error) WithDetails(details ...Detail) *Error {
	if e == nil {
		return nil
	}
	clone := *e
	clone.Details = append(append([]Detail(nil), e.Details...), details...)
	return &clone
}

// From extracts an *Error from a wrapped error chain.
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

// IsCode reports whether err is (or wraps) an application error with one of the
// given codes.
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

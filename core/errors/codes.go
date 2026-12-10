package errors

type Code string

const (
	CodeInvalidRequest Code = "invalid_request"

	CodeValidation Code = "validation_failed"

	CodeUnauthorized Code = "unauthorized"

	CodeForbidden Code = "forbidden"

	CodeNotFound Code = "not_found"

	CodeMethodNotAllowed Code = "method_not_allowed"

	CodeConflict Code = "conflict"

	CodeRateLimited Code = "rate_limited"

	CodeUnavailable Code = "unavailable"

	CodeInternal Code = "internal_error"
)

func defaultMessages() map[Code]string {
	return map[Code]string{
		CodeInvalidRequest:   "Invalid request",
		CodeValidation:       "Validation failed",
		CodeUnauthorized:     "Authentication required",
		CodeForbidden:        "Access denied",
		CodeNotFound:         "Resource not found",
		CodeMethodNotAllowed: "Method not allowed",
		CodeConflict:         "Conflict",
		CodeRateLimited:      "Too many requests",
		CodeUnavailable:      "Service temporarily unavailable",
		CodeInternal:         "Internal server error",
	}
}

func DefaultMessage(code Code) string {
	if msg, ok := defaultMessages()[code]; ok {
		return msg
	}
	return defaultMessages()[CodeInternal]
}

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

	CodePreconditionFailed Code = "precondition_failed"

	CodeRateLimited Code = "rate_limited"

	CodePayloadTooLarge Code = "payload_too_large"

	CodeUnsupportedMediaType Code = "unsupported_media_type"

	CodeRequestTimeout Code = "request_timeout"

	CodeUnavailable Code = "unavailable"

	CodeInternal Code = "internal_error"
)

var allCodes = []Code{
	CodeInvalidRequest,
	CodeValidation,
	CodeUnauthorized,
	CodeForbidden,
	CodeNotFound,
	CodeMethodNotAllowed,
	CodeConflict,
	CodePreconditionFailed,
	CodeRateLimited,
	CodePayloadTooLarge,
	CodeUnsupportedMediaType,
	CodeRequestTimeout,
	CodeUnavailable,
	CodeInternal,
}

func Codes() []Code {
	return append([]Code(nil), allCodes...)
}

func defaultMessages() map[Code]string {
	return map[Code]string{
		CodeInvalidRequest:       "Invalid request",
		CodeValidation:           "Validation failed",
		CodeUnauthorized:         "Authentication required",
		CodeForbidden:            "Access denied",
		CodeNotFound:             "Resource not found",
		CodeMethodNotAllowed:     "Method not allowed",
		CodeConflict:             "Conflict",
		CodePreconditionFailed:   "Precondition failed",
		CodeRateLimited:          "Too many requests",
		CodePayloadTooLarge:      "Request body is too large",
		CodeUnsupportedMediaType: "Unsupported media type",
		CodeRequestTimeout:       "Request timed out",
		CodeUnavailable:          "Service temporarily unavailable",
		CodeInternal:             "Internal server error",
	}
}

func DefaultMessage(code Code) string {
	if msg, ok := defaultMessages()[code]; ok {
		return msg
	}
	return defaultMessages()[CodeInternal]
}

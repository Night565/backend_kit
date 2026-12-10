// Package errors defines the application error contract shared by all modules.
//
// Errors carry a stable machine-readable [Code], a safe message that is exposed
// to API clients, optional field-level details and an internal cause that is
// meant for logs only. The HTTP status is derived from the code, never from a
// module-specific mapping.
package errors

// Code is a stable, machine-readable error identifier returned to API clients.
// Codes are part of the public HTTP contract and must not change silently.
type Code string

const (
	// CodeInvalidRequest means the request itself is malformed (bad JSON,
	// unsupported content type, missing path parameter). Maps to 400.
	CodeInvalidRequest Code = "invalid_request"
	// CodeValidation means the payload is well-formed but violates validation
	// rules. Maps to 422 and usually carries field details.
	CodeValidation Code = "validation_failed"
	// CodeUnauthorized means authentication is missing or invalid. Maps to 401.
	CodeUnauthorized Code = "unauthorized"
	// CodeForbidden means the authenticated subject lacks permission. Maps to 403.
	CodeForbidden Code = "forbidden"
	// CodeNotFound means the requested resource does not exist. Maps to 404.
	CodeNotFound Code = "not_found"
	// CodeMethodNotAllowed means the route exists but not for this method.
	CodeMethodNotAllowed Code = "method_not_allowed"
	// CodeConflict means the request conflicts with the current state. Maps to 409.
	CodeConflict Code = "conflict"
	// CodeRateLimited means the caller exceeded an allowed rate. Maps to 429.
	CodeRateLimited Code = "rate_limited"
	// CodeUnavailable means a required dependency is temporarily unavailable.
	// Maps to 503.
	CodeUnavailable Code = "unavailable"
	// CodeInternal means an unexpected server-side failure. Maps to 500.
	// The cause is logged but never exposed to the client.
	CodeInternal Code = "internal_error"
)

// defaultMessages returns safe, non-technical messages for a code. Callers may
// override them, but a zero message must never result in an empty response.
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

// DefaultMessage returns the default safe message for a code. Unknown codes
// fall back to the internal error message so that no implementation detail is
// ever leaked through a message.
func DefaultMessage(code Code) string {
	if msg, ok := defaultMessages()[code]; ok {
		return msg
	}
	return defaultMessages()[CodeInternal]
}

package errors

// statusByCode maps application error codes to HTTP status codes. The mapping
// lives in one place so that delivery layers never invent their own.
var statusByCode = map[Code]int{
	CodeInvalidRequest:   400,
	CodeValidation:       422,
	CodeUnauthorized:     401,
	CodeForbidden:        403,
	CodeNotFound:         404,
	CodeMethodNotAllowed: 405,
	CodeConflict:         409,
	CodeRateLimited:      429,
	CodeUnavailable:      503,
	CodeInternal:         500,
}

// Status returns the HTTP status for a code. Unknown codes fall back to 500 so
// that an unclassified error can never be reported as a success.
func Status(code Code) int {
	if status, ok := statusByCode[code]; ok {
		return status
	}
	return 500
}

// HTTPStatus returns the HTTP status for err. Errors that are not application
// errors are treated as internal failures.
func HTTPStatus(err error) int {
	appErr, ok := From(err)
	if !ok {
		return 500
	}
	return Status(appErr.Code)
}

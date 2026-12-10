package errors

var statusByCode = map[Code]int{
	CodeInvalidRequest:       400,
	CodeValidation:           422,
	CodeUnauthorized:         401,
	CodeForbidden:            403,
	CodeNotFound:             404,
	CodeMethodNotAllowed:     405,
	CodeConflict:             409,
	CodePreconditionFailed:   412,
	CodeRateLimited:          429,
	CodePayloadTooLarge:      413,
	CodeUnsupportedMediaType: 415,
	CodeRequestTimeout:       504,
	CodeUnavailable:          503,
	CodeInternal:             500,
}

func Status(code Code) int {
	if status, ok := statusByCode[code]; ok {
		return status
	}
	return 500
}

func HTTPStatus(err error) int {
	appErr, ok := From(err)
	if !ok {
		return 500
	}
	return Status(appErr.Code)
}

package domain

type FieldError struct {
	Field string
	Code  string
}

func (e *FieldError) Error() string {
	if e == nil {
		return ""
	}
	return e.Field + ": " + e.Code
}

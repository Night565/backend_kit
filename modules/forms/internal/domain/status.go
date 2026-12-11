package domain

import "strings"

type Status string

const (
	StatusDraft    Status = "draft"
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
)

func ParseStatus(raw string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(raw)))
	switch status {
	case StatusDraft, StatusActive, StatusArchived:
		return status, nil
	default:
		return "", &FieldError{Field: "status", Code: "oneof"}
	}
}

func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusActive, StatusArchived:
		return true
	default:
		return false
	}
}

func (s Status) String() string {
	return string(s)
}

type SubmissionStatus string

const (
	SubmissionStatusNew       SubmissionStatus = "new"
	SubmissionStatusRead      SubmissionStatus = "read"
	SubmissionStatusProcessed SubmissionStatus = "processed"
	SubmissionStatusSpam      SubmissionStatus = "spam"
)

func ParseSubmissionStatus(raw string) (SubmissionStatus, error) {
	status := SubmissionStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch status {
	case SubmissionStatusNew, SubmissionStatusRead, SubmissionStatusProcessed, SubmissionStatusSpam:
		return status, nil
	default:
		return "", &FieldError{Field: "status", Code: "oneof"}
	}
}

func (s SubmissionStatus) Valid() bool {
	switch s {
	case SubmissionStatusNew, SubmissionStatusRead, SubmissionStatusProcessed, SubmissionStatusSpam:
		return true
	default:
		return false
	}
}

func (s SubmissionStatus) String() string {
	return string(s)
}

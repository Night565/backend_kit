package domain

import (
	"strings"
	"time"
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
	StatusArchived  Status = "archived"
)

func ParseStatus(raw string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(raw)))
	switch status {
	case StatusDraft, StatusPublished, StatusArchived:
		return status, nil
	default:
		return "", &FieldError{Field: "status", Code: "oneof"}
	}
}

func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusPublished, StatusArchived:
		return true
	default:
		return false
	}
}

func (s Status) String() string {
	return string(s)
}

type EffectiveStatus string

const (
	EffectiveStatusDraft     EffectiveStatus = "draft"
	EffectiveStatusScheduled EffectiveStatus = "scheduled"
	EffectiveStatusPublished EffectiveStatus = "published"
	EffectiveStatusArchived  EffectiveStatus = "archived"
)

func ParseEffectiveStatus(raw string) (EffectiveStatus, error) {
	status := EffectiveStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch status {
	case EffectiveStatusDraft, EffectiveStatusScheduled, EffectiveStatusPublished, EffectiveStatusArchived:
		return status, nil
	default:
		return "", &FieldError{Field: "status", Code: "oneof"}
	}
}

func (e Entry) EffectiveStatus(now time.Time) EffectiveStatus {
	if e.Status == StatusArchived {
		return EffectiveStatusArchived
	}
	if e.Status == StatusPublished && e.PublishedRevisionID != nil && e.PublishedAt != nil {
		if e.PublishedAt.After(now) {
			return EffectiveStatusScheduled
		}
		return EffectiveStatusPublished
	}
	return EffectiveStatusDraft
}

func (e Entry) Visible(now time.Time) bool {
	return e.Status == StatusPublished &&
		e.PublishedRevisionID != nil &&
		e.PublishedAt != nil &&
		!e.PublishedAt.After(now)
}

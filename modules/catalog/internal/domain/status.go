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

func (e EffectiveStatus) String() string {
	return string(e)
}

func (p Product) EffectiveStatus(now time.Time) EffectiveStatus {
	if p.Status == StatusArchived {
		return EffectiveStatusArchived
	}
	if p.Status == StatusPublished && p.PublishedAt != nil {
		if p.PublishedAt.After(now) {
			return EffectiveStatusScheduled
		}
		return EffectiveStatusPublished
	}
	return EffectiveStatusDraft
}

func (p Product) Visible(now time.Time) bool {
	return p.Status == StatusPublished &&
		p.PublishedAt != nil &&
		!p.PublishedAt.After(now)
}

type CategoryStatus string

const (
	CategoryStatusActive   CategoryStatus = "active"
	CategoryStatusHidden   CategoryStatus = "hidden"
	CategoryStatusArchived CategoryStatus = "archived"
)

func ParseCategoryStatus(raw string) (CategoryStatus, error) {
	status := CategoryStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch status {
	case CategoryStatusActive, CategoryStatusHidden, CategoryStatusArchived:
		return status, nil
	default:
		return "", &FieldError{Field: "status", Code: "oneof"}
	}
}

func (s CategoryStatus) Valid() bool {
	switch s {
	case CategoryStatusActive, CategoryStatusHidden, CategoryStatusArchived:
		return true
	default:
		return false
	}
}

func (s CategoryStatus) String() string {
	return string(s)
}

func (c Category) Visible() bool {
	return c.Status == CategoryStatusActive
}

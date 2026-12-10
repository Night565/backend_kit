package domain

import (
	"time"

	"github.com/google/uuid"
)

const TouchInterval = time.Minute

type Session struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	TokenHash  []byte
	UserAgent  string
	IP         string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  time.Time
}

func (s Session) Expired(at time.Time) bool {
	return !at.Before(s.ExpiresAt)
}

func (s Session) Inactive(at time.Time, idleTTL time.Duration) bool {
	if s.Expired(at) {
		return true
	}
	if idleTTL <= 0 {
		return false
	}

	lastSeen := s.CreatedAt
	if s.LastUsedAt != nil {
		lastSeen = *s.LastUsedAt
	}
	return at.Sub(lastSeen) >= idleTTL
}

func (s Session) NeedsTouch(at time.Time) bool {
	if s.LastUsedAt == nil {
		return true
	}
	return at.Sub(*s.LastUsedAt) >= TouchInterval
}

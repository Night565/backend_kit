package domain

import (
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
)

type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusDisabled UserStatus = "disabled"
)

func (s UserStatus) Valid() bool {
	return s == UserStatusActive || s == UserStatusDisabled
}

func (s UserStatus) CanAuthenticate() bool {
	return s == UserStatusActive
}

type User struct {
	ID           uuid.UUID
	Email        values.Email
	PasswordHash string
	Role         Role
	Status       UserStatus
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

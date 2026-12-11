package auth

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth/internal/application"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

type User struct {
	ID        uuid.UUID
	Email     string
	Role      Role
	CreatedAt time.Time
}

type CreateUserInput struct {
	Email    string
	Password string
	Role     Role
}

type PasswordResetEvent struct {
	UserID    uuid.UUID
	Email     string
	Token     string
	ExpiresAt time.Time
}

type PasswordResetNotifier interface {
	PasswordResetRequested(ctx context.Context, event PasswordResetEvent) error
}

func (m *Module) CreateUser(ctx context.Context, in CreateUserInput) (User, error) {
	user, err := m.service.CreateUser(m.withLogger(ctx), application.CreateUserInput{
		Email:    in.Email,
		Password: in.Password,
		Role:     domain.Role(in.Role),
	})
	if err != nil {
		return User{}, err
	}
	return userFromDomain(user), nil
}

func userFromDomain(user domain.User) User {
	return User{
		ID:        user.ID,
		Email:     user.Email.String(),
		Role:      Role(user.Role),
		CreatedAt: user.CreatedAt,
	}
}

package application

import (
	"context"
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

type CreateUserInput struct {
	Email    string
	Password string
	Role     domain.Role
}

func (s *Service) CreateUser(ctx context.Context, in CreateUserInput) (domain.User, error) {
	email, err := parseEmail(in.Email)
	if err != nil {
		return domain.User{}, err
	}
	if err := validatePassword(in.Password, "password"); err != nil {
		return domain.User{}, err
	}

	role, err := parseRole(in.Role)
	if err != nil {
		return domain.User{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return domain.User{}, apperrors.Internal(err)
	}

	userID, err := newID()
	if err != nil {
		return domain.User{}, apperrors.Internal(err)
	}

	now := s.clock.Now()
	user := domain.User{
		ID:           userID,
		Email:        email,
		PasswordHash: hash,
		Role:         role,
		Status:       domain.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.store.Users().Create(ctx, user); err != nil {
		if stderrors.Is(err, ports.ErrConflict) {
			s.auditor.Record(ctx, ports.AuditEvent{
				Action:  "user_created",
				Outcome: ports.AuditOutcomeFailure,
				Reason:  "email_taken",
			})
			return domain.User{}, apperrors.Conflict("Email is already registered")
		}
		return domain.User{}, apperrors.Internal(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  "user_created",
		Outcome: ports.AuditOutcomeSuccess,
		UserID:  user.ID,
	})

	return user, nil
}

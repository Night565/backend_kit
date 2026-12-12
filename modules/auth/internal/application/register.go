package application

import (
	"context"
	stderrors "errors"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

type RegisterInput struct {
	Email     string
	Password  string
	UserAgent string
	IP        string
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	if !s.registrationOpen {
		s.auditor.Record(ctx, ports.AuditEvent{
			Action:    "register",
			Outcome:   ports.AuditOutcomeFailure,
			Reason:    "registration_disabled",
			IP:        in.IP,
			UserAgent: in.UserAgent,
		})
		return AuthResult{}, apperrors.Forbidden("Registration is disabled")
	}

	email, err := parseEmail(in.Email)
	if err != nil {
		return AuthResult{}, err
	}
	if err := validatePassword(in.Password, "password"); err != nil {
		return AuthResult{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return AuthResult{}, apperrors.Internal(err)
	}

	userID, err := newID()
	if err != nil {
		return AuthResult{}, apperrors.Internal(err)
	}

	now := s.clock.Now()
	user := domain.User{
		ID:           userID,
		Email:        email,
		PasswordHash: hash,
		Role:         domain.RoleUser,
		Status:       domain.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	session, rawToken, err := s.newSession(user.ID, in.UserAgent, in.IP, now)
	if err != nil {
		return AuthResult{}, err
	}

	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := store.Users().Create(ctx, user); err != nil {
			return err
		}
		return store.Sessions().Create(ctx, session)
	})
	if err != nil {
		if stderrors.Is(err, ports.ErrConflict) {
			s.auditor.Record(ctx, ports.AuditEvent{
				Action:    "register",
				Outcome:   ports.AuditOutcomeFailure,
				Reason:    "email_taken",
				IP:        in.IP,
				UserAgent: in.UserAgent,
			})
			return AuthResult{}, apperrors.Conflict("Email is already registered")
		}
		return AuthResult{}, apperrors.Internal(err)
	}

	s.trimSessions(ctx, user.ID)

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "register",
		Outcome:   ports.AuditOutcomeSuccess,
		UserID:    user.ID,
		SessionID: session.ID,
		IP:        in.IP,
		UserAgent: in.UserAgent,
	})

	return AuthResult{User: user, Session: session, RawToken: rawToken}, nil
}

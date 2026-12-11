package application

import (
	"context"
	stderrors "errors"
	"strings"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

var (
	errInvalidPasswordReset = stderrors.New("invalid password reset token")
	errExpiredPasswordReset = stderrors.New("expired password reset token")
	errUsedPasswordReset    = stderrors.New("used password reset token")
)

type RequestPasswordResetInput struct {
	Email     string
	IP        string
	UserAgent string
}

func (s *Service) RequestPasswordReset(ctx context.Context, in RequestPasswordResetInput) error {
	if !s.passwordResetEnabled {
		return apperrors.NotFound("Password reset is disabled")
	}

	email, err := parseEmail(in.Email)
	if err != nil {
		return err
	}

	user, err := s.store.Users().ByEmail(ctx, email)
	if err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			s.auditor.Record(ctx, ports.AuditEvent{
				Action:    "password_reset_requested",
				Outcome:   ports.AuditOutcomeFailure,
				Reason:    "unknown_email",
				IP:        in.IP,
				UserAgent: in.UserAgent,
			})
			return nil
		}
		return internalError(err)
	}
	if !user.Status.CanAuthenticate() {
		s.auditor.Record(ctx, ports.AuditEvent{
			Action:    "password_reset_requested",
			Outcome:   ports.AuditOutcomeFailure,
			UserID:    user.ID,
			Reason:    "disabled",
			IP:        in.IP,
			UserAgent: in.UserAgent,
		})
		return nil
	}

	rawToken, hash, err := s.tokens.Generate()
	if err != nil {
		return apperrors.Internal(err)
	}

	now := s.clock.Now()
	id, err := newID()
	if err != nil {
		return apperrors.Internal(err)
	}

	reset := domain.PasswordReset{
		ID:        id,
		UserID:    user.ID,
		TokenHash: hash,
		CreatedAt: now,
		ExpiresAt: now.Add(s.passwordResetTTL),
	}

	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := store.PasswordResets().InvalidateByUser(ctx, user.ID, now); err != nil {
			return err
		}
		return store.PasswordResets().Create(ctx, reset)
	})
	if err != nil {
		return internalError(err)
	}

	if s.passwordResetNotifier != nil {
		event := ports.PasswordResetEvent{
			UserID:    user.ID,
			Email:     user.Email.String(),
			Token:     rawToken,
			ExpiresAt: reset.ExpiresAt,
		}
		if err := s.passwordResetNotifier.PasswordResetRequested(ctx, event); err != nil {
			s.logger(ctx).Warn("auth: password reset notification failed",
				"user_id", user.ID.String(),
				"error", err,
			)
		}
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "password_reset_requested",
		Outcome:   ports.AuditOutcomeSuccess,
		UserID:    user.ID,
		IP:        in.IP,
		UserAgent: in.UserAgent,
	})
	return nil
}

type ResetPasswordInput struct {
	Token       string
	NewPassword string
	IP          string
	UserAgent   string
}

func (s *Service) ResetPassword(ctx context.Context, in ResetPasswordInput) error {
	if !s.passwordResetEnabled {
		return apperrors.NotFound("Password reset is disabled")
	}

	token := strings.TrimSpace(in.Token)
	if token == "" {
		s.passwordResetFailed(ctx, uuid.Nil, "invalid_token", in)
		return invalidPasswordReset()
	}
	if err := validatePassword(in.NewPassword, "new_password"); err != nil {
		return err
	}

	hash, err := s.hasher.Hash(in.NewPassword)
	if err != nil {
		return internalError(err)
	}

	now := s.clock.Now()
	var userID uuid.UUID
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		reset, err := store.PasswordResets().GetForUpdate(ctx, s.tokens.Hash(token))
		if err != nil {
			if stderrors.Is(err, ports.ErrNotFound) {
				return errInvalidPasswordReset
			}
			return err
		}
		userID = reset.UserID

		switch {
		case reset.Used():
			return errUsedPasswordReset
		case !reset.Active(now):
			return errExpiredPasswordReset
		}

		user, err := store.Users().ByID(ctx, reset.UserID)
		if err != nil {
			if stderrors.Is(err, ports.ErrNotFound) {
				return errInvalidPasswordReset
			}
			return err
		}

		updated, err := store.Users().UpdatePassword(ctx, user.ID, user.PasswordHash, hash, now)
		if err != nil {
			return err
		}
		if !updated {
			return errPasswordChanged
		}

		used, err := store.PasswordResets().MarkUsed(ctx, reset.ID, now)
		if err != nil {
			return err
		}
		if !used {
			return errInvalidPasswordReset
		}

		return store.Sessions().DeleteByUser(ctx, user.ID)
	})
	if err != nil {
		switch {
		case stderrors.Is(err, errExpiredPasswordReset):
			s.passwordResetFailed(ctx, userID, "expired_token", in)
			return invalidPasswordReset()
		case stderrors.Is(err, errUsedPasswordReset):
			s.passwordResetFailed(ctx, userID, "used_token", in)
			return invalidPasswordReset()
		case stderrors.Is(err, errInvalidPasswordReset):
			s.passwordResetFailed(ctx, userID, "invalid_token", in)
			return invalidPasswordReset()
		case stderrors.Is(err, errPasswordChanged):
			s.passwordResetFailed(ctx, userID, "concurrent_update", in)
			return apperrors.Conflict("Password was changed concurrently")
		default:
			return internalError(err)
		}
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "password_reset",
		Outcome:   ports.AuditOutcomeSuccess,
		UserID:    userID,
		IP:        in.IP,
		UserAgent: in.UserAgent,
	})
	return nil
}

func (s *Service) passwordResetFailed(ctx context.Context, userID uuid.UUID, reason string, in ResetPasswordInput) {
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "password_reset",
		Outcome:   ports.AuditOutcomeFailure,
		UserID:    userID,
		Reason:    reason,
		IP:        in.IP,
		UserAgent: in.UserAgent,
	})
}

func invalidPasswordReset() error {
	return apperrors.InvalidRequest("Invalid or expired password reset token")
}

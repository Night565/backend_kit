package application

import (
	"context"
	stderrors "errors"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

type ChangePasswordInput struct {
	UserID          uuid.UUID
	SessionID       uuid.UUID
	CurrentPassword string
	NewPassword     string
}

var errPasswordChanged = stderrors.New("password changed concurrently")

func (s *Service) ChangePassword(ctx context.Context, in ChangePasswordInput) error {
	if err := validatePassword(in.NewPassword, "new_password"); err != nil {
		return err
	}

	user, err := s.store.Users().ByID(ctx, in.UserID)
	if err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			return authenticationRequired()
		}
		return internalError(err)
	}

	mismatch := apperrors.Validation(apperrors.Detail{Field: "current_password", Code: "mismatch"})
	if err := s.hasher.Compare(user.PasswordHash, in.CurrentPassword); err != nil {
		return mismatch
	}
	if in.CurrentPassword == in.NewPassword {
		return mismatch
	}

	hash, err := s.hasher.Hash(in.NewPassword)
	if err != nil {
		return internalError(err)
	}

	now := s.clock.Now()
	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		updated, err := store.Users().UpdatePassword(ctx, user.ID, user.PasswordHash, hash, now)
		if err != nil {
			return err
		}
		if !updated {
			return errPasswordChanged
		}
		return store.Sessions().DeleteOthers(ctx, user.ID, in.SessionID)
	})
	if err != nil {
		if stderrors.Is(err, errPasswordChanged) {
			s.auditor.Record(ctx, ports.AuditEvent{
				Action:    "password_changed",
				Outcome:   ports.AuditOutcomeFailure,
				UserID:    user.ID,
				SessionID: in.SessionID,
				Reason:    "concurrent_update",
			})
			return apperrors.Conflict("Password was changed concurrently")
		}
		return internalError(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "password_changed",
		Outcome:   ports.AuditOutcomeSuccess,
		UserID:    user.ID,
		SessionID: in.SessionID,
	})
	return nil
}

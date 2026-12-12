package application

import (
	"context"
	stderrors "errors"

	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
)

type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
	IP        string
}

func (s *Service) Login(ctx context.Context, in LoginInput) (AuthResult, error) {
	email, err := values.NewEmail(in.Email)
	if err != nil {
		_ = s.hasher.Compare(s.dummyHash, in.Password)
		s.loginFailed(ctx, in, domain.User{}, "invalid_email")
		return AuthResult{}, invalidCredentials()
	}

	user, err := s.store.Users().ByEmail(ctx, email)
	if err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			_ = s.hasher.Compare(s.dummyHash, in.Password)
			s.loginFailed(ctx, in, domain.User{}, "unknown_email")
			return AuthResult{}, invalidCredentials()
		}
		return AuthResult{}, internalError(err)
	}

	if err := s.hasher.Compare(user.PasswordHash, in.Password); err != nil {
		s.loginFailed(ctx, in, user, "invalid_password")
		return AuthResult{}, invalidCredentials()
	}

	if !user.Status.CanAuthenticate() {
		s.loginFailed(ctx, in, user, "disabled")
		return AuthResult{}, invalidCredentials()
	}

	s.rehashPassword(ctx, &user, in.Password)

	now := s.clock.Now()
	session, rawToken, err := s.newSession(user.ID, in.UserAgent, in.IP, now)
	if err != nil {
		return AuthResult{}, err
	}
	if err := s.store.Sessions().Create(ctx, session); err != nil {
		return AuthResult{}, internalError(err)
	}
	s.trimSessions(ctx, user.ID)

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "login",
		Outcome:   ports.AuditOutcomeSuccess,
		UserID:    user.ID,
		SessionID: session.ID,
		IP:        in.IP,
		UserAgent: in.UserAgent,
	})

	return AuthResult{User: user, Session: session, RawToken: rawToken}, nil
}

func (s *Service) loginFailed(ctx context.Context, in LoginInput, user domain.User, reason string) {
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "login",
		Outcome:   ports.AuditOutcomeFailure,
		UserID:    user.ID,
		IP:        in.IP,
		UserAgent: in.UserAgent,
		Reason:    reason,
	})
}

func (s *Service) rehashPassword(ctx context.Context, user *domain.User, password string) {
	if !s.hasher.NeedsRehash(user.PasswordHash) {
		return
	}

	hash, err := s.hasher.Hash(password)
	if err != nil {
		s.auditor.Record(ctx, ports.AuditEvent{
			Action:  "password_rehash",
			Outcome: ports.AuditOutcomeFailure,
			UserID:  user.ID,
			Reason:  "hash_error",
		})
		return
	}

	updated, err := s.store.Users().UpdatePassword(ctx, user.ID, user.PasswordHash, hash, s.clock.Now())
	switch {
	case err != nil:
		s.auditor.Record(ctx, ports.AuditEvent{
			Action:  "password_rehash",
			Outcome: ports.AuditOutcomeFailure,
			UserID:  user.ID,
			Reason:  "storage_error",
		})
	case !updated:
		s.auditor.Record(ctx, ports.AuditEvent{
			Action:  "password_rehash",
			Outcome: ports.AuditOutcomeFailure,
			UserID:  user.ID,
			Reason:  "concurrent_update",
		})
	default:
		user.PasswordHash = hash
		s.auditor.Record(ctx, ports.AuditEvent{
			Action:  "password_rehash",
			Outcome: ports.AuditOutcomeSuccess,
			UserID:  user.ID,
		})
	}
}

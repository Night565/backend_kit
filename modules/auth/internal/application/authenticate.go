package application

import (
	"context"
	stderrors "errors"
	"strings"

	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

func (s *Service) Authenticate(ctx context.Context, rawToken string) (AuthResult, error) {
	if strings.TrimSpace(rawToken) == "" {
		return AuthResult{}, authenticationRequired()
	}

	hash := s.tokens.Hash(rawToken)
	session, err := s.store.Sessions().ByTokenHash(ctx, hash)
	if err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			return AuthResult{}, authenticationRequired()
		}
		return AuthResult{}, internalError(err)
	}

	now := s.clock.Now()
	if session.Inactive(now, s.idleTTL) {
		_ = s.store.Sessions().Delete(ctx, session.ID)
		return AuthResult{}, authenticationRequired()
	}

	user, err := s.store.Users().ByID(ctx, session.UserID)
	if err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			return AuthResult{}, authenticationRequired()
		}
		return AuthResult{}, internalError(err)
	}

	if !user.Status.CanAuthenticate() {
		_ = s.store.Sessions().Delete(ctx, session.ID)
		return AuthResult{}, authenticationRequired()
	}

	if session.NeedsTouch(now) {
		if err := s.store.Sessions().Touch(ctx, session.ID, now); err != nil {
			return AuthResult{}, internalError(err)
		}
		session.LastUsedAt = &now
	}

	return AuthResult{User: user, Session: session, RawToken: rawToken}, nil
}

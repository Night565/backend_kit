package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}

	if err := s.store.Sessions().DeleteByTokenHash(ctx, s.tokens.Hash(rawToken)); err != nil {
		return internalError(err)
	}
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  "logout",
		Outcome: ports.AuditOutcomeSuccess,
	})
	return nil
}

func (s *Service) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	if err := s.store.Sessions().DeleteByUser(ctx, userID); err != nil {
		return internalError(err)
	}
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:  "logout_all",
		Outcome: ports.AuditOutcomeSuccess,
		UserID:  userID,
	})
	return nil
}

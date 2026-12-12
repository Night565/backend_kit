package application

import (
	"context"
	"sort"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

func (s *Service) ListSessions(ctx context.Context, userID, currentSessionID uuid.UUID) ([]SessionInfo, error) {
	sessions, err := s.store.Sessions().ListByUser(ctx, userID)
	if err != nil {
		return nil, internalError(err)
	}

	now := s.clock.Now()
	infos := make([]SessionInfo, 0, len(sessions))
	for _, session := range sessions {
		if session.Inactive(now, s.idleTTL) {
			if err := s.store.Sessions().Delete(ctx, session.ID); err != nil {
				s.logger(ctx).Warn("inactive session cleanup failed", "error", err)
			}
			continue
		}
		infos = append(infos, SessionInfo{
			ID:         session.ID,
			CreatedAt:  session.CreatedAt,
			LastUsedAt: session.LastUsedAt,
			UserAgent:  session.UserAgent,
			IP:         session.IP,
			Current:    session.ID == currentSessionID,
		})
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].CreatedAt.After(infos[j].CreatedAt)
	})
	return infos, nil
}

func (s *Service) trimSessions(ctx context.Context, userID uuid.UUID) {
	if s.maxSessions <= 0 {
		return
	}
	if err := s.store.Sessions().DeleteExcess(ctx, userID, s.maxSessions); err != nil {
		s.logger(ctx).Warn("session limit enforcement failed", "error", err)
	}
}

func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	deleted, err := s.store.Sessions().DeleteOwned(ctx, sessionID, userID)
	if err != nil {
		return internalError(err)
	}
	if !deleted {
		return notFoundSession()
	}
	s.auditor.Record(ctx, ports.AuditEvent{
		Action:    "session_revoked",
		Outcome:   ports.AuditOutcomeSuccess,
		UserID:    userID,
		SessionID: sessionID,
	})
	return nil
}

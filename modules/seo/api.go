package seo

import (
	"context"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

const (
	PermissionRedirectRead   = domain.PermissionRedirectRead
	PermissionRedirectManage = domain.PermissionRedirectManage

	MatchTypeExact  = domain.MatchTypeExact
	MatchTypePrefix = domain.MatchTypePrefix
)

type SitemapEntry = domain.SitemapEntry
type RobotsConfig = domain.RobotsConfig
type Redirect = domain.Redirect

type SitemapSource interface {
	SitemapEntries(ctx context.Context) ([]SitemapEntry, error)
}

type ResolvedRedirect struct {
	Location   string
	StatusCode int
}

type AuditEvent struct {
	Action     string
	Outcome    string
	ActorID    uuid.UUID
	RedirectID uuid.UUID
	Version    int64
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}

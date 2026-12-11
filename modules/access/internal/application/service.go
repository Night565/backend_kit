package application

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

type Config struct {
	Store   ports.Store
	Clock   clock.Clock
	Auditor ports.Auditor
}

type Service struct {
	store   ports.Store
	clock   clock.Clock
	auditor ports.Auditor
}

type Rights struct {
	Superuser   bool
	Permissions []domain.Permission
}

type PermissionSet struct {
	Role        string
	Version     int64
	Permissions []domain.Permission
	UpdatedAt   time.Time
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("access: store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Auditor == nil {
		cfg.Auditor = ports.NoopAuditor{}
	}

	return &Service{
		store:   cfg.Store,
		clock:   cfg.Clock,
		auditor: cfg.Auditor,
	}, nil
}

type rightsCache struct {
	mu      sync.Mutex
	entries map[string]Rights
}

type cacheKey struct{}

func WithCache(ctx context.Context) context.Context {
	if cacheFrom(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, cacheKey{}, &rightsCache{entries: make(map[string]Rights, 1)})
}

func cacheFrom(ctx context.Context) *rightsCache {
	cache, _ := ctx.Value(cacheKey{}).(*rightsCache)
	return cache
}

func (c *rightsCache) get(role string) (Rights, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	rights, ok := c.entries[role]
	return rights, ok
}

func (c *rightsCache) put(role string, rights Rights) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[role] = rights
}

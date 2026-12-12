package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/redis/go-redis/v9"
	ratelimit "golang.org/x/time/rate"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/database/pgxmetrics"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/httpx/idempotencypg"
	"github.com/Night565/backend_kit/core/httpx/prommetrics"
	"github.com/Night565/backend_kit/core/httpx/ratelimitredis"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/examples/company-site/internal/httpapi"
)

func Run(ctx context.Context, cfg *appconfig.Config) error {
	log, err := logger.New(logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
	})
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	dsn, err := cfg.DSN()
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	pool, err := database.Open(ctx, database.Config{
		DSN:              dsn.Reveal(),
		MaxConns:         cfg.Postgres.MaxConns,
		MinConns:         cfg.Postgres.MinConns,
		ConnectTimeout:   cfg.Postgres.ConnectTimeout,
		StatementTimeout: cfg.Postgres.StatementTimeout,
	})
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	defer pool.Close()

	bus := events.NewBus(log)

	metrics := prommetrics.New()
	dbMetrics, err := pgxmetrics.New(pool)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	metrics.Registry().MustRegister(dbMetrics)

	limiter, closeLimiter, err := newRateLimiter(cfg)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	defer closeLimiter()

	accessModule, err := NewAccessModule(cfg, log, pool, clock.New())
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	mediaModule, err := NewMediaModule(cfg, log, pool, clock.New(), accessModule)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	formsModule, err := NewFormsModule(cfg, log, pool, clock.New(), accessModule, bus)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	contentModule, err := NewContentModule(cfg, log, pool, clock.New(), accessModule, bus)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	catalogModule, err := NewCatalogModule(cfg, log, pool, clock.New(), accessModule, bus)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	cartModule, err := NewCartModule(cfg, log, pool, clock.New(), catalogModule, bus)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	idempotencyStore, err := idempotencypg.New(pool, idempotencypg.Config{})
	if err != nil {
		return fmt.Errorf("bootstrap: idempotency store: %w", err)
	}

	ordersModule, err := NewOrdersModule(cfg, log, pool, clock.New(), accessModule, cartModule, catalogModule, bus, idempotencyStore)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	seoModule, err := NewSEOModule(cfg, log, pool, clock.New(), accessModule, contentModule, catalogModule)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	notificationsModule, err := NewNotificationsModule(cfg, log, pool, clock.New(), accessModule, bus)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	passwordResetNotifier, err := newPasswordResetNotifier(cfg, notificationsModule)
	if err != nil {
		return fmt.Errorf("bootstrap: password reset: %w", err)
	}
	authModule, err := NewAuthModule(cfg, log, pool, clock.New(), passwordResetNotifier)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	if notificationsModule != nil {
		if err := notificationsModule.Start(ctx); err != nil {
			return fmt.Errorf("bootstrap: start notifications: %w", err)
		}
		defer func() {
			if err := notificationsModule.Close(); err != nil {
				log.Error("notifications shutdown failed", "error", err)
			}
		}()
	}

	modules := httpapi.Modules{
		AuthHandler:           authModule.Handler(),
		AuthMiddleware:        authModule.Middleware,
		AccessHandler:         accessModule.Handler(),
		MediaHandler:          mediaModule.Handler(),
		FormsHandler:          formsModule.Handler(),
		ContentHandler:        contentModule.Handler(),
		CatalogHandler:        catalogModule.Handler(),
		CartHandler:           cartModule.Handler(),
		OrdersHandler:         ordersModule.Handler(),
		SEOHandler:            seoModule.Handler(),
		SEOSitemapHandler:     seoModule.SitemapHandler(),
		SEORobotsHandler:      seoModule.RobotsHandler(),
		SEORedirectMiddleware: seoModule.RedirectMiddleware,
	}
	if notificationsModule != nil {
		modules.NotificationsHandler = notificationsModule.Handler()
	}

	router, err := httpapi.NewRouter(cfg, log, pool, metrics, limiter, modules)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	server, err := httpx.NewServer(httpx.ServerConfig{
		Addr: cfg.App.HTTPAddr,
	}, router, log)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	log.Info("application starting",
		slog.String("app", cfg.App.Name),
		slog.String("env", cfg.App.Env),
		slog.String("addr", server.Addr()),
	)

	return server.Run(ctx)
}

func newRateLimiter(cfg *appconfig.Config) (httpx.RateLimiter, func(), error) {
	rateValue := cfg.RateLimit.Rate
	if rateValue <= 0 {
		rateValue = 50
	}
	burst := cfg.RateLimit.Burst
	if burst <= 0 {
		burst = 100
	}

	if cfg.RateLimit.RedisAddr == "" {
		limiter, err := httpx.NewMemoryRateLimiter(httpx.RateLimitConfig{
			Rate:  ratelimit.Limit(rateValue),
			Burst: burst,
		})
		return limiter, func() {}, err
	}

	client := redis.NewClient(&redis.Options{Addr: cfg.RateLimit.RedisAddr})
	limiter, err := ratelimitredis.New(ratelimitredis.Config{
		Client: client,
		Rate:   rateValue,
		Burst:  burst,
		Prefix: cfg.RateLimit.Prefix,
	})
	if err != nil {
		_ = client.Close()
		return nil, nil, err
	}
	return limiter, func() { _ = client.Close() }, nil
}

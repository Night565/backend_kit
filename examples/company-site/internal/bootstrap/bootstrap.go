package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/examples/company-site/internal/httpapi"
)

// Run wires dependencies explicitly. This function is the composition root of
// the example: every dependency is created here and passed down, nothing is
// resolved from globals.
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
		DSN:            dsn.Reveal(),
		MaxConns:       cfg.Postgres.MaxConns,
		MinConns:       cfg.Postgres.MinConns,
		ConnectTimeout: cfg.Postgres.ConnectTimeout,
	})
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	defer pool.Close()

	// The bus is ready for module events; the example has no subscribers yet.
	bus := events.NewBus(log)
	_ = bus

	router, err := httpapi.NewRouter(cfg, log, pool)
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

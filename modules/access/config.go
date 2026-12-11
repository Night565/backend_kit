package access

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
)

type Config struct {
	DB           *pgxpool.Pool
	Logger       *slog.Logger
	Clock        clock.Clock
	CSRF         CSRFConfig
	MaxBodyBytes int64
	Auditor      Auditor
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

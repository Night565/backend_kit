package auth

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
)

type Config struct {
	DB            *pgxpool.Pool
	Logger        *slog.Logger
	Clock         clock.Clock
	Registration  RegistrationMode
	SessionTTL    time.Duration
	IdleTTL       time.Duration
	MaxSessions   int
	BcryptCost    int
	Cookie        CookieConfig
	CSRF          CSRFConfig
	RateLimit     RateLimitConfig
	MaxBodyBytes  int64
	PasswordReset PasswordResetConfig
}

type PasswordResetConfig struct {
	Enabled   bool
	TTL       time.Duration
	Retention time.Duration
	Notifier  PasswordResetNotifier
}

type RegistrationMode string

const (
	RegistrationClosed RegistrationMode = "closed"
	RegistrationOpen   RegistrationMode = "open"
)

type CookieConfig struct {
	Name     string
	Domain   string
	Secure   bool
	SameSite http.SameSite
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

type RateLimitRule struct {
	PerMinute int
	Burst     int
}

type RateLimitConfig struct {
	Disable        bool
	Limiter        httpx.RateLimiter
	LimiterFactory httpx.RateLimiterFactory
	Register       RateLimitRule
	Login          RateLimitRule
	PasswordChange RateLimitRule
	PasswordForgot RateLimitRule
	PasswordReset  RateLimitRule
}

type CleanupConfig struct {
	DB        *pgxpool.Pool
	Logger    *slog.Logger
	Clock     clock.Clock
	Retention time.Duration
}

type CleanupOptions struct {
	Batch     int
	Retention time.Duration
}

type CleanupResult struct {
	PasswordResets int
	Sessions       int
}

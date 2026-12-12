package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth/internal/application"
)

type Service interface {
	Register(context.Context, application.RegisterInput) (application.AuthResult, error)
	Login(context.Context, application.LoginInput) (application.AuthResult, error)
	Authenticate(context.Context, string) (application.AuthResult, error)
	Logout(context.Context, string) error
	LogoutAll(context.Context, uuid.UUID) error
	ChangePassword(context.Context, application.ChangePasswordInput) error
	RequestPasswordReset(context.Context, application.RequestPasswordResetInput) error
	ResetPassword(context.Context, application.ResetPasswordInput) error
	ListSessions(context.Context, uuid.UUID, uuid.UUID) ([]application.SessionInfo, error)
	RevokeSession(context.Context, uuid.UUID, uuid.UUID) error
}

type Config struct {
	Service              Service
	Clock                clock.Clock
	Cookie               CookieConfig
	CSRF                 CSRFConfig
	RateLimit            RateLimitConfig
	SessionTTL           time.Duration
	MaxBodyBytes         int64
	PasswordResetEnabled bool
}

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

var _ Service = (*application.Service)(nil)

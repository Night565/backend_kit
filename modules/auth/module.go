package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/auth/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/auth/internal/adapters/password"
	"github.com/Night565/backend_kit/modules/auth/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/auth/internal/adapters/token"
	"github.com/Night565/backend_kit/modules/auth/internal/application"
)

const (
	defaultBcryptCost = 12
	minBcryptCost     = 10
	maxBcryptCost     = 14
	defaultMaxBody    = 8 << 10

	defaultRegisterPerMinute       = 3
	defaultRegisterBurst           = 3
	defaultLoginPerMinute          = 5
	defaultLoginBurst              = 5
	defaultPasswordChangePerMinute = 3
	defaultPasswordChangeBurst     = 3
)

type Module struct {
	service *application.Service
	handler *httpapi.Handler
	log     *slog.Logger
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("auth: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	openRegistration, err := parseRegistrationMode(cfg.Registration)
	if err != nil {
		return nil, err
	}

	if cfg.SessionTTL < 0 {
		return nil, fmt.Errorf("auth: session TTL must not be negative")
	}
	if cfg.SessionTTL == 0 {
		cfg.SessionTTL = application.DefaultSessionTTL
	}
	if cfg.IdleTTL < 0 {
		return nil, fmt.Errorf("auth: idle TTL must not be negative")
	}
	if cfg.IdleTTL == 0 {
		cfg.IdleTTL = application.DefaultIdleTTL
	}

	if cfg.BcryptCost == 0 {
		cfg.BcryptCost = defaultBcryptCost
	}
	if cfg.BcryptCost < minBcryptCost || cfg.BcryptCost > maxBcryptCost {
		return nil, fmt.Errorf("auth: bcrypt cost must be between %d and %d", minBcryptCost, maxBcryptCost)
	}

	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("auth: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = defaultMaxBody
	}

	cookie, csrf := normalizeBrowserConfig(cfg.Cookie, cfg.CSRF)
	rateLimit, err := normalizeRateLimit(cfg.RateLimit)
	if err != nil {
		return nil, err
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}
	hasher, err := password.NewBcrypt(cfg.BcryptCost)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}

	service, err := application.New(application.Config{
		Store:            store,
		Hasher:           hasher,
		Tokens:           token.New(),
		Clock:            cfg.Clock,
		Auditor:          audit.New(cfg.Logger),
		SessionTTL:       cfg.SessionTTL,
		IdleTTL:          cfg.IdleTTL,
		RegistrationOpen: openRegistration,
	})
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service:      service,
		Clock:        cfg.Clock,
		Cookie:       cookie,
		CSRF:         csrf,
		RateLimit:    rateLimit,
		SessionTTL:   cfg.SessionTTL,
		MaxBodyBytes: cfg.MaxBodyBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}

	return &Module{
		service: service,
		handler: handler,
		log:     cfg.Logger,
	}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

func (m *Module) Middleware(next http.Handler) http.Handler {
	return m.handler.Middleware(next)
}

func (m *Module) RequireAuth(next http.Handler) http.Handler {
	return m.handler.RequireAuth(next)
}

func parseRegistrationMode(mode RegistrationMode) (bool, error) {
	switch mode {
	case "", RegistrationClosed:
		return false, nil
	case RegistrationOpen:
		return true, nil
	default:
		return false, fmt.Errorf("auth: invalid registration mode %q", mode)
	}
}

func normalizeBrowserConfig(cookie CookieConfig, csrf CSRFConfig) (httpapi.CookieConfig, httpapi.CSRFConfig) {
	if cookie.Name == "" {
		if cookie.Secure && cookie.Domain == "" {
			cookie.Name = "__Host-auth_session"
		} else {
			cookie.Name = "auth_session"
		}
	}

	csrf.Secure = csrf.Secure || cookie.Secure
	if csrf.Domain == "" {
		csrf.Domain = cookie.Domain
	}
	if !csrf.Disable && csrf.CookieName == "" {
		if csrf.Secure && csrf.Domain == "" {
			csrf.CookieName = "__Host-csrf_token"
		} else {
			csrf.CookieName = "csrf_token"
		}
	}

	return httpapi.CookieConfig{
			Name:     cookie.Name,
			Domain:   cookie.Domain,
			Secure:   cookie.Secure,
			SameSite: cookie.SameSite,
		}, httpapi.CSRFConfig{
			Disable:    csrf.Disable,
			CookieName: csrf.CookieName,
			HeaderName: csrf.HeaderName,
			Domain:     csrf.Domain,
			Secure:     csrf.Secure,
			MaxAge:     csrf.MaxAge,
		}
}

func normalizeRateLimit(cfg RateLimitConfig) (httpapi.RateLimitConfig, error) {
	register, err := normalizeRule(cfg.Register, defaultRegisterPerMinute, defaultRegisterBurst)
	if err != nil {
		return httpapi.RateLimitConfig{}, fmt.Errorf("auth: register rate limit: %w", err)
	}
	login, err := normalizeRule(cfg.Login, defaultLoginPerMinute, defaultLoginBurst)
	if err != nil {
		return httpapi.RateLimitConfig{}, fmt.Errorf("auth: login rate limit: %w", err)
	}
	passwordChange, err := normalizeRule(cfg.PasswordChange, defaultPasswordChangePerMinute, defaultPasswordChangeBurst)
	if err != nil {
		return httpapi.RateLimitConfig{}, fmt.Errorf("auth: password change rate limit: %w", err)
	}

	return httpapi.RateLimitConfig{
		Disable:        cfg.Disable,
		Limiter:        cfg.Limiter,
		Register:       register,
		Login:          login,
		PasswordChange: passwordChange,
	}, nil
}

func normalizeRule(rule RateLimitRule, perMinute, burst int) (httpapi.RateLimitRule, error) {
	if rule.PerMinute < 0 || rule.Burst < 0 {
		return httpapi.RateLimitRule{}, fmt.Errorf("rate and burst must not be negative")
	}
	if rule.PerMinute == 0 {
		rule.PerMinute = perMinute
	}
	if rule.Burst == 0 {
		rule.Burst = burst
	}
	return httpapi.RateLimitRule{PerMinute: rule.PerMinute, Burst: rule.Burst}, nil
}

func (m *Module) AuthenticateToken(ctx context.Context, rawToken string) (Identity, error) {
	result, err := m.service.Authenticate(m.withLogger(ctx), rawToken)
	if err != nil {
		return Identity{}, err
	}
	return identityFromDomain(result.User, result.Session), nil
}

func (m *Module) withLogger(ctx context.Context) context.Context {
	if logger.RequestID(ctx) != "" {
		return ctx
	}
	return logger.WithLogger(ctx, m.log)
}

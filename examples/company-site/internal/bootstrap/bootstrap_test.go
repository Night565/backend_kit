package bootstrap

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/notifications"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
)

func TestNewRateLimiterMemory(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.RateLimit.Rate = 1
	cfg.RateLimit.Burst = 1

	limiter, closeLimiter, err := newRateLimiter(cfg)
	if err != nil {
		t.Fatalf("newRateLimiter: %v", err)
	}
	defer closeLimiter()

	ctx := context.Background()
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || !allowed {
		t.Fatalf("first Allow = %v, %v", allowed, err)
	}
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || allowed {
		t.Fatalf("second Allow = %v, %v", allowed, err)
	}
}

func TestNewRateLimiterDefaults(t *testing.T) {
	limiter, closeLimiter, err := newRateLimiter(&appconfig.Config{})
	if err != nil {
		t.Fatalf("newRateLimiter: %v", err)
	}
	defer closeLimiter()

	if allowed, _, err := limiter.Allow(context.Background(), "client"); err != nil || !allowed {
		t.Fatalf("Allow = %v, %v", allowed, err)
	}
}

func TestNewRateLimiterRedis(t *testing.T) {
	server := miniredis.RunT(t)

	cfg := &appconfig.Config{}
	cfg.RateLimit.RedisAddr = server.Addr()
	cfg.RateLimit.Prefix = "test"
	cfg.RateLimit.Rate = 1
	cfg.RateLimit.Burst = 1

	limiter, closeLimiter, err := newRateLimiter(cfg)
	if err != nil {
		t.Fatalf("newRateLimiter: %v", err)
	}
	defer closeLimiter()

	ctx := context.Background()
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || !allowed {
		t.Fatalf("first Allow = %v, %v", allowed, err)
	}
	if allowed, _, err := limiter.Allow(ctx, "client"); err != nil || allowed {
		t.Fatalf("second Allow = %v, %v", allowed, err)
	}
}

func TestLimiterProviderSharesRedisBackend(t *testing.T) {
	server := miniredis.RunT(t)

	cfg := &appconfig.Config{}
	cfg.RateLimit.RedisAddr = server.Addr()
	cfg.RateLimit.Prefix = "test"

	provider, err := newLimiterProvider(cfg)
	if err != nil {
		t.Fatalf("newLimiterProvider: %v", err)
	}
	defer provider.Close()

	first, err := provider.Module("auth", 1, 1)
	if err != nil {
		t.Fatalf("first limiter: %v", err)
	}
	second, err := provider.Module("auth", 1, 1)
	if err != nil {
		t.Fatalf("second limiter: %v", err)
	}

	ctx := context.Background()
	if allowed, _, err := first.Allow(ctx, "client"); err != nil || !allowed {
		t.Fatalf("first Allow = %v, %v", allowed, err)
	}
	if allowed, _, err := second.Allow(ctx, "client"); err != nil || allowed {
		t.Fatalf("second Allow = %v, %v, want shared budget to reject", allowed, err)
	}
}

func TestNewAuthModule(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Auth.Registration = "open"
	cfg.Auth.BcryptCost = 10
	cfg.Auth.RateLimit.Disable = true

	module, err := NewAuthModule(cfg, logger.Nop(), lazyPool(t), clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)), nil, nil)
	if err != nil {
		t.Fatalf("NewAuthModule: %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
}

func TestNewNotificationsModuleDisabled(t *testing.T) {
	module, err := NewNotificationsModule(&appconfig.Config{}, logger.Nop(), lazyPool(t), nil, nil, nil)
	if err != nil {
		t.Fatalf("NewNotificationsModule: %v", err)
	}
	if module != nil {
		t.Fatal("module must be nil when notifications are disabled")
	}
}

func TestNewNotificationsModuleEnabled(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Notifications.Enabled = true
	cfg.Notifications.From = "no-reply@example.com"
	cfg.Notifications.SMTP.Host = "127.0.0.1"
	cfg.Notifications.SMTP.Port = 1025
	cfg.Notifications.SMTP.TLS = "none"
	cfg.Auth.CSRF.Disable = true

	pool := lazyPool(t)
	clk := clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	accessModule, err := NewAccessModule(cfg, logger.Nop(), pool, clk)
	if err != nil {
		t.Fatalf("NewAccessModule: %v", err)
	}

	module, err := NewNotificationsModule(cfg, logger.Nop(), pool, clk, accessModule, nil)
	if err != nil {
		t.Fatalf("NewNotificationsModule: %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
	if err := module.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

type orderEvent struct{}

func (orderEvent) EventName() string { return "orders.order.placed" }

func TestNotificationsSubscribesOrdersEvents(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Notifications.Enabled = true
	cfg.Notifications.From = "no-reply@example.com"
	cfg.Notifications.SMTP.Host = "127.0.0.1"
	cfg.Notifications.SMTP.Port = 1025
	cfg.Notifications.SMTP.TLS = "none"
	cfg.Auth.CSRF.Disable = true

	pool := lazyPool(t)
	clk := clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	accessModule, err := NewAccessModule(cfg, logger.Nop(), pool, clk)
	if err != nil {
		t.Fatalf("NewAccessModule: %v", err)
	}
	bus := events.NewBus(logger.Nop())
	module, err := NewNotificationsModule(cfg, logger.Nop(), pool, clk, accessModule, bus)
	if err != nil {
		t.Fatalf("NewNotificationsModule: %v", err)
	}
	if module == nil {
		t.Fatal("module must be created")
	}
	defer func() { _ = module.Close() }()

	if err := bus.Publish(context.Background(), orderEvent{}); err == nil {
		t.Fatal("orders event was not delivered to notifications")
	}
}

type fakeEnqueuer struct {
	request notifications.EnqueueRequest
}

func (f *fakeEnqueuer) SendDirect(_ context.Context, request notifications.EnqueueRequest) error {
	f.request = request
	return nil
}

func TestPasswordResetNotifier(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Auth.PasswordReset.Enabled = true
	cfg.Auth.PasswordReset.ResetURL = "https://example.com/reset?locale=ru"
	cfg.Auth.PasswordReset.TemplateKey = ""

	enqueuer := &fakeEnqueuer{}
	notifier, err := newPasswordResetNotifier(cfg, enqueuer)
	if err != nil {
		t.Fatalf("newPasswordResetNotifier: %v", err)
	}

	event := auth.PasswordResetEvent{
		UserID:    uuid.New(),
		Email:     "user@example.com",
		Token:     "reset-token",
		ExpiresAt: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
	}
	if err := notifier.PasswordResetRequested(context.Background(), event); err != nil {
		t.Fatalf("PasswordResetRequested: %v", err)
	}
	if enqueuer.request.TemplateKey != defaultPasswordResetTemplate {
		t.Fatalf("template key = %q", enqueuer.request.TemplateKey)
	}
	if enqueuer.request.EventName != "auth.password_reset.requested" {
		t.Fatalf("event = %q", enqueuer.request.EventName)
	}
	if len(enqueuer.request.To) != 1 || enqueuer.request.To[0].Email != event.Email {
		t.Fatalf("to = %+v", enqueuer.request.To)
	}
	link, _ := enqueuer.request.Data["reset_url"].(string)
	if link != "https://example.com/reset?locale=ru&token=reset-token" {
		t.Fatalf("reset_url = %q", link)
	}
}

func TestPasswordResetNotifierValidation(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Auth.PasswordReset.Enabled = true
	if _, err := newPasswordResetNotifier(cfg, nil); err == nil {
		t.Fatal("notifications module is required")
	}

	cfg.Auth.PasswordReset.ResetURL = "relative"
	if _, err := newPasswordResetNotifier(cfg, &fakeEnqueuer{}); err == nil {
		t.Fatal("absolute URL is required")
	}

	cfg.Auth.PasswordReset.Enabled = false
	notifier, err := newPasswordResetNotifier(cfg, nil)
	if err != nil || notifier != nil {
		t.Fatalf("disabled notifier = %+v, %v", notifier, err)
	}
}

func lazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), "postgres://user:pass@127.0.0.1:1/db?sslmode=disable")
	if err != nil {
		t.Fatalf("create lazy pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

package bootstrap

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/forms"
	"github.com/Night565/backend_kit/modules/notifications"
	"github.com/Night565/backend_kit/modules/orders"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func NewNotificationsModule(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, clk clock.Clock, accessModule *access.Module, bus *events.Bus) (*notifications.Module, error) {
	if !cfg.Notifications.Enabled {
		return nil, nil
	}
	if clk == nil {
		clk = clock.New()
	}

	password, err := cfg.SMTPPassword()
	if err != nil {
		return nil, fmt.Errorf("notifications password: %w", err)
	}

	var subscriptionEvents []string
	if bus != nil {
		subscriptionEvents = []string{
			forms.EventSubmissionCreated,
			orders.EventPlaced,
			orders.EventStatusChanged,
			orders.EventPaymentChanged,
		}
	}

	module, err := notifications.New(notifications.Config{
		DB:       pool,
		Logger:   log,
		Clock:    clk,
		Access:   accessModule,
		Bus:      bus,
		Events:   subscriptionEvents,
		From:     cfg.Notifications.From,
		FromName: cfg.Notifications.FromName,
		SMTP: notifications.SMTPConfig{
			Host:     cfg.Notifications.SMTP.Host,
			Port:     cfg.Notifications.SMTP.Port,
			TLS:      cfg.Notifications.SMTP.TLS,
			Username: cfg.Notifications.SMTP.Username,
			Password: password,
			Hello:    cfg.Notifications.SMTP.Hello,
			Timeout:  cfg.Notifications.SMTP.Timeout,
		},
		Worker: notifications.WorkerConfig{
			Disable:         cfg.Notifications.Worker.Disable,
			PollInterval:    cfg.Notifications.Worker.PollInterval,
			BatchSize:       cfg.Notifications.Worker.BatchSize,
			MaxAttempts:     cfg.Notifications.Worker.MaxAttempts,
			Lease:           cfg.Notifications.Worker.Lease,
			BackoffBase:     cfg.Notifications.Worker.BackoffBase,
			BackoffMax:      cfg.Notifications.Worker.BackoffMax,
			ShutdownTimeout: cfg.Notifications.Worker.ShutdownTimeout,
		},
		CSRF: notifications.CSRFConfig{
			Disable: cfg.Auth.CSRF.Disable,
			Secure:  cfg.Auth.Cookie.Secure,
			Domain:  cfg.Auth.Cookie.Domain,
		},
		MaxBodyBytes: cfg.Notifications.MaxBodyBytes,
		Retention:    cfg.Notifications.Retention,
	})
	if err != nil {
		return nil, fmt.Errorf("notifications module: %w", err)
	}
	return module, nil
}

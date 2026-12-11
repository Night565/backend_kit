package bootstrap

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/notifications"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
)

const defaultPasswordResetTemplate = "auth.password_reset"

type notificationEnqueuer interface {
	Enqueue(ctx context.Context, req notifications.EnqueueRequest) ([]uuid.UUID, error)
}

type passwordResetNotifier struct {
	notifications notificationEnqueuer
	templateKey   string
	resetURL      *url.URL
}

func newPasswordResetNotifier(cfg *appconfig.Config, module notificationEnqueuer) (*passwordResetNotifier, error) {
	if !cfg.Auth.PasswordReset.Enabled {
		return nil, nil
	}
	if module == nil {
		return nil, fmt.Errorf("password reset requires the notifications module")
	}
	if module == (*notifications.Module)(nil) {
		return nil, fmt.Errorf("password reset requires the notifications module")
	}

	templateKey := strings.TrimSpace(cfg.Auth.PasswordReset.TemplateKey)
	if templateKey == "" {
		templateKey = defaultPasswordResetTemplate
	}

	rawURL := strings.TrimSpace(cfg.Auth.PasswordReset.ResetURL)
	if rawURL == "" {
		return nil, fmt.Errorf("password reset URL is required")
	}
	resetURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse password reset URL: %w", err)
	}
	if resetURL.Scheme != "http" && resetURL.Scheme != "https" {
		return nil, fmt.Errorf("password reset URL must use http or https")
	}
	if resetURL.Host == "" {
		return nil, fmt.Errorf("password reset URL must be absolute")
	}

	return &passwordResetNotifier{
		notifications: module,
		templateKey:   templateKey,
		resetURL:      resetURL,
	}, nil
}

func (n *passwordResetNotifier) PasswordResetRequested(ctx context.Context, event auth.PasswordResetEvent) error {
	link := *n.resetURL
	query := link.Query()
	query.Set("token", event.Token)
	link.RawQuery = query.Encode()

	_, err := n.notifications.Enqueue(ctx, notifications.EnqueueRequest{
		TemplateKey: n.templateKey,
		To:          []notifications.Address{{Email: event.Email}},
		EventName:   "auth.password_reset.requested",
		Data: map[string]any{
			"user_id":    event.UserID.String(),
			"email":      event.Email,
			"token":      event.Token,
			"expires_at": event.ExpiresAt.UTC().Format(time.RFC3339),
			"reset_url":  link.String(),
		},
	})
	return err
}

var _ auth.PasswordResetNotifier = (*passwordResetNotifier)(nil)

package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/notifications/internal/application"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type Service interface {
	CreateTemplate(ctx context.Context, in application.CreateTemplateInput) (domain.Template, error)
	UpdateTemplate(ctx context.Context, in application.UpdateTemplateInput) (domain.Template, error)
	DeleteTemplate(ctx context.Context, in application.DeleteTemplateInput) error
	GetTemplate(ctx context.Context, id uuid.UUID) (domain.Template, error)
	ListTemplates(ctx context.Context, in application.ListTemplatesInput) (application.ListTemplatesResult, error)
	PreviewTemplate(ctx context.Context, in application.PreviewTemplateInput) (domain.Rendered, error)
	TestTemplate(ctx context.Context, in application.TestTemplateInput) ([]uuid.UUID, error)

	CreateRule(ctx context.Context, in application.CreateRuleInput) (domain.Rule, error)
	UpdateRule(ctx context.Context, in application.UpdateRuleInput) (domain.Rule, error)
	DeleteRule(ctx context.Context, in application.DeleteRuleInput) error
	GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error)
	ListRules(ctx context.Context, in application.ListRulesInput) (application.ListRulesResult, error)

	ListDeliveries(ctx context.Context, in application.ListDeliveriesInput) (application.ListDeliveriesResult, error)
	GetDelivery(ctx context.Context, id uuid.UUID) (domain.Delivery, error)
	RetryDelivery(ctx context.Context, in application.RetryDeliveryInput) (domain.Delivery, error)
}

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

type Config struct {
	Service      Service
	Access       Authorizer
	Identity     IdentityFunc
	CSRF         CSRFConfig
	MaxBodyBytes int64
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

var _ Service = (*application.Service)(nil)

func (c Config) validate() error {
	if c.Service == nil {
		return fmt.Errorf("httpapi: service is required")
	}
	if c.Access == nil {
		return fmt.Errorf("httpapi: authorizer is required")
	}
	if c.MaxBodyBytes <= 0 {
		return fmt.Errorf("httpapi: max body bytes must be positive")
	}
	return nil
}

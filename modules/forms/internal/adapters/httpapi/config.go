package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/forms/internal/application"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

type Service interface {
	CreateForm(ctx context.Context, in application.CreateFormInput) (domain.Form, error)
	UpdateForm(ctx context.Context, in application.UpdateFormInput) (domain.Form, error)
	ArchiveForm(ctx context.Context, in application.ArchiveFormInput) error
	ListForms(ctx context.Context, in application.ListFormsInput) (application.ListFormsResult, error)
	GetForm(ctx context.Context, id uuid.UUID) (domain.Form, error)
	GetPublicForm(ctx context.Context, slug string) (domain.Form, error)
	Submit(ctx context.Context, in application.SubmitInput) (domain.Submission, error)
	ListSubmissions(ctx context.Context, in application.ListSubmissionsInput) (application.ListSubmissionsResult, error)
	GetSubmission(ctx context.Context, formID, submissionID uuid.UUID) (domain.Submission, error)
	UpdateSubmissionStatus(ctx context.Context, in application.UpdateSubmissionStatusInput) (domain.Submission, error)
	DeleteSubmission(ctx context.Context, in application.DeleteSubmissionInput) error
}

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

type Config struct {
	Service            Service
	Access             Authorizer
	Identity           IdentityFunc
	CSRF               CSRFConfig
	RateLimit          RateLimitConfig
	MaxBodyBytes       int64
	PublicMaxBodyBytes int64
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
	FailClosed     bool
	Limiter        httpx.RateLimiter
	LimiterFactory httpx.RateLimiterFactory
	Submit         RateLimitRule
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
	if c.PublicMaxBodyBytes <= 0 {
		return fmt.Errorf("httpapi: public max body bytes must be positive")
	}
	if c.PublicMaxBodyBytes > c.MaxBodyBytes {
		return fmt.Errorf("httpapi: public max body bytes must not exceed max body bytes")
	}
	return nil
}

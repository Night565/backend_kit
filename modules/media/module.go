package media

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/imageproc"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/localstore"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/media/internal/application"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

type Module struct {
	service *application.Service
	cleaner *application.Cleaner
	handler *httpapi.Handler
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("media: database pool is required")
	}
	if cfg.Access == nil {
		return nil, fmt.Errorf("media: authorizer is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	if cfg.MaxUploadBytes < 0 {
		return nil, fmt.Errorf("media: max upload bytes must not be negative")
	}
	if cfg.MaxUploadBytes == 0 {
		cfg.MaxUploadBytes = DefaultMaxUploadBytes
	}
	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("media: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.MaxBodyBytes < cfg.MaxUploadBytes {
		return nil, fmt.Errorf("media: max body bytes must cover max upload bytes")
	}
	if cfg.MaxPixels < 0 {
		return nil, fmt.Errorf("media: max pixels must not be negative")
	}
	if cfg.MaxPixels == 0 {
		cfg.MaxPixels = DefaultMaxPixels
	}
	if cfg.MaxConcurrent < 0 {
		return nil, fmt.Errorf("media: max concurrent must not be negative")
	}
	if cfg.MaxConcurrent == 0 {
		cfg.MaxConcurrent = DefaultMaxConcurrent
	}
	if cfg.Retention < 0 {
		return nil, fmt.Errorf("media: retention must not be negative")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}

	baseURL, err := normalizeBaseURL(cfg.PublicBaseURL)
	if err != nil {
		return nil, err
	}
	cfg.PublicBaseURL = baseURL

	variants := cfg.Variants
	if len(variants) == 0 {
		variants = DefaultVariantSpecs()
	}
	domainVariants := make([]domain.VariantSpec, 0, len(variants))
	for _, variant := range variants {
		domainVariants = append(domainVariants, domain.VariantSpec{
			Name:     variant.Name,
			LongEdge: variant.LongEdge,
		})
	}
	if err := domain.ValidateVariantSpecs(domainVariants); err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	blobs, err := newBlobStore(cfg)
	if err != nil {
		return nil, err
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	processor, err := imageproc.New(imageproc.Config{
		AllowedTypes: cfg.AllowedTypes,
		Variants:     domainVariants,
		MaxPixels:    cfg.MaxPixels,
		MaxDimension: DefaultMaxDimension,
	})
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	auditor := ports.Auditor(audit.New(cfg.Logger))
	if cfg.Auditor != nil {
		auditor = publicAuditor{auditor: cfg.Auditor}
	}

	service, err := application.New(application.Config{
		Store:          store,
		Blobs:          blobs,
		Processor:      processor,
		Clock:          cfg.Clock,
		Logger:         cfg.Logger,
		Auditor:        auditor,
		MaxUploadBytes: cfg.MaxUploadBytes,
		MaxConcurrent:  cfg.MaxConcurrent,
		Retention:      cfg.Retention,
	})
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:     store,
		Blobs:     blobs,
		Clock:     cfg.Clock,
		Logger:    cfg.Logger,
		Retention: cfg.Retention,
	})
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service:       service,
		Access:        cfg.Access,
		Identity:      auth.IdentityFromContext,
		PublicBaseURL: cfg.PublicBaseURL,
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		RateLimit: httpapi.RateLimitConfig{
			Disable:        cfg.RateLimit.Disable,
			Limiter:        cfg.RateLimit.Limiter,
			LimiterFactory: cfg.RateLimit.LimiterFactory,
			Upload: httpapi.RateLimitRule{
				PerMinute: cfg.RateLimit.Upload.PerMinute,
				Burst:     cfg.RateLimit.Upload.Burst,
			},
		},
		MaxBodyBytes:   cfg.MaxBodyBytes,
		MaxUploadBytes: cfg.MaxUploadBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	return &Module{
		service: service,
		cleaner: cleaner,
		handler: handler,
	}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

func (m *Module) Cleanup(ctx context.Context, opts CleanupOptions) (CleanupResult, error) {
	result, err := m.cleaner.Run(ctx, application.CleanupOptions{
		Batch:     opts.Batch,
		Retention: opts.Retention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		Intents: result.Intents,
		Assets:  result.Assets,
		Blobs:   result.Blobs,
	}, nil
}

func newBlobStore(cfg Config) (ports.BlobStore, error) {
	if cfg.Storage != nil {
		return cfg.Storage, nil
	}
	if strings.TrimSpace(cfg.StorageDir) == "" {
		return nil, fmt.Errorf("media: storage directory or blob store is required")
	}
	store, err := localstore.New(cfg.StorageDir)
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}
	return store, nil
}

func normalizeBaseURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("media: invalid public base URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("media: public base URL must use http or https")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("media: public base URL must have a host")
	}
	if parsed.User != nil {
		return "", fmt.Errorf("media: public base URL must not contain credentials")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("media: public base URL must not contain query or fragment")
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

type publicAuditor struct {
	auditor Auditor
}

func (a publicAuditor) Record(ctx context.Context, event ports.AuditEvent) {
	a.auditor.Record(ctx, AuditEvent{
		Action:     event.Action,
		Outcome:    event.Outcome,
		ActorID:    event.ActorID,
		AssetID:    event.AssetID,
		Version:    event.Version,
		Visibility: event.Visibility,
	})
}

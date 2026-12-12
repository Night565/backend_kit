package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/catalog/internal/application"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type Service interface {
	CreateCategory(ctx context.Context, in application.CreateCategoryInput) (domain.Category, error)
	UpdateCategory(ctx context.Context, in application.UpdateCategoryInput) (domain.Category, error)
	GetCategory(ctx context.Context, id uuid.UUID) (domain.Category, error)
	ListCategories(ctx context.Context, in application.ListCategoriesInput) ([]domain.Category, error)
	ArchiveCategory(ctx context.Context, in application.ArchiveCategoryInput) error
	UnarchiveCategory(ctx context.Context, in application.UnarchiveCategoryInput) (domain.Category, error)
	PublicCategoryTree(ctx context.Context) ([]ports.CategoryNode, error)
	GetPublicCategory(ctx context.Context, slug string) (ports.PublicCategory, error)

	CreateProduct(ctx context.Context, in application.CreateProductInput) (domain.Product, error)
	UpdateProduct(ctx context.Context, in application.UpdateProductInput) (domain.Product, error)
	GetProduct(ctx context.Context, id uuid.UUID) (domain.Product, error)
	ListProducts(ctx context.Context, in application.ListProductsInput) (application.ProductListResult, error)
	PublishProduct(ctx context.Context, in application.PublishProductInput) (domain.Product, error)
	UnpublishProduct(ctx context.Context, in application.UnpublishProductInput) (domain.Product, error)
	ArchiveProduct(ctx context.Context, in application.ArchiveProductInput) error
	UnarchiveProduct(ctx context.Context, in application.UnarchiveProductInput) (domain.Product, error)
	GetPublicProduct(ctx context.Context, slug string) (domain.Product, error)

	SitemapRefs(ctx context.Context, in application.SitemapRefsInput) (application.SitemapRefsResult, error)
	Schema() domain.Schema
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
	Clock        clock.Clock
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

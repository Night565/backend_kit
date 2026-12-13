package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/httpx/prommetrics"

	"github.com/Night565/backend_kit/templates/company-site/api"
	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

type Modules struct {
	AuthHandler           http.Handler
	AuthMiddleware        func(http.Handler) http.Handler
	AccessHandler         http.Handler
	MediaHandler          http.Handler
	FormsHandler          http.Handler
	ContentHandler        http.Handler
	CatalogHandler        http.Handler
	CartHandler           http.Handler
	OrdersHandler         http.Handler
	SEOHandler            http.Handler
	SEOSitemapHandler     http.Handler
	SEORobotsHandler      http.Handler
	SEORedirectMiddleware func(http.Handler) http.Handler
	NotificationsHandler  http.Handler
}

func NewRouter(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool, metrics *prommetrics.Metrics, limiter httpx.RateLimiter, modules Modules) (http.Handler, error) {
	proxies, err := trustedProxies(cfg.App.TrustedProxies)
	if err != nil {
		return nil, err
	}

	router := chi.NewRouter()
	router.Use(httpx.RequestID(log))
	router.Use(httpx.RealIP(httpx.RealIPConfig{TrustedProxies: proxies}))
	if metrics != nil {
		router.Use(httpx.MetricsMiddleware(httpx.MetricsConfig{
			Metrics:   metrics,
			RouteFunc: chiRoute,
		}))
	}
	router.Use(httpx.AccessLog(log))
	router.Use(httpx.Recover(log))
	router.Use(httpx.Timeout(15 * time.Second))
	bodyLimit := cfg.App.MaxBodyBytes
	if bodyLimit <= 0 {
		bodyLimit = httpx.DefaultMaxBodyBytes
	}
	router.Use(httpx.MaxBodyBytes(bodyLimit))
	router.Use(httpx.SecurityHeaders())

	if len(cfg.CORS.AllowedOrigins) > 0 {
		cors, err := httpx.CORS(httpx.CORSConfig{
			AllowedOrigins:   cfg.CORS.AllowedOrigins,
			AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-Id", "X-CSRF-Token", "Idempotency-Key", "If-Match", "If-None-Match"},
			ExposedHeaders:   []string{"X-Request-Id", "ETag", "Content-Disposition", "Content-Range", "Accept-Ranges", "Retry-After", "Idempotent-Replayed"},
			AllowCredentials: cfg.CORS.AllowCredentials,
			MaxAge:           10 * time.Minute,
		})
		if err != nil {
			return nil, err
		}
		router.Use(cors)
	}
	if modules.SEORedirectMiddleware != nil {
		router.Use(modules.SEORedirectMiddleware)
	}
	if modules.AuthMiddleware != nil {
		router.Use(modules.AuthMiddleware)
	}

	if metrics != nil {
		metricsToken, err := cfg.MetricsToken()
		if err != nil {
			return nil, fmt.Errorf("httpapi: metrics token: %w", err)
		}
		if metricsToken.IsSet() {
			guard, err := httpx.BearerAuth(metricsToken.Reveal())
			if err != nil {
				return nil, err
			}
			router.With(guard).Get("/metrics", metrics.Handler().ServeHTTP)
		}
	}
	router.Get("/openapi.yaml", openAPISpecHandler)
	if modules.SEOSitemapHandler != nil {
		router.Method(http.MethodGet, "/sitemap.xml", modules.SEOSitemapHandler)
		router.Method(http.MethodGet, "/sitemap-{part}.xml", modules.SEOSitemapHandler)
	}
	if modules.SEORobotsHandler != nil {
		router.Method(http.MethodGet, "/robots.txt", modules.SEORobotsHandler)
	}

	readinessToken, err := cfg.ReadinessToken()
	if err != nil {
		return nil, fmt.Errorf("httpapi: readiness token: %w", err)
	}
	healthConfig := httpx.HealthConfig{
		CacheTTL:     2 * time.Second,
		DisableReady: !readinessToken.IsSet(),
	}
	if readinessToken.IsSet() {
		guard, err := httpx.BearerAuth(readinessToken.Reveal())
		if err != nil {
			return nil, err
		}
		healthConfig.ReadyAuth = guard
	}
	router.Mount("/", httpx.HealthWithConfig(healthConfig, httpx.Check{
		Name:    "postgres",
		Timeout: 2 * time.Second,
		Check:   func(ctx context.Context) error { return database.Ping(ctx, pool, 2*time.Second) },
	}))
	router.NotFound(httpx.NotFound)
	router.MethodNotAllowed(httpx.MethodNotAllowedFor(router))

	var rateLimitMiddleware func(http.Handler) http.Handler
	if limiter != nil {
		rateLimitConfig := httpx.RateLimitMiddlewareConfig{FailOpen: true}
		if metrics != nil {
			rateLimitConfig.Observe = metrics.ObserveRateLimit
		}
		middleware, err := httpx.RateLimitWith(limiter, rateLimitConfig)
		if err != nil {
			return nil, err
		}
		rateLimitMiddleware = middleware
	}

	router.Route("/api/v1", func(r chi.Router) {
		if rateLimitMiddleware != nil {
			r.Use(rateLimitMiddleware)
		}
		if modules.AuthHandler != nil {
			r.Mount("/auth", modules.AuthHandler)
		}
		if modules.AccessHandler != nil {
			r.Mount("/access", modules.AccessHandler)
		}
		if modules.MediaHandler != nil {
			r.Mount("/media", modules.MediaHandler)
		}
		if modules.FormsHandler != nil {
			r.Mount("/forms", modules.FormsHandler)
		}
		if modules.ContentHandler != nil {
			r.Mount("/content", modules.ContentHandler)
		}
		if modules.CatalogHandler != nil {
			r.Mount("/catalog", modules.CatalogHandler)
		}
		if modules.CartHandler != nil {
			r.Mount("/cart", modules.CartHandler)
		}
		if modules.OrdersHandler != nil {
			r.Mount("/orders", modules.OrdersHandler)
		}
		if modules.SEOHandler != nil {
			r.Mount("/seo", modules.SEOHandler)
		}
		if modules.NotificationsHandler != nil {
			r.Mount("/notifications", modules.NotificationsHandler)
		}
		r.Get("/ping", pingHandler)
		r.Get("/demo/items", listDemoItems(pool))
	})

	return router, nil
}

func pingHandler(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "pong"})
}

func openAPISpecHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(api.Spec)
}

func chiRoute(r *http.Request) string {
	if routeContext := chi.RouteContext(r.Context()); routeContext != nil {
		if pattern := routeContext.RoutePattern(); pattern != "" {
			return pattern
		}
	}
	return "unmatched"
}

func trustedProxies(raw []string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(raw))
	for _, value := range raw {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("httpapi: trusted proxy prefix must not be empty")
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, fmt.Errorf("httpapi: invalid trusted proxy %q: %w", value, err)
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}

type demoItem struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func listDemoItems(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		rows, err := pool.Query(ctx, `SELECT id, name, created_at FROM demo_items ORDER BY id`)
		if err != nil {
			httpx.WriteError(w, r, apperrors.Internal(err))
			return
		}
		defer rows.Close()

		items := make([]demoItem, 0, 8)
		for rows.Next() {
			var item demoItem
			if err := rows.Scan(&item.ID, &item.Name, &item.CreatedAt); err != nil {
				httpx.WriteError(w, r, apperrors.Internal(err))
				return
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			httpx.WriteError(w, r, apperrors.Internal(err))
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
)

// NewRouter composes the application router from core middleware and handlers.
// Modules in a real application would be mounted the same way via
// router.Mount("/api/v1/<module>", module.Handler()).
func NewRouter(cfg *appconfig.Config, log *slog.Logger, pool *pgxpool.Pool) (http.Handler, error) {
	router := chi.NewRouter()
	router.Use(httpx.RequestID(log))
	router.Use(httpx.Recover(log))
	router.Use(httpx.AccessLog(log))
	router.Use(httpx.SecurityHeaders())

	if len(cfg.CORS.AllowedOrigins) > 0 {
		cors, err := httpx.CORS(httpx.CORSConfig{
			AllowedOrigins: cfg.CORS.AllowedOrigins,
			MaxAge:         10 * time.Minute,
		})
		if err != nil {
			return nil, err
		}
		router.Use(cors)
	}

	router.Mount("/", httpx.Health(httpx.Check{
		Name:    "postgres",
		Timeout: 2 * time.Second,
		Check:   func(ctx context.Context) error { return database.Ping(ctx, pool, 2*time.Second) },
	}))
	router.NotFound(httpx.NotFound)
	router.MethodNotAllowed(httpx.MethodNotAllowed)

	router.Route("/api/v1", func(r chi.Router) {
		r.Get("/ping", pingHandler)
		r.Get("/demo/items", listDemoItems(pool))
	})

	return router, nil
}

func pingHandler(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "pong"})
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

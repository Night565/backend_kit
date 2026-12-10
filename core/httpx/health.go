package httpx

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/Night565/backend_kit/core/logger"
)

// Check is a readiness dependency check, typically a database ping.
type Check struct {
	Name    string
	Check   func(ctx context.Context) error
	Timeout time.Duration
}

const defaultCheckTimeout = 3 * time.Second

type healthReport struct {
	Status string        `json:"status"`
	Checks []healthCheck `json:"checks,omitempty"`
}

type healthCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Health returns a handler serving /health/live and /health/ready.
//
// Liveness never touches dependencies; it only proves the process is running.
// Readiness runs every check in parallel and returns 503 when any of them fail.
// Mount it with router.Mount("/", httpx.Health(...)).
func Health(checks ...Check) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, healthReport{Status: "ok"})
	})

	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		results := make([]healthCheck, len(checks))
		failed := make([]bool, len(checks))
		var wg sync.WaitGroup
		for i, check := range checks {
			wg.Add(1)
			go func() {
				defer wg.Done()

				timeout := check.Timeout
				if timeout <= 0 {
					timeout = defaultCheckTimeout
				}
				ctx, cancel := context.WithTimeout(r.Context(), timeout)
				defer cancel()

				results[i] = healthCheck{Name: check.Name, Status: "ok"}
				if err := check.Check(ctx); err != nil {
					results[i].Status = "failed"
					failed[i] = true
					logger.FromContext(r.Context()).Warn("readiness check failed",
						"check", check.Name,
						"error", err,
					)
				}
			}()
		}
		wg.Wait()

		report := healthReport{Status: "ok", Checks: results}
		status := http.StatusOK
		for _, isFailed := range failed {
			if isFailed {
				report.Status = "unavailable"
				status = http.StatusServiceUnavailable
				break
			}
		}
		WriteJSON(w, status, report)
	})

	// The handler is usually mounted at "/" so that /health/live and
	// /health/ready live at the root. Keep the whole router on the standard
	// error contract instead of falling back to net/http's plain text.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health/live", "/health/ready":
			MethodNotAllowed(w, r)
		default:
			NotFound(w, r)
		}
	})

	return mux
}

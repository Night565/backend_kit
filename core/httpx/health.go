package httpx

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Night565/backend_kit/core/logger"
)

type Check struct {
	Name    string
	Check   func(ctx context.Context) error
	Timeout time.Duration
}

type HealthConfig struct {
	TotalTimeout time.Duration
	CacheTTL     time.Duration
	Now          func() time.Time
	ReadyAuth    func(http.Handler) http.Handler
	DisableReady bool
}

const (
	defaultCheckTimeout = 3 * time.Second
	defaultTotalTimeout = 10 * time.Second
)

type healthReport struct {
	Status string        `json:"status"`
	Checks []healthCheck `json:"checks,omitempty"`
}

type healthCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type healthResult struct {
	index    int
	check    healthCheck
	failed   bool
	logError error
}

func Health(checks ...Check) http.Handler {
	return HealthWithConfig(HealthConfig{}, checks...)
}

func HealthWithConfig(cfg HealthConfig, checks ...Check) http.Handler {
	if cfg.TotalTimeout <= 0 {
		cfg.TotalTimeout = defaultTotalTimeout
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	var (
		mu       sync.Mutex
		cached   *healthReport
		cachedAt time.Time
	)

	readiness := func(r *http.Request) (*healthReport, int) {
		if cfg.CacheTTL > 0 {
			mu.Lock()
			if cached != nil && cfg.Now().Sub(cachedAt) < cfg.CacheTTL {
				report := cached
				mu.Unlock()
				status := http.StatusOK
				if report.Status != "ok" {
					status = http.StatusServiceUnavailable
				}
				return report, status
			}
			mu.Unlock()
		}

		report, status := runChecks(r, cfg.TotalTimeout, checks)
		if cfg.CacheTTL > 0 {
			mu.Lock()
			cached = report
			cachedAt = cfg.Now()
			mu.Unlock()
		}
		return report, status
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, healthReport{Status: "ok"})
	})

	if !cfg.DisableReady {
		ready := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			report, status := readiness(r)
			WriteJSON(w, status, report)
		})
		if cfg.ReadyAuth != nil {
			ready = http.HandlerFunc(cfg.ReadyAuth(ready).ServeHTTP)
		}
		mux.Handle("GET /health/ready", ready)
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health/live":
			MethodNotAllowed(w, r)
		case "/health/ready":
			if cfg.DisableReady {
				NotFound(w, r)
				return
			}
			MethodNotAllowed(w, r)
		default:
			NotFound(w, r)
		}
	})

	return mux
}

func runChecks(r *http.Request, totalTimeout time.Duration, checks []Check) (*healthReport, int) {
	log := logger.FromContext(r.Context())
	results := make([]healthCheck, len(checks))
	failed := make([]bool, len(checks))
	finished := make([]bool, len(checks))

	ctx, cancel := context.WithTimeout(r.Context(), totalTimeout)
	defer cancel()

	resultsCh := make(chan healthResult, len(checks))
	for i, check := range checks {
		go func(index int, current Check) {
			result := healthResult{
				index: index,
				check: healthCheck{Name: current.Name, Status: "ok"},
			}
			defer func() {
				if recovered := recover(); recovered != nil {
					result.check.Status = "failed"
					result.failed = true
					result.logError = fmt.Errorf("readiness check panicked: %v", recovered)
				}
				resultsCh <- result
			}()

			if current.Check == nil {
				result.check.Status = "failed"
				result.failed = true
				result.logError = fmt.Errorf("readiness check is not configured")
				return
			}

			timeout := current.Timeout
			if timeout <= 0 {
				timeout = defaultCheckTimeout
			}
			checkCtx, checkCancel := context.WithTimeout(ctx, timeout)
			defer checkCancel()

			if err := current.Check(checkCtx); err != nil {
				result.check.Status = "failed"
				result.failed = true
				result.logError = err
			}
		}(i, check)
	}

	for range checks {
		select {
		case result := <-resultsCh:
			results[result.index] = result.check
			failed[result.index] = result.failed
			finished[result.index] = true
			if result.logError != nil {
				log.Warn("readiness check failed", "check", result.check.Name, "error", result.logError)
			}
		case <-ctx.Done():
			for i := range results {
				if finished[i] {
					continue
				}
				results[i] = healthCheck{Name: checks[i].Name, Status: "failed"}
				failed[i] = true
				finished[i] = true
			}
			return buildReport(results, failed), http.StatusServiceUnavailable
		}
	}

	return buildReport(results, failed), statusFor(failed)
}

func buildReport(results []healthCheck, failed []bool) *healthReport {
	report := &healthReport{Status: "ok", Checks: results}
	if statusFor(failed) != http.StatusOK {
		report.Status = "unavailable"
	}
	return report
}

func statusFor(failed []bool) int {
	for _, isFailed := range failed {
		if isFailed {
			return http.StatusServiceUnavailable
		}
	}
	return http.StatusOK
}

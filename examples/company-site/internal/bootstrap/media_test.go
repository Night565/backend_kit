package bootstrap

import (
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
)

func TestNewMediaModule(t *testing.T) {
	cfg := &appconfig.Config{}
	cfg.Auth.CSRF.Disable = true
	cfg.Media.StorageDir = t.TempDir()
	cfg.Media.RateLimit.Disable = true

	pool := lazyPool(t)
	clk := clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	accessModule, err := NewAccessModule(cfg, logger.Nop(), pool, clk)
	if err != nil {
		t.Fatalf("NewAccessModule: %v", err)
	}

	module, err := NewMediaModule(cfg, logger.Nop(), pool, clk, accessModule, nil)
	if err != nil {
		t.Fatalf("NewMediaModule: %v", err)
	}
	if module.Handler() == nil {
		t.Fatal("Handler() must not be nil")
	}
}

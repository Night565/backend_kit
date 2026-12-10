package pgxmetrics_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/Night565/backend_kit/core/database/pgxmetrics"
)

func TestCollectorExposesPoolStats(t *testing.T) {
	poolConfig, err := pgxpool.ParseConfig("postgres://user:pass@127.0.0.1:1/db")
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	poolConfig.MaxConns = 3

	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(pool.Close)

	collector, err := pgxmetrics.New(pool)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	registry := prometheus.NewRegistry()
	if err := registry.Register(collector); err != nil {
		t.Fatalf("register: %v", err)
	}

	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	values := map[string]float64{}
	for _, family := range families {
		if len(family.GetMetric()) == 0 {
			continue
		}
		metric := family.GetMetric()[0]
		switch {
		case metric.GetGauge() != nil:
			values[family.GetName()] = metric.GetGauge().GetValue()
		case metric.GetCounter() != nil:
			values[family.GetName()] = metric.GetCounter().GetValue()
		}
	}

	if values["kit_db_pool_max_conns"] != 3 {
		t.Fatalf("max conns = %v", values["kit_db_pool_max_conns"])
	}
	if values["kit_db_pool_total_conns"] != 0 {
		t.Fatalf("total conns = %v", values["kit_db_pool_total_conns"])
	}
}

func TestNewRejectsNilPool(t *testing.T) {
	if _, err := pgxmetrics.New(nil); err == nil {
		t.Fatal("expected an error")
	}
}

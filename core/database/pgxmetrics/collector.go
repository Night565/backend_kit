package pgxmetrics

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

type Collector struct {
	pool *pgxpool.Pool

	acquired        *prometheus.Desc
	idle            *prometheus.Desc
	max             *prometheus.Desc
	total           *prometheus.Desc
	acquireTotal    *prometheus.Desc
	acquireDuration *prometheus.Desc
	emptyAcquire    *prometheus.Desc
	canceledAcquire *prometheus.Desc
	newConns        *prometheus.Desc
	maxLifetime     *prometheus.Desc
	maxIdle         *prometheus.Desc
}

func New(pool *pgxpool.Pool) (*Collector, error) {
	if pool == nil {
		return nil, fmt.Errorf("pgxmetrics: pool is required")
	}
	return &Collector{
		pool:            pool,
		acquired:        desc("acquired_conns", "Number of acquired connections."),
		idle:            desc("idle_conns", "Number of idle connections."),
		max:             desc("max_conns", "Maximum number of connections in the pool."),
		total:           desc("total_conns", "Total number of connections in the pool."),
		acquireTotal:    desc("acquire_total", "Total number of connection acquisitions."),
		acquireDuration: desc("acquire_duration_seconds_total", "Total time spent acquiring connections."),
		emptyAcquire:    desc("empty_acquire_total", "Total acquisitions that found the pool empty."),
		canceledAcquire: desc("canceled_acquire_total", "Total canceled acquisitions."),
		newConns:        desc("new_conns_total", "Total new connections opened."),
		maxLifetime:     desc("max_lifetime_destroy_total", "Total connections destroyed by max lifetime."),
		maxIdle:         desc("max_idle_destroy_total", "Total connections destroyed by max idle time."),
	}, nil
}

func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.acquired
	ch <- c.idle
	ch <- c.max
	ch <- c.total
	ch <- c.acquireTotal
	ch <- c.acquireDuration
	ch <- c.emptyAcquire
	ch <- c.canceledAcquire
	ch <- c.newConns
	ch <- c.maxLifetime
	ch <- c.maxIdle
}

func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	stat := c.pool.Stat()

	ch <- prometheus.MustNewConstMetric(c.acquired, prometheus.GaugeValue, float64(stat.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(c.idle, prometheus.GaugeValue, float64(stat.IdleConns()))
	ch <- prometheus.MustNewConstMetric(c.max, prometheus.GaugeValue, float64(stat.MaxConns()))
	ch <- prometheus.MustNewConstMetric(c.total, prometheus.GaugeValue, float64(stat.TotalConns()))
	ch <- prometheus.MustNewConstMetric(c.acquireTotal, prometheus.CounterValue, float64(stat.AcquireCount()))
	ch <- prometheus.MustNewConstMetric(c.acquireDuration, prometheus.CounterValue, stat.AcquireDuration().Seconds())
	ch <- prometheus.MustNewConstMetric(c.emptyAcquire, prometheus.CounterValue, float64(stat.EmptyAcquireCount()))
	ch <- prometheus.MustNewConstMetric(c.canceledAcquire, prometheus.CounterValue, float64(stat.CanceledAcquireCount()))
	ch <- prometheus.MustNewConstMetric(c.newConns, prometheus.CounterValue, float64(stat.NewConnsCount()))
	ch <- prometheus.MustNewConstMetric(c.maxLifetime, prometheus.CounterValue, float64(stat.MaxLifetimeDestroyCount()))
	ch <- prometheus.MustNewConstMetric(c.maxIdle, prometheus.CounterValue, float64(stat.MaxIdleDestroyCount()))
}

func desc(name, help string) *prometheus.Desc {
	return prometheus.NewDesc(prometheus.BuildFQName("kit", "db_pool", name), help, nil, nil)
}

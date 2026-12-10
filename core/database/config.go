package database

import (
	"fmt"
	"strings"
	"time"
)

// Config describes a PostgreSQL connection pool.
//
// DSN is normally resolved from the environment by the application, for
// example via config.SecretFromEnv(cfg.Postgres.DSNEnv), and must never be
// written to YAML or logs.
type Config struct {
	DSN string `yaml:"dsn" env:"DSN"`

	// MaxConns is the maximum number of connections in the pool.
	// Zero applies the default of 10.
	MaxConns int32 `yaml:"max_conns" env:"MAX_CONNS"`
	// MinConns is the minimum number of idle connections kept ready.
	MinConns int32 `yaml:"min_conns" env:"MIN_CONNS"`
	// MaxConnLifetime limits the age of a connection. Zero keeps the pgx default.
	MaxConnLifetime time.Duration `yaml:"max_conn_lifetime" env:"MAX_CONN_LIFETIME"`
	// MaxConnIdleTime limits how long a connection may stay idle.
	MaxConnIdleTime time.Duration `yaml:"max_conn_idle_time" env:"MAX_CONN_IDLE_TIME"`
	// HealthCheckPeriod controls background pool health checks.
	HealthCheckPeriod time.Duration `yaml:"health_check_period" env:"HEALTH_CHECK_PERIOD"`
	// ConnectTimeout bounds pool creation and the initial ping.
	// Zero applies the default of 5s.
	ConnectTimeout time.Duration `yaml:"connect_timeout" env:"CONNECT_TIMEOUT"`
}

const (
	defaultMaxConns       = 10
	defaultConnectTimeout = 5 * time.Second
)

// Validate implements config.Validatable so a client application can embed
// database.Config directly in its own configuration struct.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.DSN) == "" {
		return fmt.Errorf("database: dsn is required")
	}
	if c.MaxConns < 0 {
		return fmt.Errorf("database: max_conns must not be negative")
	}
	if c.MinConns < 0 {
		return fmt.Errorf("database: min_conns must not be negative")
	}
	if c.MaxConns > 0 && c.MinConns > c.MaxConns {
		return fmt.Errorf("database: min_conns (%d) must not exceed max_conns (%d)", c.MinConns, c.MaxConns)
	}
	if c.MaxConnLifetime < 0 || c.MaxConnIdleTime < 0 || c.HealthCheckPeriod < 0 || c.ConnectTimeout < 0 {
		return fmt.Errorf("database: durations must not be negative")
	}
	return nil
}

func (c Config) withDefaults() Config {
	if c.MaxConns == 0 {
		c.MaxConns = defaultMaxConns
	}
	if c.ConnectTimeout == 0 {
		c.ConnectTimeout = defaultConnectTimeout
	}
	return c
}

package database

import (
	"fmt"
	"strings"
	"time"
)

type Config struct {
	DSN string `yaml:"dsn" env:"DSN"`

	MaxConns int32 `yaml:"max_conns" env:"MAX_CONNS"`

	MinConns int32 `yaml:"min_conns" env:"MIN_CONNS"`

	MaxConnLifetime time.Duration `yaml:"max_conn_lifetime" env:"MAX_CONN_LIFETIME"`

	MaxConnIdleTime time.Duration `yaml:"max_conn_idle_time" env:"MAX_CONN_IDLE_TIME"`

	HealthCheckPeriod time.Duration `yaml:"health_check_period" env:"HEALTH_CHECK_PERIOD"`

	ConnectTimeout time.Duration `yaml:"connect_timeout" env:"CONNECT_TIMEOUT"`

	StatementTimeout time.Duration `yaml:"statement_timeout" env:"STATEMENT_TIMEOUT"`
}

const (
	defaultMaxConns       = 10
	defaultConnectTimeout = 5 * time.Second
)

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
	effectiveMax := c.MaxConns
	if effectiveMax == 0 {
		effectiveMax = defaultMaxConns
	}
	if c.MinConns > effectiveMax {
		return fmt.Errorf("database: min_conns (%d) must not exceed default max_conns (%d)", c.MinConns, effectiveMax)
	}
	if c.MaxConnLifetime < 0 || c.MaxConnIdleTime < 0 || c.HealthCheckPeriod < 0 || c.ConnectTimeout < 0 {
		return fmt.Errorf("database: durations must not be negative")
	}
	if c.StatementTimeout < 0 {
		return fmt.Errorf("database: statement_timeout must not be negative")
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

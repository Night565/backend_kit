package appconfig

import (
	"os"
	"path/filepath"
	"time"

	coreconfig "github.com/Night565/backend_kit/core/config"
)

type Config struct {
	App struct {
		Name     string `yaml:"name" env:"APP_NAME" validate:"required"`
		Env      string `yaml:"env" env:"APP_ENV" validate:"oneof=development production"`
		HTTPAddr string `yaml:"http_addr" env:"APP_HTTP_ADDR" validate:"required"`
	} `yaml:"app"`

	Postgres struct {
		DSNEnv           string        `yaml:"dsn_env" env:"APP_POSTGRES_DSN_ENV" validate:"required"`
		MaxConns         int32         `yaml:"max_conns" env:"APP_POSTGRES_MAX_CONNS"`
		MinConns         int32         `yaml:"min_conns" env:"APP_POSTGRES_MIN_CONNS"`
		ConnectTimeout   time.Duration `yaml:"connect_timeout" env:"APP_POSTGRES_CONNECT_TIMEOUT"`
		StatementTimeout time.Duration `yaml:"statement_timeout" env:"APP_POSTGRES_STATEMENT_TIMEOUT"`
	} `yaml:"postgres"`

	Log struct {
		Level  string `yaml:"level" env:"APP_LOG_LEVEL" validate:"omitempty,oneof=debug info warn error"`
		Format string `yaml:"format" env:"APP_LOG_FORMAT" validate:"omitempty,oneof=json text"`
	} `yaml:"log"`

	CORS struct {
		AllowedOrigins []string `yaml:"allowed_origins"`
	} `yaml:"cors"`

	RateLimit struct {
		RedisAddr string  `yaml:"redis_addr" env:"APP_RATE_LIMIT_REDIS_ADDR"`
		Prefix    string  `yaml:"prefix" env:"APP_RATE_LIMIT_PREFIX"`
		Rate      float64 `yaml:"rate" env:"APP_RATE_LIMIT_RATE" validate:"omitempty,gt=0"`
		Burst     int     `yaml:"burst" env:"APP_RATE_LIMIT_BURST" validate:"omitempty,gt=0"`
	} `yaml:"rate_limit"`
}

func Load() (*Config, error) {
	return coreconfig.Load[Config](coreconfig.Options{File: configFile()})
}

func (c *Config) DSN() (coreconfig.Secret, error) {
	return coreconfig.SecretFromEnv(c.Postgres.DSNEnv)
}

func configFile() string {
	if path := os.Getenv("CONFIG_FILE"); path != "" {
		return path
	}
	candidates := []string{
		"config.yaml",
		filepath.Join("examples", "company-site", "config.yaml"),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

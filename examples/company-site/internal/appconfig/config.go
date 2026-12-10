package appconfig

import (
	"os"
	"path/filepath"
	"time"

	coreconfig "github.com/Night565/backend_kit/core/config"
)

// Config is the configuration of the company-site example application. Only
// the parts a module needs are passed to that module.
type Config struct {
	App struct {
		Name     string `yaml:"name" env:"APP_NAME" validate:"required"`
		Env      string `yaml:"env" env:"APP_ENV" validate:"oneof=development production"`
		HTTPAddr string `yaml:"http_addr" env:"APP_HTTP_ADDR" validate:"required"`
	} `yaml:"app"`

	Postgres struct {
		DSNEnv         string        `yaml:"dsn_env" env:"APP_POSTGRES_DSN_ENV" validate:"required"`
		MaxConns       int32         `yaml:"max_conns" env:"APP_POSTGRES_MAX_CONNS"`
		MinConns       int32         `yaml:"min_conns" env:"APP_POSTGRES_MIN_CONNS"`
		ConnectTimeout time.Duration `yaml:"connect_timeout" env:"APP_POSTGRES_CONNECT_TIMEOUT"`
	} `yaml:"postgres"`

	Log struct {
		Level  string `yaml:"level" env:"APP_LOG_LEVEL" validate:"omitempty,oneof=debug info warn error"`
		Format string `yaml:"format" env:"APP_LOG_FORMAT" validate:"omitempty,oneof=json text"`
	} `yaml:"log"`

	CORS struct {
		AllowedOrigins []string `yaml:"allowed_origins"`
	} `yaml:"cors"`
}

// Load reads config.yaml (or CONFIG_FILE) and applies environment overrides.
// When no file exists the configuration is built from environment variables
// only, which is how production deployments usually run.
func Load() (*Config, error) {
	return coreconfig.Load[Config](coreconfig.Options{File: configFile()})
}

// DSN resolves the database URL from the environment variable named in the
// configuration. The value stays a config.Secret, so it is redacted in logs.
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

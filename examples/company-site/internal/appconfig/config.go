package appconfig

import (
	"os"
	"path/filepath"
	"time"

	coreconfig "github.com/Night565/backend_kit/core/config"
)

type Config struct {
	App struct {
		Name           string   `yaml:"name" env:"APP_NAME" validate:"required"`
		Env            string   `yaml:"env" env:"APP_ENV" validate:"oneof=development production"`
		HTTPAddr       string   `yaml:"http_addr" env:"APP_HTTP_ADDR" validate:"required"`
		MaxBodyBytes   int64    `yaml:"max_body_bytes" env:"APP_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		TrustedProxies []string `yaml:"trusted_proxies"`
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

	Auth struct {
		Registration string        `yaml:"registration" env:"APP_AUTH_REGISTRATION" validate:"omitempty,oneof=open closed"`
		SessionTTL   time.Duration `yaml:"session_ttl" env:"APP_AUTH_SESSION_TTL" validate:"omitempty,gt=0"`
		IdleTTL      time.Duration `yaml:"idle_ttl" env:"APP_AUTH_IDLE_TTL" validate:"omitempty,gt=0"`
		BcryptCost   int           `yaml:"bcrypt_cost" env:"APP_AUTH_BCRYPT_COST" validate:"omitempty,min=10,max=14"`
		MaxBodyBytes int64         `yaml:"max_body_bytes" env:"APP_AUTH_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		Cookie       struct {
			Secure bool   `yaml:"secure" env:"APP_AUTH_COOKIE_SECURE"`
			Domain string `yaml:"domain" env:"APP_AUTH_COOKIE_DOMAIN"`
		} `yaml:"cookie"`
		CSRF struct {
			Disable bool `yaml:"disable" env:"APP_AUTH_CSRF_DISABLE"`
		} `yaml:"csrf"`
		RateLimit struct {
			Disable        bool     `yaml:"disable" env:"APP_AUTH_RATE_LIMIT_DISABLE"`
			Register       AuthRule `yaml:"register"`
			Login          AuthRule `yaml:"login"`
			PasswordChange AuthRule `yaml:"password_change"`
		} `yaml:"rate_limit"`
	} `yaml:"auth"`

	CORS struct {
		AllowedOrigins   []string `yaml:"allowed_origins"`
		AllowCredentials bool     `yaml:"allow_credentials" env:"APP_CORS_ALLOW_CREDENTIALS"`
	} `yaml:"cors"`

	Media struct {
		StorageDir     string        `yaml:"storage_dir" env:"APP_MEDIA_STORAGE_DIR" validate:"required"`
		PublicBaseURL  string        `yaml:"public_base_url" env:"APP_MEDIA_PUBLIC_BASE_URL"`
		MaxUploadBytes int64         `yaml:"max_upload_bytes" env:"APP_MEDIA_MAX_UPLOAD_BYTES" validate:"omitempty,gt=0"`
		MaxPixels      int64         `yaml:"max_pixels" env:"APP_MEDIA_MAX_PIXELS" validate:"omitempty,gt=0"`
		MaxConcurrent  int           `yaml:"max_concurrent" env:"APP_MEDIA_MAX_CONCURRENT" validate:"omitempty,gt=0"`
		Retention      time.Duration `yaml:"retention" env:"APP_MEDIA_RETENTION" validate:"omitempty,gt=0"`
		RateLimit      struct {
			Disable bool `yaml:"disable" env:"APP_MEDIA_RATE_LIMIT_DISABLE"`
			Upload  struct {
				PerMinute int `yaml:"per_minute"`
				Burst     int `yaml:"burst"`
			} `yaml:"upload"`
		} `yaml:"rate_limit"`
	} `yaml:"media"`

	Forms struct {
		MaxBodyBytes       int64         `yaml:"max_body_bytes" env:"APP_FORMS_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		PublicMaxBodyBytes int64         `yaml:"public_max_body_bytes" env:"APP_FORMS_PUBLIC_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		MaxDataBytes       int           `yaml:"max_data_bytes" env:"APP_FORMS_MAX_DATA_BYTES" validate:"omitempty,gt=0"`
		Retention          time.Duration `yaml:"retention" env:"APP_FORMS_RETENTION" validate:"omitempty,gte=0"`
		SpamRetention      time.Duration `yaml:"spam_retention" env:"APP_FORMS_SPAM_RETENTION" validate:"omitempty,gte=0"`
		DeletedRetention   time.Duration `yaml:"deleted_retention" env:"APP_FORMS_DELETED_RETENTION" validate:"omitempty,gte=0"`
		RateLimit          struct {
			Disable    bool `yaml:"disable" env:"APP_FORMS_RATE_LIMIT_DISABLE"`
			FailClosed bool `yaml:"fail_closed" env:"APP_FORMS_RATE_LIMIT_FAIL_CLOSED"`
			Submit     struct {
				PerMinute int `yaml:"per_minute"`
				Burst     int `yaml:"burst"`
			} `yaml:"submit"`
		} `yaml:"rate_limit"`
	} `yaml:"forms"`

	RateLimit struct {
		RedisAddr string  `yaml:"redis_addr" env:"APP_RATE_LIMIT_REDIS_ADDR"`
		Prefix    string  `yaml:"prefix" env:"APP_RATE_LIMIT_PREFIX"`
		Rate      float64 `yaml:"rate" env:"APP_RATE_LIMIT_RATE" validate:"omitempty,gt=0"`
		Burst     int     `yaml:"burst" env:"APP_RATE_LIMIT_BURST" validate:"omitempty,gt=0"`
	} `yaml:"rate_limit"`
}

type AuthRule struct {
	PerMinute int `yaml:"per_minute"`
	Burst     int `yaml:"burst"`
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

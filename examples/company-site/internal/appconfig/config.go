package appconfig

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	coreconfig "github.com/Night565/backend_kit/core/config"
)

type Config struct {
	App struct {
		Name              string   `yaml:"name" env:"APP_NAME" validate:"required"`
		Env               string   `yaml:"env" env:"APP_ENV" validate:"oneof=development production"`
		HTTPAddr          string   `yaml:"http_addr" env:"APP_HTTP_ADDR" validate:"required"`
		MaxBodyBytes      int64    `yaml:"max_body_bytes" env:"APP_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		TrustedProxies    []string `yaml:"trusted_proxies"`
		MetricsTokenEnv   string   `yaml:"metrics_token_env" env:"APP_METRICS_TOKEN_ENV"`
		ReadinessTokenEnv string   `yaml:"readiness_token_env" env:"APP_READINESS_TOKEN_ENV"`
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
		MaxSessions  int           `yaml:"max_sessions" env:"APP_AUTH_MAX_SESSIONS" validate:"omitempty,gt=0"`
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
			PasswordForgot AuthRule `yaml:"password_forgot"`
			PasswordReset  AuthRule `yaml:"password_reset"`
		} `yaml:"rate_limit"`
		PasswordReset struct {
			Enabled     bool          `yaml:"enabled" env:"APP_AUTH_PASSWORD_RESET_ENABLED"`
			TTL         time.Duration `yaml:"ttl" env:"APP_AUTH_PASSWORD_RESET_TTL" validate:"omitempty,gt=0"`
			Retention   time.Duration `yaml:"retention" env:"APP_AUTH_PASSWORD_RESET_RETENTION" validate:"omitempty,gte=0"`
			TemplateKey string        `yaml:"template_key" env:"APP_AUTH_PASSWORD_RESET_TEMPLATE_KEY"`
			ResetURL    string        `yaml:"reset_url" env:"APP_AUTH_PASSWORD_RESET_URL"`
		} `yaml:"password_reset"`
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

	Content struct {
		MaxBodyBytes      int64         `yaml:"max_body_bytes" env:"APP_CONTENT_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		MaxContentBytes   int           `yaml:"max_content_bytes" env:"APP_CONTENT_MAX_CONTENT_BYTES" validate:"omitempty,gt=0"`
		RevisionsPerEntry int           `yaml:"revisions_per_entry" env:"APP_CONTENT_REVISIONS_PER_ENTRY" validate:"omitempty,gt=0"`
		ArchivedRetention time.Duration `yaml:"archived_retention" env:"APP_CONTENT_ARCHIVED_RETENTION" validate:"omitempty,gte=0"`
	} `yaml:"content"`

	Catalog struct {
		MaxBodyBytes          int64         `yaml:"max_body_bytes" env:"APP_CATALOG_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		Currency              string        `yaml:"currency" env:"APP_CATALOG_CURRENCY"`
		MaxVariantsPerProduct int           `yaml:"max_variants_per_product" env:"APP_CATALOG_MAX_VARIANTS_PER_PRODUCT" validate:"omitempty,gt=0"`
		MaxImagesPerProduct   int           `yaml:"max_images_per_product" env:"APP_CATALOG_MAX_IMAGES_PER_PRODUCT" validate:"omitempty,gt=0"`
		MaxAttributesBytes    int           `yaml:"max_attributes_bytes" env:"APP_CATALOG_MAX_ATTRIBUTES_BYTES" validate:"omitempty,gt=0"`
		MaxCategoryDepth      int           `yaml:"max_category_depth" env:"APP_CATALOG_MAX_CATEGORY_DEPTH" validate:"omitempty,gt=0"`
		ArchivedRetention     time.Duration `yaml:"archived_retention" env:"APP_CATALOG_ARCHIVED_RETENTION" validate:"omitempty,gte=0"`
	} `yaml:"catalog"`

	Cart struct {
		MaxBodyBytes       int64         `yaml:"max_body_bytes" env:"APP_CART_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		Currency           string        `yaml:"currency" env:"APP_CART_CURRENCY"`
		MaxItems           int           `yaml:"max_items" env:"APP_CART_MAX_ITEMS" validate:"omitempty,gt=0"`
		MaxQuantityPerLine int           `yaml:"max_quantity_per_line" env:"APP_CART_MAX_QUANTITY_PER_LINE" validate:"omitempty,gt=0"`
		GuestRetention     time.Duration `yaml:"guest_retention" env:"APP_CART_GUEST_RETENTION" validate:"omitempty,gte=0"`
		EmptyRetention     time.Duration `yaml:"empty_retention" env:"APP_CART_EMPTY_RETENTION" validate:"omitempty,gte=0"`
		RateLimit          struct {
			Disable    bool `yaml:"disable" env:"APP_CART_RATE_LIMIT_DISABLE"`
			FailClosed bool `yaml:"fail_closed" env:"APP_CART_RATE_LIMIT_FAIL_CLOSED"`
			Mutations  struct {
				PerMinute int `yaml:"per_minute"`
				Burst     int `yaml:"burst"`
			} `yaml:"mutations"`
		} `yaml:"rate_limit"`
	} `yaml:"cart"`

	Orders struct {
		MaxBodyBytes   int64         `yaml:"max_body_bytes" env:"APP_ORDERS_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		Currency       string        `yaml:"currency" env:"APP_ORDERS_CURRENCY"`
		DeliveryAmount int64         `yaml:"delivery_amount" env:"APP_ORDERS_DELIVERY_AMOUNT" validate:"omitempty,gte=0"`
		MaxItems       int           `yaml:"max_items" env:"APP_ORDERS_MAX_ITEMS" validate:"omitempty,gt=0"`
		IdempotencyTTL time.Duration `yaml:"idempotency_ttl" env:"APP_ORDERS_IDEMPOTENCY_TTL" validate:"omitempty,gt=0"`
		RateLimit      struct {
			Disable    bool `yaml:"disable" env:"APP_ORDERS_RATE_LIMIT_DISABLE"`
			FailClosed bool `yaml:"fail_closed" env:"APP_ORDERS_RATE_LIMIT_FAIL_CLOSED"`
			Checkout   struct {
				PerMinute int `yaml:"per_minute"`
				Burst     int `yaml:"burst"`
			} `yaml:"checkout"`
			Quote struct {
				PerMinute int `yaml:"per_minute"`
				Burst     int `yaml:"burst"`
			} `yaml:"quote"`
			Lookup struct {
				PerMinute int `yaml:"per_minute"`
				Burst     int `yaml:"burst"`
			} `yaml:"lookup"`
		} `yaml:"rate_limit"`
	} `yaml:"orders"`

	SEO struct {
		SiteURL        string        `yaml:"site_url" env:"APP_SEO_SITE_URL" validate:"required"`
		MaxBodyBytes   int64         `yaml:"max_body_bytes" env:"APP_SEO_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		RobotsCacheTTL time.Duration `yaml:"robots_cache_ttl" env:"APP_SEO_ROBOTS_CACHE_TTL" validate:"omitempty,gt=0"`
		Sitemap        struct {
			CacheTTL   time.Duration  `yaml:"cache_ttl" env:"APP_SEO_SITEMAP_CACHE_TTL" validate:"omitempty,gt=0"`
			StaleTTL   time.Duration  `yaml:"stale_ttl" env:"APP_SEO_SITEMAP_STALE_TTL" validate:"omitempty,gte=0"`
			MaxEntries int            `yaml:"max_entries" env:"APP_SEO_SITEMAP_MAX_ENTRIES" validate:"omitempty,gt=0"`
			Static     []SEOStaticURL `yaml:"static"`
			Content    struct {
				PagePrefix    string `yaml:"page_prefix"`
				ArticlePrefix string `yaml:"article_prefix"`
			} `yaml:"content"`
			Catalog struct {
				ProductPrefix  string `yaml:"product_prefix"`
				CategoryPrefix string `yaml:"category_prefix"`
			} `yaml:"catalog"`
		} `yaml:"sitemap"`
		Robots struct {
			DisallowAll bool     `yaml:"disallow_all" env:"APP_SEO_ROBOTS_DISALLOW_ALL"`
			UserAgent   string   `yaml:"user_agent" env:"APP_SEO_ROBOTS_USER_AGENT"`
			Allow       []string `yaml:"allow"`
			Disallow    []string `yaml:"disallow"`
			CrawlDelay  int      `yaml:"crawl_delay" env:"APP_SEO_ROBOTS_CRAWL_DELAY"`
			Host        string   `yaml:"host" env:"APP_SEO_ROBOTS_HOST"`
		} `yaml:"robots"`
	} `yaml:"seo"`

	Notifications struct {
		Enabled      bool          `yaml:"enabled" env:"APP_NOTIFICATIONS_ENABLED"`
		From         string        `yaml:"from" env:"APP_NOTIFICATIONS_FROM"`
		FromName     string        `yaml:"from_name" env:"APP_NOTIFICATIONS_FROM_NAME"`
		MaxBodyBytes int64         `yaml:"max_body_bytes" env:"APP_NOTIFICATIONS_MAX_BODY_BYTES" validate:"omitempty,gt=0"`
		Retention    time.Duration `yaml:"retention" env:"APP_NOTIFICATIONS_RETENTION" validate:"omitempty,gte=0"`
		SMTP         struct {
			Host        string        `yaml:"host" env:"APP_NOTIFICATIONS_SMTP_HOST"`
			Port        int           `yaml:"port" env:"APP_NOTIFICATIONS_SMTP_PORT" validate:"omitempty,min=1,max=65535"`
			TLS         string        `yaml:"tls" env:"APP_NOTIFICATIONS_SMTP_TLS" validate:"omitempty,oneof=none starttls tls"`
			Username    string        `yaml:"username" env:"APP_NOTIFICATIONS_SMTP_USERNAME"`
			PasswordEnv string        `yaml:"password_env" env:"APP_NOTIFICATIONS_SMTP_PASSWORD_ENV"`
			Hello       string        `yaml:"hello" env:"APP_NOTIFICATIONS_SMTP_HELLO"`
			Timeout     time.Duration `yaml:"timeout" env:"APP_NOTIFICATIONS_SMTP_TIMEOUT" validate:"omitempty,gt=0"`
		} `yaml:"smtp"`
		Worker struct {
			Disable         bool          `yaml:"disable" env:"APP_NOTIFICATIONS_WORKER_DISABLE"`
			PollInterval    time.Duration `yaml:"poll_interval" env:"APP_NOTIFICATIONS_WORKER_POLL_INTERVAL" validate:"omitempty,gt=0"`
			BatchSize       int           `yaml:"batch_size" env:"APP_NOTIFICATIONS_WORKER_BATCH_SIZE" validate:"omitempty,gt=0"`
			MaxAttempts     int           `yaml:"max_attempts" env:"APP_NOTIFICATIONS_WORKER_MAX_ATTEMPTS" validate:"omitempty,gte=0"`
			Lease           time.Duration `yaml:"lease" env:"APP_NOTIFICATIONS_WORKER_LEASE" validate:"omitempty,gt=0"`
			BackoffBase     time.Duration `yaml:"backoff_base" env:"APP_NOTIFICATIONS_WORKER_BACKOFF_BASE" validate:"omitempty,gt=0"`
			BackoffMax      time.Duration `yaml:"backoff_max" env:"APP_NOTIFICATIONS_WORKER_BACKOFF_MAX" validate:"omitempty,gt=0"`
			ShutdownTimeout time.Duration `yaml:"shutdown_timeout" env:"APP_NOTIFICATIONS_WORKER_SHUTDOWN_TIMEOUT" validate:"omitempty,gt=0"`
		} `yaml:"worker"`
	} `yaml:"notifications"`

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

type SEOStaticURL struct {
	Path         string  `yaml:"path"`
	LastModified string  `yaml:"last_modified"`
	ChangeFreq   string  `yaml:"changefreq"`
	Priority     float64 `yaml:"priority"`
}

func Load() (*Config, error) {
	return coreconfig.Load[Config](coreconfig.Options{File: configFile()})
}

func (c *Config) DSN() (coreconfig.Secret, error) {
	return coreconfig.SecretFromEnv(c.Postgres.DSNEnv)
}

func (c *Config) SMTPPassword() (coreconfig.Secret, error) {
	if c.Notifications.SMTP.Username == "" || c.Notifications.SMTP.PasswordEnv == "" {
		return "", nil
	}
	return coreconfig.SecretFromEnv(c.Notifications.SMTP.PasswordEnv)
}

func (c *Config) MetricsToken() (coreconfig.Secret, error) {
	name := strings.TrimSpace(c.App.MetricsTokenEnv)
	if name == "" {
		return "", nil
	}
	return coreconfig.SecretFromEnv(name)
}

func (c *Config) ReadinessToken() (coreconfig.Secret, error) {
	name := strings.TrimSpace(c.App.ReadinessTokenEnv)
	if name == "" {
		name = strings.TrimSpace(c.App.MetricsTokenEnv)
	}
	if name == "" {
		return "", nil
	}
	return coreconfig.SecretFromEnv(name)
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

package notifications

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	coreconfig "github.com/Night565/backend_kit/core/config"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/auth"
)

const (
	DefaultMaxBodyBytes     = 512 << 10
	DefaultMaxTemplateBytes = 128 << 10
	DefaultMaxMessageBytes  = 256 << 10
	DefaultMaxDataBytes     = 64 << 10
	DefaultMaxRecipients    = 50
	DefaultMaxAttempts      = 8
	DefaultRetention        = 30 * 24 * time.Hour

	DefaultPollInterval    = 5 * time.Second
	DefaultBatchSize       = 20
	DefaultLease           = 2 * time.Minute
	DefaultBackoffBase     = 30 * time.Second
	DefaultBackoffMax      = 6 * time.Hour
	DefaultShutdownTimeout = 10 * time.Second
)

type Authorizer interface {
	Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
	Require(permission string) func(http.Handler) http.Handler
}

type Address struct {
	Email string
	Name  string
}

type Message struct {
	From      Address
	To        Address
	ReplyTo   *Address
	Subject   string
	Text      string
	HTML      string
	Date      time.Time
	MessageID string
}

type Sender interface {
	Send(ctx context.Context, message Message) error
}

type SMTPConfig struct {
	Host     string
	Port     int
	TLS      string
	Username string
	Password coreconfig.Secret
	Hello    string
	Timeout  time.Duration
}

type WorkerConfig struct {
	Disable         bool
	PollInterval    time.Duration
	BatchSize       int
	MaxAttempts     int
	Lease           time.Duration
	BackoffBase     time.Duration
	BackoffMax      time.Duration
	ShutdownTimeout time.Duration
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

type Config struct {
	DB     *pgxpool.Pool
	Logger *slog.Logger
	Clock  clock.Clock
	Access Authorizer

	Bus    *events.Bus
	Events []string

	Sender   Sender
	From     string
	FromName string
	SMTP     SMTPConfig
	Worker   WorkerConfig
	CSRF     CSRFConfig
	Auditor  Auditor

	MaxBodyBytes     int64
	MaxTemplateBytes int
	MaxMessageBytes  int
	MaxDataBytes     int
	MaxRecipients    int
	MaxAttempts      int
	Retention        time.Duration
}

type CleanupConfig struct {
	DB        *pgxpool.Pool
	Logger    *slog.Logger
	Clock     clock.Clock
	Retention time.Duration
}

type CleanupOptions struct {
	Batch     int
	Retention time.Duration
}

type CleanupResult struct {
	Deliveries int
}

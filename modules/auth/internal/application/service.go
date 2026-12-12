package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

const (
	DefaultSessionTTL             = 30 * 24 * time.Hour
	DefaultIdleTTL                = 7 * 24 * time.Hour
	DefaultPasswordResetTTL       = time.Hour
	MaxPasswordResetTTL           = 24 * time.Hour
	DefaultPasswordResetRetention = 24 * time.Hour
	MinPasswordRunes              = 8
	MaxPasswordBytes              = 72
	DefaultMaxSessions            = 20
)

type Config struct {
	Store                 ports.Store
	Hasher                ports.PasswordHasher
	Tokens                ports.SessionTokens
	Clock                 clock.Clock
	Logger                *slog.Logger
	Auditor               ports.Auditor
	SessionTTL            time.Duration
	IdleTTL               time.Duration
	MaxSessions           int
	RegistrationOpen      bool
	PasswordResetEnabled  bool
	PasswordResetTTL      time.Duration
	PasswordResetNotifier ports.PasswordResetNotifier
}

type Service struct {
	store                 ports.Store
	hasher                ports.PasswordHasher
	tokens                ports.SessionTokens
	clock                 clock.Clock
	log                   *slog.Logger
	auditor               ports.Auditor
	sessionTTL            time.Duration
	idleTTL               time.Duration
	maxSessions           int
	registrationOpen      bool
	passwordResetEnabled  bool
	passwordResetTTL      time.Duration
	passwordResetNotifier ports.PasswordResetNotifier
	dummyHash             string
}

type AuthResult struct {
	User     domain.User
	Session  domain.Session
	RawToken string
}

type SessionInfo struct {
	ID         uuid.UUID
	CreatedAt  time.Time
	LastUsedAt *time.Time
	UserAgent  string
	IP         string
	Current    bool
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("auth: store is required")
	}
	if cfg.Hasher == nil {
		return nil, fmt.Errorf("auth: password hasher is required")
	}
	if cfg.Tokens == nil {
		return nil, fmt.Errorf("auth: session token source is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Auditor == nil {
		cfg.Auditor = ports.NoopAuditor{}
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = DefaultSessionTTL
	}
	if cfg.IdleTTL <= 0 {
		cfg.IdleTTL = DefaultIdleTTL
	}
	if cfg.MaxSessions < 0 {
		return nil, fmt.Errorf("auth: max sessions must not be negative")
	}
	if cfg.MaxSessions == 0 {
		cfg.MaxSessions = DefaultMaxSessions
	}
	if cfg.PasswordResetTTL <= 0 {
		cfg.PasswordResetTTL = DefaultPasswordResetTTL
	}
	if cfg.PasswordResetTTL > MaxPasswordResetTTL {
		return nil, fmt.Errorf("auth: password reset TTL must not exceed %s", MaxPasswordResetTTL)
	}
	if cfg.PasswordResetEnabled && cfg.PasswordResetNotifier == nil {
		return nil, fmt.Errorf("auth: password reset notifier is required")
	}
	dummyHash := cfg.Hasher.DummyHash()
	if dummyHash == "" {
		return nil, fmt.Errorf("auth: dummy password hash is required")
	}

	return &Service{
		store:                 cfg.Store,
		hasher:                cfg.Hasher,
		tokens:                cfg.Tokens,
		clock:                 cfg.Clock,
		log:                   cfg.Logger,
		auditor:               cfg.Auditor,
		sessionTTL:            cfg.SessionTTL,
		idleTTL:               cfg.IdleTTL,
		maxSessions:           cfg.MaxSessions,
		registrationOpen:      cfg.RegistrationOpen,
		passwordResetEnabled:  cfg.PasswordResetEnabled,
		passwordResetTTL:      cfg.PasswordResetTTL,
		passwordResetNotifier: cfg.PasswordResetNotifier,
		dummyHash:             dummyHash,
	}, nil
}

func (s *Service) logger(ctx context.Context) *slog.Logger {
	if log := logger.FromContext(ctx); log != nil && log != slog.Default() {
		return log
	}
	return s.log
}

func (s *Service) newSession(userID uuid.UUID, userAgent, ip string, now time.Time) (domain.Session, string, error) {
	id, err := newID()
	if err != nil {
		return domain.Session{}, "", apperrors.Internal(err)
	}

	rawToken, hash, err := s.tokens.Generate()
	if err != nil {
		return domain.Session{}, "", apperrors.Internal(err)
	}

	session := domain.Session{
		ID:        id,
		UserID:    userID,
		TokenHash: hash,
		UserAgent: userAgent,
		IP:        ip,
		CreatedAt: now,
		ExpiresAt: now.Add(s.sessionTTL),
	}
	return session, rawToken, nil
}

func newID() (uuid.UUID, error) {
	return uuid.NewV7()
}

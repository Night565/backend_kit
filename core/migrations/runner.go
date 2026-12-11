package migrations

import (
	"context"
	"database/sql"
	stderrors "errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/Night565/backend_kit/core/logger"
)

type Config struct {
	TableName string

	Verbose bool

	LockTimeout time.Duration

	UnlockTimeout time.Duration
}

type Applied struct {
	Version  int64
	Path     string
	Duration time.Duration
}

type Status struct {
	Version   int64
	Path      string
	Applied   bool
	AppliedAt time.Time
}

type Runner struct {
	provider *goose.Provider
	log      *slog.Logger
}

var tableNamePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

const (
	defaultLockTimeout   = 5 * time.Minute
	defaultUnlockTimeout = time.Minute
)

func New(db *sql.DB, fsys fs.FS, cfg Config, log *slog.Logger) (*Runner, error) {
	if db == nil {
		return nil, fmt.Errorf("migrations: database handle is required")
	}
	if fsys == nil {
		return nil, fmt.Errorf("migrations: filesystem is required")
	}
	if cfg.TableName != "" && !tableNamePattern.MatchString(cfg.TableName) {
		return nil, fmt.Errorf("migrations: invalid table name %q", cfg.TableName)
	}
	if cfg.LockTimeout < 0 {
		return nil, fmt.Errorf("migrations: lock timeout must not be negative")
	}
	if cfg.UnlockTimeout < 0 {
		return nil, fmt.Errorf("migrations: unlock timeout must not be negative")
	}
	if cfg.LockTimeout == 0 {
		cfg.LockTimeout = defaultLockTimeout
	}
	if cfg.UnlockTimeout == 0 {
		cfg.UnlockTimeout = defaultUnlockTimeout
	}
	if log == nil {
		log = logger.Nop()
	}

	locker, err := lock.NewPostgresSessionLocker(
		lock.WithLockTimeout(1, lockSeconds(cfg.LockTimeout)),
		lock.WithUnlockTimeout(1, lockSeconds(cfg.UnlockTimeout)),
	)
	if err != nil {
		return nil, fmt.Errorf("migrations: create lock: %w", err)
	}

	opts := []goose.ProviderOption{
		goose.WithLogger(gooseLogger{log: log}),
		goose.WithVerbose(cfg.Verbose),
		goose.WithSessionLocker(locker),
		goose.WithAllowOutofOrder(true),
	}
	if cfg.TableName != "" {
		opts = append(opts, goose.WithTableName(cfg.TableName))
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, db, fsys, opts...)
	if err != nil {
		if stderrors.Is(err, goose.ErrNoMigrations) {
			return &Runner{log: log}, nil
		}
		return nil, fmt.Errorf("migrations: initialize provider: %w", err)
	}
	return &Runner{provider: provider, log: log}, nil
}

func lockSeconds(timeout time.Duration) uint64 {
	seconds := uint64(timeout / time.Second)
	if timeout%time.Second != 0 {
		seconds++
	}
	if seconds == 0 {
		seconds = 1
	}
	return seconds
}

func (r *Runner) Up(ctx context.Context) ([]Applied, error) {
	if r.provider == nil {
		return nil, nil
	}
	results, err := r.provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrations: up: %w", err)
	}
	return r.convert(results), nil
}

func (r *Runner) Down(ctx context.Context) (*Applied, error) {
	if r.provider == nil {
		return nil, nil
	}
	result, err := r.provider.Down(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrations: down: %w", err)
	}
	applied := toApplied(result)
	r.log.Info("migration rolled back", "version", applied.Version, "file", applied.Path, "duration", applied.Duration)
	return &applied, nil
}

func (r *Runner) Status(ctx context.Context) ([]Status, error) {
	if r.provider == nil {
		return nil, nil
	}
	statuses, err := r.provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrations: status: %w", err)
	}
	out := make([]Status, 0, len(statuses))
	for _, status := range statuses {
		out = append(out, Status{
			Version:   status.Source.Version,
			Path:      status.Source.Path,
			Applied:   status.State == goose.StateApplied,
			AppliedAt: status.AppliedAt,
		})
	}
	return out, nil
}

func (r *Runner) Version(ctx context.Context) (int64, error) {
	if r.provider == nil {
		return 0, nil
	}
	version, err := r.provider.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("migrations: version: %w", err)
	}
	return version, nil
}

func (r *Runner) HasPending(ctx context.Context) (bool, error) {
	if r.provider == nil {
		return false, nil
	}
	pending, err := r.provider.HasPending(ctx)
	if err != nil {
		return false, fmt.Errorf("migrations: pending: %w", err)
	}
	return pending, nil
}

func (r *Runner) convert(results []*goose.MigrationResult) []Applied {
	applied := make([]Applied, 0, len(results))
	for _, result := range results {
		entry := toApplied(result)
		r.log.Info("migration applied", "version", entry.Version, "file", entry.Path, "duration", entry.Duration)
		applied = append(applied, entry)
	}
	return applied
}

func toApplied(result *goose.MigrationResult) Applied {
	if result == nil || result.Source == nil {
		return Applied{}
	}
	return Applied{
		Version:  result.Source.Version,
		Path:     result.Source.Path,
		Duration: result.Duration,
	}
}

type gooseLogger struct {
	log *slog.Logger
}

func (l gooseLogger) Fatalf(format string, args ...any) {
	l.log.Error(fmt.Sprintf(format, args...))
}

func (l gooseLogger) Printf(format string, args ...any) {
	l.log.Info(fmt.Sprintf(format, args...))
}

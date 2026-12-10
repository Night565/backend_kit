// Package migrations wraps pressly/goose so that every application and module
// uses the same SQL-first migration runner.
//
// Migrations are embedded in the binary (or read from disk in development) and
// are applied by a separate command during release, never automatically on
// application start.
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

	"github.com/Night565/backend_kit/core/logger"
)

// Config controls the migration runner.
type Config struct {
	// TableName is the goose history table. Defaults to goose_db_version.
	TableName string
	// Verbose logs every migration action emitted by goose.
	Verbose bool
}

// Applied describes one migration that was applied or rolled back.
type Applied struct {
	Version  int64
	Path     string
	Duration time.Duration
}

// Status describes a migration known to the runner.
type Status struct {
	Version   int64
	Path      string
	Applied   bool
	AppliedAt time.Time
}

// Runner applies migrations from an fs.FS rooted at the migrations directory.
type Runner struct {
	provider *goose.Provider
	log      *slog.Logger
}

var tableNamePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// New builds a runner. fsys must be rooted at the directory that contains the
// .sql migration files, for example fs.Sub(embedded, "migrations"). When the
// filesystem contains no migrations, the runner becomes a no-op so applications
// without modules still start.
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
	if log == nil {
		log = logger.Nop()
	}

	opts := []goose.ProviderOption{
		goose.WithLogger(gooseLogger{log: log}),
		goose.WithVerbose(cfg.Verbose),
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

// Up applies all pending migrations in version order.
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

// Down rolls back the most recent migration.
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

// Status returns every migration known to the filesystem with its applied
// state.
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

// Version returns the current database migration version.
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

// HasPending reports whether migrations remain to be applied.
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

// gooseLogger adapts goose output to slog. Fatalf must never terminate the
// process; the provider returns errors to the caller instead.
type gooseLogger struct {
	log *slog.Logger
}

func (l gooseLogger) Fatalf(format string, args ...any) {
	l.log.Error(fmt.Sprintf(format, args...))
}

func (l gooseLogger) Printf(format string, args ...any) {
	l.log.Info(fmt.Sprintf(format, args...))
}

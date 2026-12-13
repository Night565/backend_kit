package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/access"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/cart"
	"github.com/Night565/backend_kit/modules/catalog"
	"github.com/Night565/backend_kit/modules/content"
	"github.com/Night565/backend_kit/modules/forms"
	"github.com/Night565/backend_kit/modules/media"
	"github.com/Night565/backend_kit/modules/notifications"
	"github.com/Night565/backend_kit/modules/orders"
	"github.com/Night565/backend_kit/modules/seo"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
	demomigrations "github.com/Night565/backend_kit/templates/company-site/migrations"
)

const usage = `usage: migrate <command> [flags]

commands:
  up       apply all pending migrations
  down     roll back the most recent migration
  status   list migrations and their state
  version  print the current database version

flags:
  -timeout         overall migration timeout (default 10m)
  -lock-timeout    advisory lock wait timeout (default 5m)
  -unlock-timeout  advisory lock release timeout (default 1m)
`

const (
	defaultMigrateTimeout = 10 * time.Minute
	defaultLockTimeout    = 5 * time.Minute
	defaultUnlockTimeout  = time.Minute
)

func validateTimeouts(timeout, lockTimeout, unlockTimeout time.Duration) error {
	if timeout <= lockTimeout+unlockTimeout {
		return fmt.Errorf("timeout %s must exceed lock-timeout+unlock-timeout (%s)", timeout, lockTimeout+unlockTimeout)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("a command is required")
	}

	command := os.Args[1]
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	timeout := flags.Duration("timeout", defaultMigrateTimeout, "overall migration timeout")
	lockTimeout := flags.Duration("lock-timeout", defaultLockTimeout, "advisory lock wait timeout")
	unlockTimeout := flags.Duration("unlock-timeout", defaultUnlockTimeout, "advisory lock release timeout")
	if err := flags.Parse(os.Args[2:]); err != nil {
		return err
	}
	if *timeout <= 0 || *lockTimeout <= 0 || *unlockTimeout <= 0 {
		return errors.New("timeouts must be positive")
	}
	if err := validateTimeouts(*timeout, *lockTimeout, *unlockTimeout); err != nil {
		return err
	}

	cfg, err := appconfig.Load()
	if err != nil {
		return err
	}

	dsn, err := cfg.DSN()
	if err != nil {
		return err
	}

	log, err := logger.New(logger.Config{Level: cfg.Log.Level, Format: "text"})
	if err != nil {
		return err
	}

	db, err := database.OpenSQL(dsn.Reveal())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	runner, err := kitmigrations.NewMulti(db, []kitmigrations.Source{
		{Name: "company-site", FS: demomigrations.FS, MinVersion: 1, MaxVersion: 999},
		{Name: "auth", FS: auth.Migrations(), MinVersion: 1000, MaxVersion: 1999},
		{Name: "access", FS: access.Migrations(), MinVersion: 2000, MaxVersion: 2999},
		{Name: "media", FS: media.Migrations(), MinVersion: 3000, MaxVersion: 3999},
		{Name: "forms", FS: forms.Migrations(), MinVersion: 4000, MaxVersion: 4999},
		{Name: "content", FS: content.Migrations(), MinVersion: 5000, MaxVersion: 5999},
		{Name: "catalog", FS: catalog.Migrations(), MinVersion: 8000, MaxVersion: 8999},
		{Name: "cart", FS: cart.Migrations(), MinVersion: 9000, MaxVersion: 9999},
		{Name: "orders", FS: orders.Migrations(), MinVersion: 10000, MaxVersion: 10999},
		{Name: "seo", FS: seo.Migrations(), MinVersion: 6000, MaxVersion: 6999},
		{Name: "notifications", FS: notifications.Migrations(), MinVersion: 7000, MaxVersion: 7999},
	}, kitmigrations.Config{
		Verbose:       cfg.Log.Level == "debug",
		LockTimeout:   *lockTimeout,
		UnlockTimeout: *unlockTimeout,
	}, log)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	switch command {
	case "up":
		applied, err := runner.Up(ctx)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			fmt.Println("no pending migrations")
			return nil
		}
		for _, migration := range applied {
			fmt.Printf("applied %d %s (%s)\n", migration.Version, migration.Path, migration.Duration.Round(time.Millisecond))
		}
		return nil

	case "down":
		rolledBack, err := runner.Down(ctx)
		if err != nil {
			return err
		}
		if rolledBack == nil {
			fmt.Println("no migrations to roll back")
			return nil
		}
		fmt.Printf("rolled back %d %s\n", rolledBack.Version, rolledBack.Path)
		return nil

	case "status":
		statuses, err := runner.Status(ctx)
		if err != nil {
			return err
		}
		if len(statuses) == 0 {
			fmt.Println("no migrations found")
			return nil
		}
		fmt.Printf("%-8s %-8s %s\n", "VERSION", "STATE", "FILE")
		for _, status := range statuses {
			state := "pending"
			if status.Applied {
				state = "applied"
			}
			fmt.Printf("%-8d %-8s %s\n", status.Version, state, status.Path)
		}
		return nil

	case "version":
		version, err := runner.Version(ctx)
		if err != nil {
			return err
		}
		fmt.Println(version)
		return nil

	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", command)
	}
}

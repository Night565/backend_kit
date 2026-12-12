package main

import (
	"context"
	"errors"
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

	"github.com/Night565/backend_kit/examples/company-site/internal/appconfig"
	demomigrations "github.com/Night565/backend_kit/examples/company-site/migrations"
)

const usage = `usage: migrate <command>

commands:
  up       apply all pending migrations
  down     roll back the most recent migration
  status   list migrations and their state
  version  print the current database version
`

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
		{Name: "company-site", FS: demomigrations.FS},
		{Name: "auth", FS: auth.Migrations()},
		{Name: "access", FS: access.Migrations()},
		{Name: "media", FS: media.Migrations()},
		{Name: "forms", FS: forms.Migrations()},
		{Name: "content", FS: content.Migrations()},
		{Name: "catalog", FS: catalog.Migrations()},
		{Name: "cart", FS: cart.Migrations()},
		{Name: "orders", FS: orders.Migrations()},
		{Name: "seo", FS: seo.Migrations()},
		{Name: "notifications", FS: notifications.Migrations()},
	}, kitmigrations.Config{
		Verbose: cfg.Log.Level == "debug",
	}, log)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	switch os.Args[1] {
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
		return fmt.Errorf("unknown command %q", os.Args[1])
	}
}

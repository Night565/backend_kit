package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/templates/company-site/internal/bootstrap"
)

const usage = `usage: access set -role user -permissions permission.one,permission.two

Replaces the permission set of a role. The admin role is always a superuser.
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "access:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 || os.Args[1] != "set" {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("set command is required")
	}

	flags := flag.NewFlagSet("set", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	role := flags.String("role", "user", "role name: user or admin")
	permissions := flags.String("permissions", "", "comma-separated permission list")
	timeout := flags.Duration("timeout", 30*time.Second, "database operation timeout")
	if err := flags.Parse(os.Args[2:]); err != nil {
		return err
	}
	if *timeout <= 0 {
		return errors.New("-timeout must be positive")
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

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	pool, err := database.Open(ctx, database.Config{
		DSN:              dsn.Reveal(),
		MaxConns:         1,
		ConnectTimeout:   cfg.Postgres.ConnectTimeout,
		StatementTimeout: cfg.Postgres.StatementTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	module, err := bootstrap.NewAccessModule(cfg, log, pool, clock.New())
	if err != nil {
		return err
	}

	set, err := module.SetRolePermissions(ctx, *role, splitPermissions(*permissions))
	if err != nil {
		return err
	}

	fmt.Printf("role=%s permissions=%s\n", *role, strings.Join(set.Permissions, ","))
	return nil
}

func splitPermissions(raw string) []string {
	parts := strings.Split(raw, ",")
	permissions := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			permissions = append(permissions, value)
		}
	}
	return permissions
}

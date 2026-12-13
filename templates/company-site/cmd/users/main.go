package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
	"github.com/Night565/backend_kit/templates/company-site/internal/bootstrap"
)

const usage = `usage: users create -email user@example.com [-role user|admin]

The password is read from stdin. Example:
  printf 'correct horse battery staple' | go run ./templates/company-site/cmd/users create -email user@example.com
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "users:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 || os.Args[1] != "create" {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("create command is required")
	}

	flags := flag.NewFlagSet("create", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	email := flags.String("email", "", "user email")
	role := flags.String("role", string(auth.RoleUser), "user or admin")
	if err := flags.Parse(os.Args[2:]); err != nil {
		return err
	}
	if strings.TrimSpace(*email) == "" {
		return errors.New("-email is required")
	}

	password, err := readPassword()
	if err != nil {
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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.Open(ctx, database.Config{
		DSN:              dsn.Reveal(),
		MaxConns:         cfg.Postgres.MaxConns,
		MinConns:         cfg.Postgres.MinConns,
		ConnectTimeout:   cfg.Postgres.ConnectTimeout,
		StatementTimeout: cfg.Postgres.StatementTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	cfg.Auth.PasswordReset.Enabled = false
	module, err := bootstrap.NewAuthModule(cfg, log, pool, clock.New(), nil, nil)
	if err != nil {
		return err
	}

	user, err := module.CreateUser(ctx, auth.CreateUserInput{
		Email:    *email,
		Password: password,
		Role:     auth.Role(*role),
	})
	if err != nil {
		return err
	}

	fmt.Printf("created user %s email=%s role=%s\n", user.ID, user.Email, user.Role)
	return nil
}

func readPassword() (string, error) {
	_, _ = fmt.Fprint(os.Stderr, "password: ")

	data, err := io.ReadAll(io.LimitReader(os.Stdin, 4096))
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}

	password := strings.TrimRight(string(data), "\r\n")
	if password == "" {
		return "", errors.New("password is required on stdin")
	}
	return password, nil
}

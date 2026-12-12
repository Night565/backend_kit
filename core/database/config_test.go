package database_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/database"
)

func TestConfigValidate(t *testing.T) {
	cases := []struct {
		name    string
		config  database.Config
		wantErr string
	}{
		{
			name:    "missing dsn",
			config:  database.Config{},
			wantErr: "dsn is required",
		},
		{
			name:    "blank dsn",
			config:  database.Config{DSN: "   "},
			wantErr: "dsn is required",
		},
		{
			name:    "min exceeds max",
			config:  database.Config{DSN: "postgres://localhost/db", MaxConns: 2, MinConns: 5},
			wantErr: "must not exceed",
		},
		{
			name:    "min exceeds default max",
			config:  database.Config{DSN: "postgres://localhost/db", MinConns: 11},
			wantErr: "default max_conns",
		},
		{
			name:    "negative max conns",
			config:  database.Config{DSN: "postgres://localhost/db", MaxConns: -1},
			wantErr: "must not be negative",
		},
		{
			name:    "negative duration",
			config:  database.Config{DSN: "postgres://localhost/db", ConnectTimeout: -time.Second},
			wantErr: "durations must not be negative",
		},
		{
			name:    "negative statement timeout",
			config:  database.Config{DSN: "postgres://localhost/db", StatementTimeout: -time.Second},
			wantErr: "statement_timeout must not be negative",
		},
		{
			name:   "valid",
			config: database.Config{DSN: "postgres://localhost/db", MaxConns: 10, MinConns: 1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.config.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q does not contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestOpenRejectsInvalidDSN(t *testing.T) {
	_, err := database.Open(context.Background(), database.Config{
		DSN:            "postgres://user:supersecret@host:not-a-port/db",
		ConnectTimeout: time.Second,
	})
	if err == nil {
		t.Fatal("expected a parse error")
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Fatalf("error leaked the password: %v", err)
	}
}

func TestOpenSQLRequiresDSN(t *testing.T) {
	if _, err := database.OpenSQL(" "); err == nil {
		t.Fatal("expected an error")
	}
}

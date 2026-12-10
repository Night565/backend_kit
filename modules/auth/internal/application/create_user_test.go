package application

import (
	"context"
	stderrors "errors"
	"testing"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

func TestCreateUser(t *testing.T) {
	tests := []struct {
		name     string
		role     domain.Role
		wantRole domain.Role
	}{
		{name: "explicit admin", role: domain.RoleAdmin, wantRole: domain.RoleAdmin},
		{name: "empty defaults to user", role: "", wantRole: domain.RoleUser},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ts := newTestService(t, false)

			user, err := ts.service.CreateUser(context.Background(), CreateUserInput{
				Email:    " Admin@Example.COM ",
				Password: "password123",
				Role:     test.role,
			})
			if err != nil {
				t.Fatalf("CreateUser() error = %v", err)
			}
			if got, want := user.Email.String(), "admin@example.com"; got != want {
				t.Fatalf("email = %q, want %q", got, want)
			}
			if user.Role != test.wantRole {
				t.Fatalf("role = %q, want %q", user.Role, test.wantRole)
			}
			if user.PasswordHash != "hash:password123" {
				t.Fatalf("password hash = %q", user.PasswordHash)
			}
			if ts.store.inTxCalls != 0 {
				t.Fatal("admin user creation must not open a transaction")
			}
			if len(ts.store.sessions.byID) != 0 {
				t.Fatal("admin user creation must not create a session")
			}
		})
	}
}

func TestCreateUserValidation(t *testing.T) {
	tests := []struct {
		name  string
		input CreateUserInput
		field string
		code  string
	}{
		{
			name:  "invalid email",
			input: CreateUserInput{Email: "bad", Password: "password123"},
			field: "email",
			code:  "email",
		},
		{
			name:  "short password",
			input: CreateUserInput{Email: "user@example.com", Password: "short"},
			field: "password",
			code:  "min",
		},
		{
			name:  "invalid role",
			input: CreateUserInput{Email: "user@example.com", Password: "password123", Role: domain.Role("owner")},
			field: "role",
			code:  "oneof",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ts := newTestService(t, false)
			_, err := ts.service.CreateUser(context.Background(), test.input)
			requireDetail(t, err, test.field, test.code)
		})
	}
}

func TestCreateUserConflict(t *testing.T) {
	ts := newTestService(t, false)
	ts.addUser("user@example.com", "password123", domain.RoleUser)

	_, err := ts.service.CreateUser(context.Background(), CreateUserInput{
		Email:    "USER@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeConflict)
}

func TestCreateUserHashError(t *testing.T) {
	ts := newTestService(t, false)
	ts.hasher.hashErr = stderrors.New("hash failed")

	_, err := ts.service.CreateUser(context.Background(), CreateUserInput{
		Email:    "user@example.com",
		Password: "password123",
	})
	requireCode(t, err, apperrors.CodeInternal)
}

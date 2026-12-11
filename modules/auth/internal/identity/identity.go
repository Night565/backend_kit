package identity

import (
	"context"

	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

type Identity struct {
	User     domain.User
	Session  domain.Session
	RawToken string
}

type contextKey struct{}

func With(ctx context.Context, value Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, value)
}

func From(ctx context.Context) (Identity, bool) {
	value, ok := ctx.Value(contextKey{}).(Identity)
	return value, ok
}

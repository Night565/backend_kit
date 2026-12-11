package application

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

func TestRequestPasswordReset(t *testing.T) {
	notifier := &fakeNotifier{}
	ts := newResetTestService(t, notifier, time.Hour)
	user := ts.addUser("User@Example.com", "password123", domain.RoleUser)

	err := ts.service.RequestPasswordReset(context.Background(), RequestPasswordResetInput{
		Email:     " User@Example.com ",
		IP:        "192.0.2.1",
		UserAgent: "test-agent",
	})
	if err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}

	if len(ts.store.passwordResets.byID) != 1 {
		t.Fatalf("resets = %d, want 1", len(ts.store.passwordResets.byID))
	}
	if len(notifier.events) != 1 {
		t.Fatalf("notifier events = %d, want 1", len(notifier.events))
	}
	event := notifier.events[0]
	if event.UserID != user.ID || event.Email != "user@example.com" || event.Token == "" {
		t.Fatalf("event = %+v", event)
	}
	if !event.ExpiresAt.Equal(ts.now.Add(time.Hour)) {
		t.Fatalf("expires at = %v", event.ExpiresAt)
	}
	if !ts.auditor.has("password_reset_requested", ports.AuditOutcomeSuccess, "") {
		t.Fatalf("audit = %+v", ts.auditor.events)
	}
}

func TestRequestPasswordResetUnknownEmail(t *testing.T) {
	notifier := &fakeNotifier{}
	ts := newResetTestService(t, notifier, time.Hour)

	err := ts.service.RequestPasswordReset(context.Background(), RequestPasswordResetInput{
		Email: "missing@example.com",
	})
	if err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if len(ts.store.passwordResets.byID) != 0 || len(notifier.events) != 0 {
		t.Fatal("unknown email must not create a reset")
	}
	if !ts.auditor.has("password_reset_requested", ports.AuditOutcomeFailure, "unknown_email") {
		t.Fatalf("audit = %+v", ts.auditor.events)
	}
}

func TestRequestPasswordResetDisabledUser(t *testing.T) {
	notifier := &fakeNotifier{}
	ts := newResetTestService(t, notifier, time.Hour)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	user.Status = domain.UserStatusDisabled
	ts.store.users.byID[user.ID] = user

	if err := ts.service.RequestPasswordReset(context.Background(), RequestPasswordResetInput{
		Email: user.Email.String(),
	}); err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if len(ts.store.passwordResets.byID) != 0 || len(notifier.events) != 0 {
		t.Fatal("disabled user must not receive a reset")
	}
	if !ts.auditor.has("password_reset_requested", ports.AuditOutcomeFailure, "disabled") {
		t.Fatalf("audit = %+v", ts.auditor.events)
	}
}

func TestRequestPasswordResetNotificationFailure(t *testing.T) {
	notifier := &fakeNotifier{err: stderrors.New("smtp unavailable")}
	ts := newResetTestService(t, notifier, time.Hour)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)

	if err := ts.service.RequestPasswordReset(context.Background(), RequestPasswordResetInput{
		Email: user.Email.String(),
	}); err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if len(ts.store.passwordResets.byID) != 1 {
		t.Fatal("reset must be stored even when notification fails")
	}
	if !ts.auditor.has("password_reset_requested", ports.AuditOutcomeSuccess, "") {
		t.Fatalf("audit = %+v", ts.auditor.events)
	}
}

func TestResetPassword(t *testing.T) {
	notifier := &fakeNotifier{}
	ts := newResetTestService(t, notifier, time.Hour)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)
	session := ts.addSession(user.ID, "session-token", ts.now, nil, ts.now.Add(time.Hour))

	if err := ts.service.RequestPasswordReset(context.Background(), RequestPasswordResetInput{
		Email: user.Email.String(),
	}); err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	token := notifier.events[0].Token

	if err := ts.service.ResetPassword(context.Background(), ResetPasswordInput{
		Token:       token,
		NewPassword: "newpassword123",
		IP:          "192.0.2.1",
	}); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}

	updated := ts.store.users.byID[user.ID]
	if updated.PasswordHash != "hash:newpassword123" {
		t.Fatalf("password hash = %q", updated.PasswordHash)
	}
	if len(ts.store.sessions.byID) != 0 {
		t.Fatalf("sessions = %d, want 0", len(ts.store.sessions.byID))
	}
	if _, ok := ts.store.sessions.byID[session.ID]; ok {
		t.Fatal("session must be revoked")
	}
	if ts.store.passwordResets.byID[resetID(t, ts)].UsedAt == nil {
		t.Fatal("reset must be marked used")
	}
	if !ts.auditor.has("password_reset", ports.AuditOutcomeSuccess, "") {
		t.Fatalf("audit = %+v", ts.auditor.events)
	}

	err := ts.service.ResetPassword(context.Background(), ResetPasswordInput{
		Token:       token,
		NewPassword: "anotherpassword123",
	})
	requireCode(t, err, apperrors.CodeInvalidRequest)
	if ts.store.users.byID[user.ID].PasswordHash != "hash:newpassword123" {
		t.Fatal("used token must not change the password again")
	}
}

func TestRequestPasswordResetInvalidatesPreviousToken(t *testing.T) {
	notifier := &fakeNotifier{}
	ts := newResetTestService(t, notifier, time.Hour)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)

	for i := 0; i < 2; i++ {
		if err := ts.service.RequestPasswordReset(context.Background(), RequestPasswordResetInput{
			Email: user.Email.String(),
		}); err != nil {
			t.Fatalf("RequestPasswordReset() error = %v", err)
		}
	}
	if len(notifier.events) != 2 {
		t.Fatalf("notifier events = %d, want 2", len(notifier.events))
	}

	err := ts.service.ResetPassword(context.Background(), ResetPasswordInput{
		Token:       notifier.events[0].Token,
		NewPassword: "newpassword123",
	})
	requireCode(t, err, apperrors.CodeInvalidRequest)

	if err := ts.service.ResetPassword(context.Background(), ResetPasswordInput{
		Token:       notifier.events[1].Token,
		NewPassword: "newpassword123",
	}); err != nil {
		t.Fatalf("ResetPassword() latest token error = %v", err)
	}
}

func TestResetPasswordExpired(t *testing.T) {
	notifier := &fakeNotifier{}
	ts := newResetTestService(t, notifier, time.Hour)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)

	if err := ts.service.RequestPasswordReset(context.Background(), RequestPasswordResetInput{
		Email: user.Email.String(),
	}); err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	token := notifier.events[0].Token
	ts.clock.Advance(2 * time.Hour)

	err := ts.service.ResetPassword(context.Background(), ResetPasswordInput{
		Token:       token,
		NewPassword: "newpassword123",
	})
	requireCode(t, err, apperrors.CodeInvalidRequest)
	if ts.store.users.byID[user.ID].PasswordHash != "hash:password123" {
		t.Fatal("expired token must not change the password")
	}
}

func TestResetPasswordInvalidToken(t *testing.T) {
	ts := newResetTestService(t, &fakeNotifier{}, time.Hour)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)

	err := ts.service.ResetPassword(context.Background(), ResetPasswordInput{
		Token:       "missing",
		NewPassword: "newpassword123",
	})
	requireCode(t, err, apperrors.CodeInvalidRequest)
	if ts.store.users.byID[user.ID].PasswordHash != "hash:password123" {
		t.Fatal("invalid token must not change the password")
	}
}

func TestCleanupPasswordResetsAndSessions(t *testing.T) {
	ts := newTestService(t, false)
	user := ts.addUser("user@example.com", "password123", domain.RoleUser)

	old := ts.now.Add(-2 * time.Hour)
	ts.store.passwordResets.byID[uuid.New()] = domain.PasswordReset{
		UserID:    user.ID,
		ExpiresAt: old,
	}
	ts.store.sessions.byID[uuid.New()] = domain.Session{
		UserID:    user.ID,
		ExpiresAt: old,
	}

	cleaner, err := NewCleaner(CleanupConfig{
		Store:     ts.store,
		Clock:     ts.clock,
		Logger:    logger.Nop(),
		Retention: time.Hour,
	})
	if err != nil {
		t.Fatalf("NewCleaner() error = %v", err)
	}
	result, err := cleaner.Run(context.Background(), CleanupOptions{Batch: 10})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.PasswordResets != 1 || result.Sessions != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func newResetTestService(t *testing.T, notifier ports.PasswordResetNotifier, ttl time.Duration) *testService {
	t.Helper()
	return newTestService(t, false, func(cfg *Config) {
		cfg.PasswordResetEnabled = true
		cfg.PasswordResetTTL = ttl
		cfg.PasswordResetNotifier = notifier
	})
}

func resetID(t *testing.T, ts *testService) uuid.UUID {
	t.Helper()
	for id := range ts.store.passwordResets.byID {
		return id
	}
	t.Fatal("password reset not found")
	return uuid.Nil
}

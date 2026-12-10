package domain

import (
	"testing"
	"time"
)

func TestSessionExpired(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	session := Session{ExpiresAt: now}

	if !session.Expired(now) {
		t.Fatal("session must be expired at expires_at")
	}
	if session.Expired(now.Add(-time.Second)) {
		t.Fatal("session must be active before expires_at")
	}
}

func TestSessionNeedsTouch(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	neverUsed := Session{}
	if !neverUsed.NeedsTouch(now) {
		t.Fatal("session without last_used_at must be touched")
	}

	recent := now.Add(-30 * time.Second)
	session := Session{LastUsedAt: &recent}
	if session.NeedsTouch(now) {
		t.Fatal("recently touched session must not be touched")
	}

	old := now.Add(-2 * time.Minute)
	session.LastUsedAt = &old
	if !session.NeedsTouch(now) {
		t.Fatal("session older than interval must be touched")
	}
}

func TestSessionInactive(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	idleTTL := 24 * time.Hour

	expired := Session{ExpiresAt: now.Add(-time.Second), CreatedAt: now}
	if !expired.Inactive(now, idleTTL) {
		t.Fatal("expired session must be inactive")
	}

	idle := Session{CreatedAt: now.Add(-25 * time.Hour), ExpiresAt: now.Add(time.Hour)}
	if !idle.Inactive(now, idleTTL) {
		t.Fatal("idle session must be inactive")
	}

	lastUsed := now.Add(-time.Hour)
	active := Session{CreatedAt: now.Add(-25 * time.Hour), LastUsedAt: &lastUsed, ExpiresAt: now.Add(time.Hour)}
	if active.Inactive(now, idleTTL) {
		t.Fatal("recently used session must be active")
	}

	if active.Inactive(now, 0) {
		t.Fatal("zero idle TTL must disable idle expiration")
	}
}

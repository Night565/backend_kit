package postgres_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	stderrors "errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/auth/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
	authmigrations "github.com/Night565/backend_kit/modules/auth/migrations"
)

var (
	testPool  *pgxpool.Pool
	testStore *postgres.Store
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		os.Exit(m.Run())
	}
	os.Exit(runTests(m, dsn))
}

func runTests(m *testing.M, dsn string) int {
	ctx := context.Background()

	admin, err := database.OpenSQL(dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: open admin database: %v\n", err)
		return 1
	}
	defer func() { _ = admin.Close() }()

	schema := "auth_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: create schema: %v\n", err)
		return 1
	}
	defer func() {
		_, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: build dsn: %v\n", err)
		return 1
	}

	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: open migration database: %v\n", err)
		return 1
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.New(migrationDB, authmigrations.FS, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: create migration runner: %v\n", err)
		return 1
	}
	if _, err := runner.Up(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: apply migrations: %v\n", err)
		return 1
	}

	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: open pool: %v\n", err)
		return 1
	}
	defer pool.Close()

	store, err := postgres.NewStore(pool)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres test: create store: %v\n", err)
		return 1
	}

	testPool = pool
	testStore = store
	return m.Run()
}

func dsnWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func freshStore(t *testing.T) *postgres.Store {
	t.Helper()

	if testStore == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	if _, err := testPool.Exec(context.Background(), "TRUNCATE auth_sessions, auth_users CASCADE"); err != nil {
		t.Fatalf("truncate auth tables: %v", err)
	}
	return testStore
}

func newTestUser(t *testing.T) domain.User {
	t.Helper()

	email, err := values.NewEmail(uniqueEmail())
	if err != nil {
		t.Fatalf("NewEmail() error = %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)

	return domain.User{
		ID:           newTestID(t),
		Email:        email,
		PasswordHash: "hash-v1",
		Role:         domain.RoleUser,
		Status:       domain.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func newTestSession(t *testing.T, userID uuid.UUID, rawToken string, createdAt time.Time) domain.Session {
	t.Helper()

	tokenSum := sha256.Sum256([]byte(rawToken))

	return domain.Session{
		ID:        newTestID(t),
		UserID:    userID,
		TokenHash: tokenSum[:],
		UserAgent: "test-agent",
		IP:        "203.0.113.10",
		CreatedAt: createdAt.UTC().Truncate(time.Microsecond),
		ExpiresAt: createdAt.Add(time.Hour).UTC().Truncate(time.Microsecond),
	}
}

func newTestID(t *testing.T) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("NewV7() error = %v", err)
	}
	return id
}

func uniqueEmail() string {
	return uuid.NewString() + "@example.com"
}

func assertUser(t *testing.T, want, got domain.User) {
	t.Helper()

	if got.ID != want.ID {
		t.Fatalf("user ID = %v, want %v", got.ID, want.ID)
	}
	if !got.Email.Equal(want.Email) {
		t.Fatalf("user email = %q, want %q", got.Email, want.Email)
	}
	if got.PasswordHash != want.PasswordHash {
		t.Fatalf("user password hash = %q, want %q", got.PasswordHash, want.PasswordHash)
	}
	if got.Role != want.Role {
		t.Fatalf("user role = %q, want %q", got.Role, want.Role)
	}
	if got.Status != want.Status {
		t.Fatalf("user status = %q, want %q", got.Status, want.Status)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("user created at = %v, want %v", got.CreatedAt, want.CreatedAt)
	}
	if !got.UpdatedAt.Equal(want.UpdatedAt) {
		t.Fatalf("user updated at = %v, want %v", got.UpdatedAt, want.UpdatedAt)
	}
}

func assertSession(t *testing.T, want, got domain.Session) {
	t.Helper()

	if got.ID != want.ID {
		t.Fatalf("session ID = %v, want %v", got.ID, want.ID)
	}
	if got.UserID != want.UserID {
		t.Fatalf("session user ID = %v, want %v", got.UserID, want.UserID)
	}
	if !bytes.Equal(got.TokenHash, want.TokenHash) {
		t.Fatal("session token hash mismatch")
	}
	if got.UserAgent != want.UserAgent {
		t.Fatalf("session user agent = %q, want %q", got.UserAgent, want.UserAgent)
	}
	if got.IP != want.IP {
		t.Fatalf("session IP = %q, want %q", got.IP, want.IP)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("session created at = %v, want %v", got.CreatedAt, want.CreatedAt)
	}
	if !got.ExpiresAt.Equal(want.ExpiresAt) {
		t.Fatalf("session expires at = %v, want %v", got.ExpiresAt, want.ExpiresAt)
	}
}

func TestUserRepositoryCreateAndFind(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()
	user := newTestUser(t)

	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	byID, err := store.Users().ByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("ByID() error = %v", err)
	}
	assertUser(t, user, byID)

	byEmail, err := store.Users().ByEmail(ctx, user.Email)
	if err != nil {
		t.Fatalf("ByEmail() error = %v", err)
	}
	assertUser(t, user, byEmail)

	uppercase, err := values.NewEmail(strings.ToUpper(user.Email.String()))
	if err != nil {
		t.Fatalf("NewEmail() error = %v", err)
	}
	byUppercase, err := store.Users().ByEmail(ctx, uppercase)
	if err != nil {
		t.Fatalf("ByEmail() with uppercase error = %v", err)
	}
	assertUser(t, user, byUppercase)
}

func TestUserRepositoryDuplicateEmail(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()
	user := newTestUser(t)

	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	duplicate := user
	duplicate.ID = newTestID(t)
	if err := store.Users().Create(ctx, duplicate); !stderrors.Is(err, ports.ErrConflict) {
		t.Fatalf("error = %v, want %v", err, ports.ErrConflict)
	}
}

func TestUserRepositoryNotFound(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()

	if _, err := store.Users().ByID(ctx, newTestID(t)); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("ByID error = %v, want %v", err, ports.ErrNotFound)
	}

	email, err := values.NewEmail(uniqueEmail())
	if err != nil {
		t.Fatalf("NewEmail() error = %v", err)
	}
	if _, err := store.Users().ByEmail(ctx, email); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("ByEmail error = %v, want %v", err, ports.ErrNotFound)
	}
}

func TestUserRepositoryUpdatePasswordCAS(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()
	user := newTestUser(t)

	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	updatedAt := time.Now().UTC().Add(time.Minute).Truncate(time.Microsecond)
	updated, err := store.Users().UpdatePassword(ctx, user.ID, "wrong-hash", "hash-v2", updatedAt)
	if err != nil {
		t.Fatalf("UpdatePassword() error = %v", err)
	}
	if updated {
		t.Fatal("UpdatePassword() must not update with a wrong old hash")
	}

	updated, err = store.Users().UpdatePassword(ctx, user.ID, user.PasswordHash, "hash-v2", updatedAt)
	if err != nil {
		t.Fatalf("UpdatePassword() error = %v", err)
	}
	if !updated {
		t.Fatal("UpdatePassword() must update with the correct old hash")
	}

	got, err := store.Users().ByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("ByID() error = %v", err)
	}
	if got.PasswordHash != "hash-v2" {
		t.Fatalf("password hash = %q, want hash-v2", got.PasswordHash)
	}
	if !got.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("updated at = %v, want %v", got.UpdatedAt, updatedAt)
	}
}

func TestStoreInTxCommitAndRollback(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()

	user := newTestUser(t)
	session := newTestSession(t, user.ID, "commit-token", time.Now().UTC())
	err := store.InTx(ctx, func(ctx context.Context, txStore ports.Store) error {
		if err := txStore.Users().Create(ctx, user); err != nil {
			return err
		}
		return txStore.Sessions().Create(ctx, session)
	})
	if err != nil {
		t.Fatalf("InTx() error = %v", err)
	}

	if _, err := store.Users().ByID(ctx, user.ID); err != nil {
		t.Fatalf("ByID() after commit error = %v", err)
	}
	if _, err := store.Sessions().ByTokenHash(ctx, session.TokenHash); err != nil {
		t.Fatalf("ByTokenHash() after commit error = %v", err)
	}

	rollbackUser := newTestUser(t)
	rollbackSession := newTestSession(t, rollbackUser.ID, "rollback-token", time.Now().UTC())
	sentinel := stderrors.New("rollback")
	err = store.InTx(ctx, func(ctx context.Context, txStore ports.Store) error {
		if err := txStore.Users().Create(ctx, rollbackUser); err != nil {
			return err
		}
		if err := txStore.Sessions().Create(ctx, rollbackSession); err != nil {
			return err
		}
		return sentinel
	})
	if !stderrors.Is(err, sentinel) {
		t.Fatalf("InTx() error = %v, want %v", err, sentinel)
	}
	if _, err := store.Users().ByID(ctx, rollbackUser.ID); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("rollback user error = %v, want %v", err, ports.ErrNotFound)
	}
	if _, err := store.Sessions().ByTokenHash(ctx, rollbackSession.TokenHash); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("rollback session error = %v, want %v", err, ports.ErrNotFound)
	}
}

func TestStoreRejectsNestedTransaction(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()

	err := store.InTx(ctx, func(ctx context.Context, txStore ports.Store) error {
		return txStore.InTx(ctx, func(context.Context, ports.Store) error {
			return nil
		})
	})
	if err == nil || !strings.Contains(err.Error(), "nested") {
		t.Fatalf("error = %v, want nested transaction error", err)
	}
}

func TestSessionRepositoryLifecycle(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()
	user := newTestUser(t)
	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatalf("Create() user error = %v", err)
	}

	session := newTestSession(t, user.ID, "lifecycle-token", time.Now().UTC())
	if err := store.Sessions().Create(ctx, session); err != nil {
		t.Fatalf("Create() session error = %v", err)
	}

	got, err := store.Sessions().ByTokenHash(ctx, session.TokenHash)
	if err != nil {
		t.Fatalf("ByTokenHash() error = %v", err)
	}
	assertSession(t, session, got)

	touchedAt := time.Now().UTC().Add(time.Minute).Truncate(time.Microsecond)
	if err := store.Sessions().Touch(ctx, session.ID, touchedAt); err != nil {
		t.Fatalf("Touch() error = %v", err)
	}
	got, err = store.Sessions().ByTokenHash(ctx, session.TokenHash)
	if err != nil {
		t.Fatalf("ByTokenHash() after touch error = %v", err)
	}
	if got.LastUsedAt == nil || !got.LastUsedAt.Equal(touchedAt) {
		t.Fatalf("last used at = %v, want %v", got.LastUsedAt, touchedAt)
	}

	sessions, err := store.Sessions().ListByUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListByUser() error = %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != session.ID {
		t.Fatalf("sessions = %+v, want the created session", sessions)
	}

	deleted, err := store.Sessions().DeleteOwned(ctx, session.ID, newTestID(t))
	if err != nil {
		t.Fatalf("DeleteOwned() error = %v", err)
	}
	if deleted {
		t.Fatal("DeleteOwned() must not delete a foreign session")
	}

	deleted, err = store.Sessions().DeleteOwned(ctx, session.ID, user.ID)
	if err != nil {
		t.Fatalf("DeleteOwned() error = %v", err)
	}
	if !deleted {
		t.Fatal("DeleteOwned() must delete the owned session")
	}
	if _, err := store.Sessions().ByTokenHash(ctx, session.TokenHash); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("ByTokenHash() after delete error = %v, want %v", err, ports.ErrNotFound)
	}
}

func TestSessionRepositoryListOrder(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()
	user := newTestUser(t)
	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatalf("Create() user error = %v", err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	newest := newTestSession(t, user.ID, "newest-token", now)
	older := newTestSession(t, user.ID, "older-token", now.Add(-time.Hour))
	oldest := newTestSession(t, user.ID, "oldest-token", now.Add(-2*time.Hour))

	for _, session := range []domain.Session{newest, older, oldest} {
		if err := store.Sessions().Create(ctx, session); err != nil {
			t.Fatalf("Create() session error = %v", err)
		}
	}

	sessions, err := store.Sessions().ListByUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListByUser() error = %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("sessions = %d, want 3", len(sessions))
	}
	if sessions[0].ID != newest.ID || sessions[1].ID != older.ID || sessions[2].ID != oldest.ID {
		t.Fatal("sessions must be ordered by created_at descending")
	}
}

func TestSessionRepositoryDeleteOthers(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()
	user := newTestUser(t)
	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatalf("Create() user error = %v", err)
	}

	now := time.Now().UTC()
	kept := newTestSession(t, user.ID, "kept-token", now)
	other1 := newTestSession(t, user.ID, "other-1-token", now)
	other2 := newTestSession(t, user.ID, "other-2-token", now)
	for _, session := range []domain.Session{kept, other1, other2} {
		if err := store.Sessions().Create(ctx, session); err != nil {
			t.Fatalf("Create() session error = %v", err)
		}
	}

	if err := store.Sessions().DeleteOthers(ctx, user.ID, kept.ID); err != nil {
		t.Fatalf("DeleteOthers() error = %v", err)
	}

	sessions, err := store.Sessions().ListByUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListByUser() error = %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != kept.ID {
		t.Fatalf("sessions = %+v, want only the kept session", sessions)
	}
}

func TestSessionRepositoryDeleteByUserAndCascade(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()

	first := newTestUser(t)
	second := newTestUser(t)
	for _, user := range []domain.User{first, second} {
		if err := store.Users().Create(ctx, user); err != nil {
			t.Fatalf("Create() user error = %v", err)
		}
	}

	now := time.Now().UTC()
	firstSession := newTestSession(t, first.ID, "first-token", now)
	secondSession := newTestSession(t, second.ID, "second-token", now)
	for _, session := range []domain.Session{firstSession, secondSession} {
		if err := store.Sessions().Create(ctx, session); err != nil {
			t.Fatalf("Create() session error = %v", err)
		}
	}

	if err := store.Sessions().DeleteByUser(ctx, first.ID); err != nil {
		t.Fatalf("DeleteByUser() error = %v", err)
	}
	if _, err := store.Sessions().ByTokenHash(ctx, firstSession.TokenHash); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("first session error = %v, want %v", err, ports.ErrNotFound)
	}
	if _, err := store.Sessions().ByTokenHash(ctx, secondSession.TokenHash); err != nil {
		t.Fatalf("second session error = %v", err)
	}

	if _, err := testPool.Exec(ctx, `DELETE FROM auth_users WHERE id = $1`, second.ID); err != nil {
		t.Fatalf("delete user error = %v", err)
	}
	if _, err := store.Sessions().ByTokenHash(ctx, secondSession.TokenHash); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("cascaded session error = %v, want %v", err, ports.ErrNotFound)
	}
}

func TestSessionRepositoryDeleteByTokenHash(t *testing.T) {
	store := freshStore(t)
	ctx := context.Background()
	user := newTestUser(t)
	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatalf("Create() user error = %v", err)
	}

	session := newTestSession(t, user.ID, "delete-token-hash", time.Now().UTC())
	if err := store.Sessions().Create(ctx, session); err != nil {
		t.Fatalf("Create() session error = %v", err)
	}

	if err := store.Sessions().DeleteByTokenHash(ctx, session.TokenHash); err != nil {
		t.Fatalf("DeleteByTokenHash() error = %v", err)
	}
	if _, err := store.Sessions().ByTokenHash(ctx, session.TokenHash); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("ByTokenHash() error = %v, want %v", err, ports.ErrNotFound)
	}
}

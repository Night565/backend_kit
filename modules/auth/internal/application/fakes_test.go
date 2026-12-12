package application

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
)

type fakeStore struct {
	users          *fakeUserRepo
	sessions       *fakeSessionRepo
	passwordResets *fakePasswordResetRepo
	inTxCalls      int
	inTxErr        error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:          newFakeUserRepo(),
		sessions:       newFakeSessionRepo(),
		passwordResets: newFakePasswordResetRepo(),
	}
}

func (s *fakeStore) Users() ports.UserRepository {
	return s.users
}

func (s *fakeStore) Sessions() ports.SessionRepository {
	return s.sessions
}

func (s *fakeStore) PasswordResets() ports.PasswordResetRepository {
	return s.passwordResets
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	s.inTxCalls++
	if s.inTxErr != nil {
		return s.inTxErr
	}

	users := make(map[uuid.UUID]domain.User, len(s.users.byID))
	for id, user := range s.users.byID {
		users[id] = user
	}
	sessions := make(map[uuid.UUID]domain.Session, len(s.sessions.byID))
	for id, session := range s.sessions.byID {
		sessions[id] = session
	}
	resets := make(map[uuid.UUID]domain.PasswordReset, len(s.passwordResets.byID))
	for id, reset := range s.passwordResets.byID {
		resets[id] = reset
	}

	if err := fn(ctx, s); err != nil {
		s.users.byID = users
		s.sessions.byID = sessions
		s.passwordResets.byID = resets
		return err
	}
	return nil
}

type fakeUserRepo struct {
	byID           map[uuid.UUID]domain.User
	createErr      error
	updateErr      error
	updateConflict bool
	byIDErr        error
	byEmailErr     error
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{byID: make(map[uuid.UUID]domain.User)}
}

func (r *fakeUserRepo) Create(_ context.Context, user domain.User) error {
	if r.createErr != nil {
		return r.createErr
	}
	for _, existing := range r.byID {
		if existing.Email == user.Email {
			return ports.ErrConflict
		}
	}
	r.byID[user.ID] = user
	return nil
}

func (r *fakeUserRepo) UpdatePassword(_ context.Context, id uuid.UUID, oldHash, newHash string, updatedAt time.Time) (bool, error) {
	if r.updateErr != nil {
		return false, r.updateErr
	}
	user, ok := r.byID[id]
	if !ok {
		return false, ports.ErrNotFound
	}
	if user.PasswordHash != oldHash {
		return false, nil
	}
	if r.updateConflict {
		return false, nil
	}
	user.PasswordHash = newHash
	user.UpdatedAt = updatedAt
	r.byID[id] = user
	return true, nil
}

func (r *fakeUserRepo) ByID(_ context.Context, id uuid.UUID) (domain.User, error) {
	if r.byIDErr != nil {
		return domain.User{}, r.byIDErr
	}
	user, ok := r.byID[id]
	if !ok {
		return domain.User{}, ports.ErrNotFound
	}
	return user, nil
}

func (r *fakeUserRepo) ByEmail(_ context.Context, email values.Email) (domain.User, error) {
	if r.byEmailErr != nil {
		return domain.User{}, r.byEmailErr
	}
	for _, user := range r.byID {
		if user.Email == email {
			return user, nil
		}
	}
	return domain.User{}, ports.ErrNotFound
}

func (r *fakeUserRepo) add(user domain.User) {
	r.byID[user.ID] = user
}

type fakeSessionRepo struct {
	byID             map[uuid.UUID]domain.Session
	createErr        error
	byTokenErr       error
	touchErr         error
	listErr          error
	deleteErr        error
	deleteByTokenErr error
	deleteByUserErr  error
	deleteOthersErr  error
	deleteOwnedErr   error
	purgeErr         error
	touchCalls       int
}

func newFakeSessionRepo() *fakeSessionRepo {
	return &fakeSessionRepo{byID: make(map[uuid.UUID]domain.Session)}
}

func (r *fakeSessionRepo) Create(_ context.Context, session domain.Session) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.byID[session.ID] = session
	return nil
}

func (r *fakeSessionRepo) ByTokenHash(_ context.Context, hash []byte) (domain.Session, error) {
	if r.byTokenErr != nil {
		return domain.Session{}, r.byTokenErr
	}
	for _, session := range r.byID {
		if bytes.Equal(session.TokenHash, hash) {
			return session, nil
		}
	}
	return domain.Session{}, ports.ErrNotFound
}

func (r *fakeSessionRepo) Touch(_ context.Context, id uuid.UUID, at time.Time) error {
	r.touchCalls++
	if r.touchErr != nil {
		return r.touchErr
	}
	session, ok := r.byID[id]
	if !ok {
		return ports.ErrNotFound
	}
	session.LastUsedAt = &at
	r.byID[id] = session
	return nil
}

func (r *fakeSessionRepo) ListByUser(_ context.Context, userID uuid.UUID) ([]domain.Session, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	sessions := make([]domain.Session, 0, len(r.byID))
	for _, session := range r.byID {
		if session.UserID == userID {
			sessions = append(sessions, session)
		}
	}
	return sessions, nil
}

func (r *fakeSessionRepo) Delete(_ context.Context, id uuid.UUID) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	delete(r.byID, id)
	return nil
}

func (r *fakeSessionRepo) DeleteByTokenHash(_ context.Context, hash []byte) error {
	if r.deleteByTokenErr != nil {
		return r.deleteByTokenErr
	}
	for id, session := range r.byID {
		if bytes.Equal(session.TokenHash, hash) {
			delete(r.byID, id)
		}
	}
	return nil
}

func (r *fakeSessionRepo) DeleteByUser(_ context.Context, userID uuid.UUID) error {
	if r.deleteByUserErr != nil {
		return r.deleteByUserErr
	}
	for id, session := range r.byID {
		if session.UserID == userID {
			delete(r.byID, id)
		}
	}
	return nil
}

func (r *fakeSessionRepo) DeleteOthers(_ context.Context, userID, keepID uuid.UUID) error {
	if r.deleteOthersErr != nil {
		return r.deleteOthersErr
	}
	for id, session := range r.byID {
		if session.UserID == userID && id != keepID {
			delete(r.byID, id)
		}
	}
	return nil
}

func (r *fakeSessionRepo) DeleteOwned(_ context.Context, id, userID uuid.UUID) (bool, error) {
	if r.deleteOwnedErr != nil {
		return false, r.deleteOwnedErr
	}
	session, ok := r.byID[id]
	if !ok || session.UserID != userID {
		return false, nil
	}
	delete(r.byID, id)
	return true, nil
}

func (r *fakeSessionRepo) DeleteExcess(_ context.Context, userID uuid.UUID, keep int) error {
	if keep <= 0 {
		return nil
	}
	sessions := make([]domain.Session, 0, len(r.byID))
	for _, session := range r.byID {
		if session.UserID == userID {
			sessions = append(sessions, session)
		}
	}
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].CreatedAt.Equal(sessions[j].CreatedAt) {
			return sessions[i].ID.String() > sessions[j].ID.String()
		}
		return sessions[i].CreatedAt.After(sessions[j].CreatedAt)
	})
	for index, session := range sessions {
		if index < keep {
			continue
		}
		delete(r.byID, session.ID)
	}
	return nil
}

func (r *fakeSessionRepo) PurgeExpired(_ context.Context, before time.Time, limit int) (int, error) {
	if r.purgeErr != nil {
		return 0, r.purgeErr
	}
	deleted := 0
	for id, session := range r.byID {
		if deleted >= limit {
			break
		}
		if session.ExpiresAt.Before(before) {
			delete(r.byID, id)
			deleted++
		}
	}
	return deleted, nil
}

type fakePasswordResetRepo struct {
	byID          map[uuid.UUID]domain.PasswordReset
	createErr     error
	getErr        error
	markErr       error
	invalidateErr error
	purgeErr      error
}

func newFakePasswordResetRepo() *fakePasswordResetRepo {
	return &fakePasswordResetRepo{byID: make(map[uuid.UUID]domain.PasswordReset)}
}

func (r *fakePasswordResetRepo) Create(_ context.Context, reset domain.PasswordReset) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.byID[reset.ID] = reset
	return nil
}

func (r *fakePasswordResetRepo) GetForUpdate(_ context.Context, hash []byte) (domain.PasswordReset, error) {
	if r.getErr != nil {
		return domain.PasswordReset{}, r.getErr
	}
	for _, reset := range r.byID {
		if bytes.Equal(reset.TokenHash, hash) {
			return reset, nil
		}
	}
	return domain.PasswordReset{}, ports.ErrNotFound
}

func (r *fakePasswordResetRepo) MarkUsed(_ context.Context, id uuid.UUID, at time.Time) (bool, error) {
	if r.markErr != nil {
		return false, r.markErr
	}
	reset, ok := r.byID[id]
	if !ok || reset.UsedAt != nil {
		return false, nil
	}
	reset.UsedAt = &at
	r.byID[id] = reset
	return true, nil
}

func (r *fakePasswordResetRepo) InvalidateByUser(_ context.Context, userID uuid.UUID, at time.Time) error {
	if r.invalidateErr != nil {
		return r.invalidateErr
	}
	for id, reset := range r.byID {
		if reset.UserID == userID && reset.UsedAt == nil {
			reset.UsedAt = &at
			r.byID[id] = reset
		}
	}
	return nil
}

func (r *fakePasswordResetRepo) Purge(_ context.Context, before time.Time, limit int) (int, error) {
	if r.purgeErr != nil {
		return 0, r.purgeErr
	}
	deleted := 0
	for id, reset := range r.byID {
		if deleted >= limit {
			break
		}
		if reset.ExpiresAt.Before(before) || (reset.UsedAt != nil && reset.UsedAt.Before(before)) {
			delete(r.byID, id)
			deleted++
		}
	}
	return deleted, nil
}

type fakeHasher struct {
	hashErr      error
	compareErr   error
	compareCalls int
	dummy        string
	hashValue    string
	needsRehash  bool
}

func (h *fakeHasher) Hash(password string) (string, error) {
	if h.hashErr != nil {
		return "", h.hashErr
	}
	if h.hashValue != "" {
		return h.hashValue, nil
	}
	return "hash:" + password, nil
}

func (h *fakeHasher) Compare(hash, password string) error {
	h.compareCalls++
	if h.compareErr != nil {
		return h.compareErr
	}
	if hash != "hash:"+password {
		return stderrors.New("password mismatch")
	}
	return nil
}

func (h *fakeHasher) NeedsRehash(string) bool {
	return h.needsRehash
}

func (h *fakeHasher) DummyHash() string {
	if h.dummy != "" {
		return h.dummy
	}
	return "hash:dummy"
}

type fakeTokens struct {
	next        int
	generateErr error
}

func (t *fakeTokens) Generate() (string, []byte, error) {
	if t.generateErr != nil {
		return "", nil, t.generateErr
	}
	t.next++
	raw := fmt.Sprintf("token-%d", t.next)
	return raw, []byte(raw), nil
}

func (t *fakeTokens) Hash(raw string) []byte {
	return []byte(raw)
}

type fakeNotifier struct {
	events []ports.PasswordResetEvent
	err    error
}

func (n *fakeNotifier) PasswordResetRequested(_ context.Context, event ports.PasswordResetEvent) error {
	if n.err != nil {
		return n.err
	}
	n.events = append(n.events, event)
	return nil
}

type fakeAuditor struct {
	events []ports.AuditEvent
}

func (a *fakeAuditor) Record(_ context.Context, event ports.AuditEvent) {
	a.events = append(a.events, event)
}

func (a *fakeAuditor) last() (ports.AuditEvent, bool) {
	if len(a.events) == 0 {
		return ports.AuditEvent{}, false
	}
	return a.events[len(a.events)-1], true
}

func (a *fakeAuditor) has(action, outcome, reason string) bool {
	for _, event := range a.events {
		if event.Action == action && event.Outcome == outcome && event.Reason == reason {
			return true
		}
	}
	return false
}

type testService struct {
	service *Service
	store   *fakeStore
	hasher  *fakeHasher
	tokens  *fakeTokens
	auditor *fakeAuditor
	clock   *clock.Fake
	now     time.Time
}

func newTestService(t *testing.T, registrationOpen bool, opts ...func(*Config)) *testService {
	t.Helper()

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	store := newFakeStore()
	hasher := &fakeHasher{}
	tokens := &fakeTokens{}
	auditor := &fakeAuditor{}
	fakeClock := clock.NewFake(now)

	cfg := Config{
		Store:            store,
		Hasher:           hasher,
		Tokens:           tokens,
		Clock:            fakeClock,
		Auditor:          auditor,
		RegistrationOpen: registrationOpen,
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	service, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	return &testService{
		service: service,
		store:   store,
		hasher:  hasher,
		tokens:  tokens,
		auditor: auditor,
		clock:   fakeClock,
		now:     now,
	}
}

func (ts *testService) addUser(rawEmail, password string, role domain.Role) domain.User {
	email, err := values.NewEmail(rawEmail)
	if err != nil {
		panic("test: invalid email: " + err.Error())
	}

	user := domain.User{
		ID:           uuid.New(),
		Email:        email,
		PasswordHash: "hash:" + password,
		Role:         role,
		Status:       domain.UserStatusActive,
		CreatedAt:    ts.now,
		UpdatedAt:    ts.now,
	}
	ts.store.users.add(user)
	return user
}

func (ts *testService) addSession(userID uuid.UUID, rawToken string, createdAt time.Time, lastUsedAt *time.Time, expiresAt time.Time) domain.Session {
	session := domain.Session{
		ID:         uuid.New(),
		UserID:     userID,
		TokenHash:  []byte(rawToken),
		CreatedAt:  createdAt,
		LastUsedAt: lastUsedAt,
		ExpiresAt:  expiresAt,
	}
	ts.store.sessions.byID[session.ID] = session
	return session
}

func requireCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()

	appErr, ok := apperrors.From(err)
	if !ok {
		t.Fatalf("expected application error, got %v", err)
	}
	if appErr.Code != code {
		t.Fatalf("error code = %q, want %q (err: %v)", appErr.Code, code, err)
	}
}

func requireDetail(t *testing.T, err error, field, code string) {
	t.Helper()

	appErr, ok := apperrors.From(err)
	if !ok {
		t.Fatalf("expected application error, got %v", err)
	}
	if appErr.Code != apperrors.CodeValidation {
		t.Fatalf("error code = %q, want %q (err: %v)", appErr.Code, apperrors.CodeValidation, err)
	}
	for _, detail := range appErr.Details {
		if detail.Field == field && detail.Code == code {
			return
		}
	}
	t.Fatalf("missing detail %s/%s in %+v", field, code, appErr.Details)
}

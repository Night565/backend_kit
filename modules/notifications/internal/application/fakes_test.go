package application

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type fakeStore struct {
	mu         sync.Mutex
	templates  map[uuid.UUID]domain.Template
	rules      map[uuid.UUID]domain.Rule
	deliveries map[uuid.UUID]domain.Delivery
	dedupe     map[string]uuid.UUID
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		templates:  make(map[uuid.UUID]domain.Template),
		rules:      make(map[uuid.UUID]domain.Rule),
		deliveries: make(map[uuid.UUID]domain.Delivery),
		dedupe:     make(map[string]uuid.UUID),
	}
}

func (s *fakeStore) Templates() ports.TemplateRepository { return fakeTemplates{store: s} }
func (s *fakeStore) Rules() ports.RuleRepository         { return fakeRules{store: s} }
func (s *fakeStore) Deliveries() ports.DeliveryRepository {
	return fakeDeliveries{store: s}
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	return fn(ctx, s)
}

type fakeTemplates struct{ store *fakeStore }

func (r fakeTemplates) Insert(_ context.Context, template domain.Template) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, existing := range r.store.templates {
		if existing.Key == template.Key {
			return ports.ErrTemplateKeyTaken
		}
	}
	r.store.templates[template.ID] = template
	return nil
}

func (r fakeTemplates) Get(_ context.Context, id uuid.UUID) (domain.Template, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	template, ok := r.store.templates[id]
	if !ok {
		return domain.Template{}, ports.ErrNotFound
	}
	return template, nil
}

func (r fakeTemplates) GetByKey(_ context.Context, key string) (domain.Template, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, template := range r.store.templates {
		if template.Key == key {
			return template, nil
		}
	}
	return domain.Template{}, ports.ErrNotFound
}

func (r fakeTemplates) List(_ context.Context, filter ports.TemplateListFilter) ([]domain.Template, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	result := make([]domain.Template, 0, len(r.store.templates))
	for _, template := range r.store.templates {
		result = append(result, template)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].UpdatedAt.Equal(result[j].UpdatedAt) {
			return result[i].ID.String() > result[j].ID.String()
		}
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	if len(result) > filter.Limit {
		result = result[:filter.Limit]
	}
	return result, nil
}

func (r fakeTemplates) Update(_ context.Context, template domain.Template, expectedVersion int64) (domain.Template, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	current, ok := r.store.templates[template.ID]
	if !ok {
		return domain.Template{}, ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return domain.Template{}, ports.ErrConflict
	}
	template.Key = current.Key
	template.Version = current.Version + 1
	r.store.templates[template.ID] = template
	return template, nil
}

func (r fakeTemplates) Delete(_ context.Context, id uuid.UUID, expectedVersion int64) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	current, ok := r.store.templates[id]
	if !ok {
		return ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return ports.ErrConflict
	}
	for _, rule := range r.store.rules {
		if rule.TemplateKey == current.Key {
			return ports.ErrTemplateInUse
		}
	}
	delete(r.store.templates, id)
	return nil
}

type fakeRules struct{ store *fakeStore }

func (r fakeRules) Insert(_ context.Context, rule domain.Rule) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	r.store.rules[rule.ID] = rule
	return nil
}

func (r fakeRules) Get(_ context.Context, id uuid.UUID) (domain.Rule, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	rule, ok := r.store.rules[id]
	if !ok {
		return domain.Rule{}, ports.ErrNotFound
	}
	return rule, nil
}

func (r fakeRules) List(_ context.Context, filter ports.RuleListFilter) ([]domain.Rule, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	result := make([]domain.Rule, 0, len(r.store.rules))
	for _, rule := range r.store.rules {
		if filter.EventName != "" && rule.EventName != filter.EventName {
			continue
		}
		if filter.Enabled != nil && rule.Enabled != *filter.Enabled {
			continue
		}
		result = append(result, rule)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].UpdatedAt.Equal(result[j].UpdatedAt) {
			return result[i].ID.String() > result[j].ID.String()
		}
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	if len(result) > filter.Limit {
		result = result[:filter.Limit]
	}
	return result, nil
}

func (r fakeRules) ListEnabledByEvent(_ context.Context, eventName string) ([]domain.Rule, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	result := make([]domain.Rule, 0, len(r.store.rules))
	for _, rule := range r.store.rules {
		if rule.EventName == eventName && rule.Enabled {
			result = append(result, rule)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID.String() < result[j].ID.String()
		}
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (r fakeRules) Update(_ context.Context, rule domain.Rule, expectedVersion int64) (domain.Rule, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	current, ok := r.store.rules[rule.ID]
	if !ok {
		return domain.Rule{}, ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return domain.Rule{}, ports.ErrConflict
	}
	rule.Version = current.Version + 1
	r.store.rules[rule.ID] = rule
	return rule, nil
}

func (r fakeRules) Delete(_ context.Context, id uuid.UUID, expectedVersion int64) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	current, ok := r.store.rules[id]
	if !ok {
		return ports.ErrNotFound
	}
	if current.Version != expectedVersion {
		return ports.ErrConflict
	}
	delete(r.store.rules, id)
	return nil
}

type fakeDeliveries struct{ store *fakeStore }

func (r fakeDeliveries) Insert(_ context.Context, delivery domain.Delivery) (bool, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if delivery.DedupeKey != "" {
		if _, ok := r.store.dedupe[delivery.DedupeKey]; ok {
			return false, nil
		}
		r.store.dedupe[delivery.DedupeKey] = delivery.ID
	}
	r.store.deliveries[delivery.ID] = delivery
	return true, nil
}

func (r fakeDeliveries) Get(_ context.Context, id uuid.UUID) (domain.Delivery, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	delivery, ok := r.store.deliveries[id]
	if !ok {
		return domain.Delivery{}, ports.ErrNotFound
	}
	return delivery, nil
}

func (r fakeDeliveries) List(_ context.Context, filter ports.DeliveryListFilter) ([]domain.Delivery, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	result := make([]domain.Delivery, 0, len(r.store.deliveries))
	for _, delivery := range r.store.deliveries {
		if filter.Status != "" && delivery.Status != filter.Status {
			continue
		}
		if filter.EventName != "" && delivery.EventName != filter.EventName {
			continue
		}
		if filter.RuleID != nil && (delivery.RuleID == nil || *delivery.RuleID != *filter.RuleID) {
			continue
		}
		result = append(result, delivery)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID.String() > result[j].ID.String()
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	if len(result) > filter.Limit {
		result = result[:filter.Limit]
	}
	return result, nil
}

func (r fakeDeliveries) Claim(_ context.Context, now time.Time, limit int, lease time.Duration) ([]domain.Delivery, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	result := make([]domain.Delivery, 0, limit)
	for id, delivery := range r.store.deliveries {
		if len(result) >= limit {
			break
		}
		if delivery.Status != domain.DeliveryPending || delivery.NextAttemptAt.After(now) {
			continue
		}
		delivery.Status = domain.DeliverySending
		delivery.Attempts++
		locked := now.Add(lease)
		delivery.LockedUntil = &locked
		delivery.UpdatedAt = now
		r.store.deliveries[id] = delivery
		result = append(result, delivery)
	}
	return result, nil
}

func (r fakeDeliveries) RecoverStale(_ context.Context, now time.Time) (int, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	recovered := 0
	for id, delivery := range r.store.deliveries {
		if delivery.Status != domain.DeliverySending || delivery.LockedUntil == nil || !delivery.LockedUntil.Before(now) {
			continue
		}
		if delivery.Attempts >= delivery.MaxAttempts {
			delivery.Status = domain.DeliveryFailed
			delivery.FinishedAt = &now
			delivery.LastError = "delivery lease expired"
		} else {
			delivery.Status = domain.DeliveryPending
			delivery.NextAttemptAt = now
		}
		delivery.LockedUntil = nil
		delivery.UpdatedAt = now
		r.store.deliveries[id] = delivery
		recovered++
	}
	return recovered, nil
}

func (r fakeDeliveries) MarkSent(_ context.Context, id uuid.UUID, now time.Time) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	delivery, ok := r.store.deliveries[id]
	if !ok || delivery.Status != domain.DeliverySending {
		return nil
	}
	delivery.Status = domain.DeliverySent
	delivery.LockedUntil = nil
	delivery.LastError = ""
	delivery.FinishedAt = &now
	delivery.UpdatedAt = now
	r.store.deliveries[id] = delivery
	return nil
}

func (r fakeDeliveries) MarkFailure(_ context.Context, id uuid.UUID, now, nextAttemptAt time.Time, terminal bool, lastError string) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	delivery, ok := r.store.deliveries[id]
	if !ok || delivery.Status != domain.DeliverySending {
		return nil
	}
	delivery.LockedUntil = nil
	delivery.LastError = lastError
	delivery.UpdatedAt = now
	if terminal {
		delivery.Status = domain.DeliveryFailed
		delivery.FinishedAt = &now
	} else {
		delivery.Status = domain.DeliveryPending
		delivery.NextAttemptAt = nextAttemptAt
	}
	r.store.deliveries[id] = delivery
	return nil
}

func (r fakeDeliveries) Release(_ context.Context, id uuid.UUID, now time.Time) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	delivery, ok := r.store.deliveries[id]
	if !ok || delivery.Status != domain.DeliverySending {
		return nil
	}
	delivery.Status = domain.DeliveryPending
	delivery.LockedUntil = nil
	delivery.NextAttemptAt = now
	delivery.UpdatedAt = now
	r.store.deliveries[id] = delivery
	return nil
}

func (r fakeDeliveries) Retry(_ context.Context, id uuid.UUID, now time.Time, maxAttempts int) (domain.Delivery, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	delivery, ok := r.store.deliveries[id]
	if !ok {
		return domain.Delivery{}, ports.ErrNotFound
	}
	if delivery.Status != domain.DeliveryFailed {
		return domain.Delivery{}, ports.ErrConflict
	}
	delivery.Status = domain.DeliveryPending
	delivery.Attempts = 0
	delivery.MaxAttempts = maxAttempts
	delivery.NextAttemptAt = now
	delivery.LockedUntil = nil
	delivery.FinishedAt = nil
	delivery.UpdatedAt = now
	r.store.deliveries[id] = delivery
	return delivery, nil
}

func (r fakeDeliveries) Purge(_ context.Context, olderThan time.Time, limit int) (int, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	deleted := 0
	for id, delivery := range r.store.deliveries {
		if deleted >= limit {
			break
		}
		if !delivery.Status.Terminal() || delivery.FinishedAt == nil || !delivery.FinishedAt.Before(olderThan) {
			continue
		}
		delete(r.store.deliveries, id)
		deleted++
	}
	return deleted, nil
}

type fakeSender struct {
	mu       sync.Mutex
	messages []ports.Message
	err      error
	started  chan struct{}
	wait     bool
}

func (s *fakeSender) Send(ctx context.Context, message ports.Message) error {
	if s.started != nil {
		select {
		case s.started <- struct{}{}:
		default:
		}
	}
	if s.wait {
		<-ctx.Done()
		return ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.messages = append(s.messages, message)
	return nil
}

type fakeAuditor struct {
	mu     sync.Mutex
	events []ports.AuditEvent
}

func (a *fakeAuditor) Record(_ context.Context, event ports.AuditEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, event)
}

type testEvent struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (e testEvent) EventName() string { return "forms.submission.created" }

func (s *fakeStore) deliveriesList() []domain.Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]domain.Delivery, 0, len(s.deliveries))
	for _, delivery := range s.deliveries {
		result = append(result, delivery)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result
}

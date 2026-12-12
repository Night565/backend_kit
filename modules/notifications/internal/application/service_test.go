package application

import (
	"context"
	stderrors "errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

func TestHandleEventQueuesDeliveries(t *testing.T) {
	store := newFakeStore()
	service, clk := newTestService(t, store)
	actor := uuid.New()

	if _, err := service.CreateTemplate(context.Background(), CreateTemplateInput{
		ActorID:  actor,
		Key:      "forms.contact",
		Name:     "Contact",
		Subject:  "New submission from {{ .name }}",
		TextBody: "Email: {{ .email }}\nName: {{ .name }}",
	}); err != nil {
		t.Fatalf("CreateTemplate() error = %v", err)
	}

	if _, err := service.CreateRule(context.Background(), CreateRuleInput{
		ActorID:     actor,
		Name:        "Contact admin",
		EventName:   "forms.submission.created",
		TemplateKey: "forms.contact",
		Recipients: domain.Recipients{
			Static:     []string{"ops@example.com"},
			EventPaths: []string{"email"},
		},
	}); err != nil {
		t.Fatalf("CreateRule() error = %v", err)
	}

	err := service.HandleEvent(context.Background(), testEvent{Email: "alice@example.com", Name: "Alice"})
	if err != nil {
		t.Fatalf("HandleEvent() error = %v", err)
	}

	deliveries := store.deliveriesList()
	if len(deliveries) != 2 {
		t.Fatalf("deliveries = %d, want 2", len(deliveries))
	}
	if deliveries[0].Subject != "New submission from Alice" {
		t.Fatalf("subject = %q", deliveries[0].Subject)
	}
	if deliveries[0].BodyText != "Email: alice@example.com\nName: Alice" {
		t.Fatalf("text = %q", deliveries[0].BodyText)
	}
	if deliveries[0].RuleID == nil || *deliveries[0].RuleID == uuid.Nil {
		t.Fatal("rule id is missing")
	}
	if clk.Now().IsZero() {
		t.Fatal("clock was not used")
	}
}

func TestRenderDirectDoesNotPersist(t *testing.T) {
	store := newFakeStore()
	service, _ := newTestService(t, store)
	actor := uuid.New()

	if _, err := service.CreateTemplate(context.Background(), CreateTemplateInput{
		ActorID:  actor,
		Key:      "auth.password_reset",
		Name:     "Password reset",
		Subject:  "Reset",
		TextBody: "Use {{ .reset_url }}",
	}); err != nil {
		t.Fatalf("CreateTemplate() error = %v", err)
	}

	messages, err := service.RenderDirect(context.Background(), EnqueueInput{
		TemplateKey: "auth.password_reset",
		To:          []domain.Address{{Email: "user@example.com"}},
		EventName:   "auth.password_reset.requested",
		Data:        map[string]any{"reset_url": "https://example.com/reset?token=raw-token"},
	})
	if err != nil {
		t.Fatalf("RenderDirect() error = %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %d", len(messages))
	}
	if !strings.Contains(messages[0].Text, "raw-token") {
		t.Fatalf("rendered text = %q", messages[0].Text)
	}
	if deliveries := store.deliveriesList(); len(deliveries) != 0 {
		t.Fatalf("direct render persisted %d deliveries", len(deliveries))
	}
}

func TestEnqueueDedupe(t *testing.T) {
	store := newFakeStore()
	service, _ := newTestService(t, store)
	actor := uuid.New()

	if _, err := service.CreateTemplate(context.Background(), CreateTemplateInput{
		ActorID:  actor,
		Key:      "welcome",
		Name:     "Welcome",
		Subject:  "Hi {{ .name }}",
		TextBody: "Welcome {{ .name }}",
	}); err != nil {
		t.Fatalf("CreateTemplate() error = %v", err)
	}

	first, err := service.Enqueue(context.Background(), EnqueueInput{
		TemplateKey: "welcome",
		To:          []domain.Address{{Email: "alice@example.com"}},
		Data:        map[string]any{"name": "Alice"},
		EventName:   "auth.registered",
		DedupeKey:   "user-1",
	})
	if err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	if len(first) != 1 {
		t.Fatalf("first ids = %v", first)
	}

	second, err := service.Enqueue(context.Background(), EnqueueInput{
		TemplateKey: "welcome",
		To:          []domain.Address{{Email: "alice@example.com"}},
		Data:        map[string]any{"name": "Alice"},
		EventName:   "auth.registered",
		DedupeKey:   "user-1",
	})
	if err != nil {
		t.Fatalf("Enqueue() second error = %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("second ids = %v, want none", second)
	}
	if len(store.deliveriesList()) != 1 {
		t.Fatal("dedupe did not prevent a duplicate")
	}
}

func TestWorkerSendAndRetry(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	t.Run("sent", func(t *testing.T) {
		store := newFakeStore()
		service, clk := newTestServiceAt(t, store, now)
		createDelivery(t, service)
		sender := &fakeSender{}
		worker := newTestWorker(t, store, sender, clk, 2)

		result, err := worker.ProcessOnce(context.Background())
		if err != nil {
			t.Fatalf("ProcessOnce() error = %v", err)
		}
		if result.Sent != 1 || len(sender.messages) != 1 {
			t.Fatalf("result = %+v, messages = %d", result, len(sender.messages))
		}
		deliveries := store.deliveriesList()
		if deliveries[0].Status != domain.DeliverySent {
			t.Fatalf("status = %q", deliveries[0].Status)
		}
		if sender.messages[0].Subject != "Hi Alice" {
			t.Fatalf("subject = %q", sender.messages[0].Subject)
		}
	})

	t.Run("retry then fail", func(t *testing.T) {
		store := newFakeStore()
		service, clk := newTestServiceWithAttempts(t, store, now, 2)
		createDelivery(t, service)
		sender := &fakeSender{err: stderrors.New("smtp unavailable")}
		worker := newTestWorker(t, store, sender, clk, 2)

		result, err := worker.ProcessOnce(context.Background())
		if err != nil {
			t.Fatalf("ProcessOnce() error = %v", err)
		}
		if result.Retried != 1 {
			t.Fatalf("result = %+v", result)
		}
		deliveries := store.deliveriesList()
		if deliveries[0].Status != domain.DeliveryPending || deliveries[0].Attempts != 1 {
			t.Fatalf("delivery = %+v", deliveries[0])
		}

		clk.Advance(time.Minute)
		result, err = worker.ProcessOnce(context.Background())
		if err != nil {
			t.Fatalf("ProcessOnce() second error = %v", err)
		}
		if result.Failed != 1 {
			t.Fatalf("result = %+v", result)
		}
		deliveries = store.deliveriesList()
		if deliveries[0].Status != domain.DeliveryFailed || deliveries[0].Attempts != 2 {
			t.Fatalf("delivery = %+v", deliveries[0])
		}
		if deliveries[0].FinishedAt == nil {
			t.Fatal("finished_at is missing")
		}
	})

	t.Run("release on shutdown", func(t *testing.T) {
		store := newFakeStore()
		service, clk := newTestServiceAt(t, store, now)
		createDelivery(t, service)
		sender := &fakeSender{started: make(chan struct{}, 1), wait: true}
		worker := newTestWorker(t, store, sender, clk, 3)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan ProcessResult, 1)
		go func() {
			result, _ := worker.ProcessOnce(ctx)
			done <- result
		}()

		select {
		case <-sender.started:
		case <-time.After(time.Second):
			t.Fatal("sender was not called")
		}
		cancel()

		select {
		case result := <-done:
			if result.Released != 1 {
				t.Fatalf("result = %+v", result)
			}
		case <-time.After(time.Second):
			t.Fatal("worker did not stop")
		}

		deliveries := store.deliveriesList()
		if deliveries[0].Status != domain.DeliveryPending {
			t.Fatalf("status = %q", deliveries[0].Status)
		}
	})
}

func TestRetryDeliveryAndCleanup(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	store := newFakeStore()
	service, clk := newTestServiceWithAttempts(t, store, now, 1)
	createDelivery(t, service)

	worker := newTestWorker(t, store, &fakeSender{err: stderrors.New("boom")}, clk, 1)
	if _, err := worker.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("ProcessOnce() error = %v", err)
	}

	delivery := store.deliveriesList()[0]
	if delivery.Status != domain.DeliveryFailed {
		t.Fatalf("status = %q", delivery.Status)
	}

	retried, err := service.RetryDelivery(context.Background(), RetryDeliveryInput{
		ActorID:    uuid.New(),
		DeliveryID: delivery.ID,
	})
	if err != nil {
		t.Fatalf("RetryDelivery() error = %v", err)
	}
	if retried.Status != domain.DeliveryPending || retried.Attempts != 0 {
		t.Fatalf("retried = %+v", retried)
	}

	success := newTestWorker(t, store, &fakeSender{}, clk, 1)
	if _, err := success.ProcessOnce(context.Background()); err != nil {
		t.Fatalf("ProcessOnce() success error = %v", err)
	}

	clk.Advance(31 * 24 * time.Hour)
	cleaner, err := NewCleaner(CleanupConfig{
		Store:     store,
		Clock:     clk,
		Logger:    logger.Nop(),
		Retention: 30 * 24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("NewCleaner() error = %v", err)
	}
	result, err := cleaner.Run(context.Background(), CleanupOptions{Batch: 10})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if result.Deliveries != 1 {
		t.Fatalf("cleanup = %+v", result)
	}
}

func newTestService(t *testing.T, store *fakeStore) (*Service, *clock.Fake) {
	t.Helper()
	return newTestServiceAt(t, store, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
}

func newTestServiceAt(t *testing.T, store *fakeStore, now time.Time) (*Service, *clock.Fake) {
	t.Helper()
	return newTestServiceWithAttempts(t, store, now, 3)
}

func newTestServiceWithAttempts(t *testing.T, store *fakeStore, now time.Time, maxAttempts int) (*Service, *clock.Fake) {
	t.Helper()
	clk := clock.NewFake(now)
	service, err := New(Config{
		Store:            store,
		Clock:            clk,
		Logger:           logger.Nop(),
		Auditor:          &fakeAuditor{},
		MaxTemplateBytes: 128 << 10,
		MaxMessageBytes:  256 << 10,
		MaxDataBytes:     64 << 10,
		MaxRecipients:    50,
		MaxAttempts:      maxAttempts,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return service, clk
}

func newTestWorker(t *testing.T, store ports.Store, sender ports.Sender, clk clock.Clock, maxAttempts int) *Worker {
	t.Helper()
	worker, err := NewWorker(WorkerConfig{
		Store:        store,
		Sender:       sender,
		Clock:        clk,
		Logger:       logger.Nop(),
		From:         domain.Address{Email: "no-reply@example.com", Name: "Studio"},
		PollInterval: time.Second,
		BatchSize:    10,
		MaxAttempts:  maxAttempts,
		Lease:        time.Minute,
		BackoffBase:  time.Minute,
		BackoffMax:   time.Hour,
	})
	if err != nil {
		t.Fatalf("NewWorker() error = %v", err)
	}
	return worker
}

func createDelivery(t *testing.T, service *Service) {
	t.Helper()
	actor := uuid.New()
	if _, err := service.CreateTemplate(context.Background(), CreateTemplateInput{
		ActorID:  actor,
		Key:      "welcome",
		Name:     "Welcome",
		Subject:  "Hi {{ .name }}",
		TextBody: "Welcome {{ .name }}",
	}); err != nil {
		t.Fatalf("CreateTemplate() error = %v", err)
	}
	ids, err := service.Enqueue(context.Background(), EnqueueInput{
		TemplateKey: "welcome",
		To:          []domain.Address{{Email: "alice@example.com", Name: "Alice"}},
		Data:        map[string]any{"name": "Alice"},
		EventName:   "auth.registered",
	})
	if err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("ids = %v", ids)
	}
}

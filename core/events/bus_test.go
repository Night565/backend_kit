package events_test

import (
	"bytes"
	"context"
	stderrors "errors"
	"strings"
	"sync"
	"testing"

	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
)

type userRegistered struct {
	UserID string
}

func (userRegistered) EventName() string { return "UserRegistered" }

func newBus(t *testing.T) (*events.Bus, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	log, err := logger.NewWithWriter(logger.Config{Level: "debug", Format: "json"}, buf)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	return events.NewBus(log), buf
}

func TestPublishInvokesSubscribersInOrder(t *testing.T) {
	bus, _ := newBus(t)
	var order []string

	for _, name := range []string{"first", "second"} {
		name := name
		if _, err := bus.Subscribe("UserRegistered", func(ctx context.Context, event events.Event) error {
			order = append(order, name+":"+event.(userRegistered).UserID)
			return nil
		}); err != nil {
			t.Fatalf("subscribe: %v", err)
		}
	}

	if err := bus.Publish(context.Background(), userRegistered{UserID: "42"}); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if strings.Join(order, ",") != "first:42,second:42" {
		t.Fatalf("order = %v", order)
	}
}

func TestPublishIgnoresUnrelatedEvents(t *testing.T) {
	bus, _ := newBus(t)
	called := false
	_, _ = bus.Subscribe("OrderPlaced", func(ctx context.Context, event events.Event) error {
		called = true
		return nil
	})

	if err := bus.Publish(context.Background(), userRegistered{UserID: "1"}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if called {
		t.Fatal("handler for another event was called")
	}
}

func TestUnsubscribe(t *testing.T) {
	bus, _ := newBus(t)
	calls := 0
	unsubscribe, err := bus.Subscribe("UserRegistered", func(ctx context.Context, event events.Event) error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	event := userRegistered{UserID: "1"}
	if err := bus.Publish(context.Background(), event); err != nil {
		t.Fatalf("publish: %v", err)
	}
	unsubscribe()
	unsubscribe() // must be safe to call twice
	if err := bus.Publish(context.Background(), event); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestHandlerErrorsAreJoinedAndLogged(t *testing.T) {
	bus, logs := newBus(t)
	first := stderrors.New("first failed")
	second := stderrors.New("second failed")

	_, _ = bus.Subscribe("UserRegistered", func(ctx context.Context, event events.Event) error { return first })
	_, _ = bus.Subscribe("UserRegistered", func(ctx context.Context, event events.Event) error { return second })

	err := bus.Publish(context.Background(), userRegistered{UserID: "1"})
	if !stderrors.Is(err, first) || !stderrors.Is(err, second) {
		t.Fatalf("joined error does not contain both failures: %v", err)
	}
	if !strings.Contains(logs.String(), "first failed") || !strings.Contains(logs.String(), "second failed") {
		t.Fatalf("handler failures were not logged: %s", logs.String())
	}
}

func TestPanickingHandlerDoesNotStopOthers(t *testing.T) {
	bus, logs := newBus(t)
	called := false

	_, _ = bus.Subscribe("UserRegistered", func(ctx context.Context, event events.Event) error {
		panic("boom")
	})
	_, _ = bus.Subscribe("UserRegistered", func(ctx context.Context, event events.Event) error {
		called = true
		return nil
	})

	err := bus.Publish(context.Background(), userRegistered{UserID: "1"})
	if err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("expected a panic error, got %v", err)
	}
	if !called {
		t.Fatal("subsequent handler was skipped")
	}
	if !strings.Contains(logs.String(), "boom") {
		t.Fatalf("panic was not logged: %s", logs.String())
	}
}

func TestSubscribeValidation(t *testing.T) {
	bus, _ := newBus(t)

	if _, err := bus.Subscribe("", func(context.Context, events.Event) error { return nil }); err == nil {
		t.Fatal("expected an error for an empty event name")
	}
	if _, err := bus.Subscribe("UserRegistered", nil); err == nil {
		t.Fatal("expected an error for a nil handler")
	}
}

func TestPublishValidation(t *testing.T) {
	bus, _ := newBus(t)

	if err := bus.Publish(context.Background(), nil); err == nil {
		t.Fatal("expected an error for a nil event")
	}
	if err := bus.Publish(context.Background(), emptyName{}); err == nil {
		t.Fatal("expected an error for an empty event name")
	}
}

func TestPublishWithoutSubscribers(t *testing.T) {
	bus, _ := newBus(t)
	if err := bus.Publish(context.Background(), userRegistered{UserID: "1"}); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

func TestConcurrentSubscribeAndPublish(t *testing.T) {
	bus, _ := newBus(t)
	var wg sync.WaitGroup
	event := userRegistered{UserID: "1"}

	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			unsubscribe, err := bus.Subscribe("UserRegistered", func(context.Context, events.Event) error { return nil })
			if err == nil {
				unsubscribe()
			}
		}()
		go func() {
			defer wg.Done()
			_ = bus.Publish(context.Background(), event)
		}()
	}
	wg.Wait()
}

type emptyName struct{}

func (emptyName) EventName() string { return " " }

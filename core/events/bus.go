// Package events provides a minimal in-process event dispatcher.
//
// Rules of use (see the technical specification):
//   - event names are past tense facts: UserRegistered, OrderPlaced;
//   - publish only after the state change is committed;
//   - handlers must be idempotent when a repeat is possible;
//   - events are not a substitute for a synchronous call whose result is
//     required immediately;
//   - no broker, no outbox in this package: add transactional outbox only for
//     events that must survive a process crash.
//
// Delivery is synchronous and does not spawn goroutines, so Publish returns
// after every handler finished. Handler errors are logged and joined into the
// returned error; there is no automatic retry in the MVP.
package events

import (
	"context"
	stderrors "errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/Night565/backend_kit/core/logger"
)

// Event is a fact that has already happened.
type Event interface {
	EventName() string
}

// Handler reacts to an event. It must be idempotent.
type Handler func(ctx context.Context, event Event) error

// Bus dispatches events to in-process subscribers. It is safe for concurrent
// use, including subscribing while events are published.
type Bus struct {
	mu     sync.RWMutex
	nextID uint64
	subs   map[string][]subscription
	log    *slog.Logger
}

type subscription struct {
	id      uint64
	handler Handler
}

// NewBus builds a bus. A nil logger discards handler errors; pass the
// application logger in production.
func NewBus(log *slog.Logger) *Bus {
	if log == nil {
		log = logger.Nop()
	}
	return &Bus{
		subs: make(map[string][]subscription),
		log:  log,
	}
}

// Subscribe registers a handler for an event name. The returned function
// removes the subscription and is safe to call more than once.
func (b *Bus) Subscribe(name string, handler Handler) (func(), error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("events: subscriber name is required")
	}
	if handler == nil {
		return nil, fmt.Errorf("events: subscriber handler for %q is nil", name)
	}

	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.subs[name] = append(b.subs[name], subscription{id: id, handler: handler})
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() { b.unsubscribe(name, id) })
	}, nil
}

func (b *Bus) unsubscribe(name string, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	current := b.subs[name]
	remaining := current[:0]
	for _, sub := range current {
		if sub.id != id {
			remaining = append(remaining, sub)
		}
	}
	if len(remaining) == 0 {
		delete(b.subs, name)
		return
	}
	b.subs[name] = remaining
}

// Publish delivers event to every current subscriber of its name. Handlers run
// sequentially in subscription order. All handlers are invoked even when an
// earlier one fails; the joined error reports each failure.
func (b *Bus) Publish(ctx context.Context, event Event) error {
	if event == nil {
		return fmt.Errorf("events: event is nil")
	}
	name := strings.TrimSpace(event.EventName())
	if name == "" {
		return fmt.Errorf("events: event name is empty")
	}

	b.mu.RLock()
	handlers := make([]Handler, 0, len(b.subs[name]))
	for _, sub := range b.subs[name] {
		handlers = append(handlers, sub.handler)
	}
	b.mu.RUnlock()

	if len(handlers) == 0 {
		return nil
	}

	errs := make([]error, 0, len(handlers))
	for _, handler := range handlers {
		if err := b.invoke(ctx, name, handler, event); err != nil {
			errs = append(errs, err)
		}
	}
	return stderrors.Join(errs...)
}

func (b *Bus) invoke(ctx context.Context, name string, handler Handler, event Event) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("events: handler for %q panicked: %v", name, recovered)
		}
		if err != nil {
			b.log.Error("event handler failed", "event", name, "error", err)
		}
	}()

	return handler(ctx, event)
}

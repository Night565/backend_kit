// Package clock provides an injectable time source so that domain and
// application code never calls time.Now directly and stays testable.
package clock

import (
	"sync"
	"time"
)

// Clock is the minimal time abstraction used by the Kit. Keep it small: add
// methods only when a real consumer needs them.
type Clock interface {
	Now() time.Time
}

// System is a Clock backed by the standard library.
type System struct{}

// Now returns the current local time.
func (System) Now() time.Time { return time.Now() }

// New returns a Clock backed by the system time.
func New() Clock { return System{} }

// Fake is a controllable Clock for tests. It is safe for concurrent use.
type Fake struct {
	mu  sync.Mutex
	now time.Time
}

// NewFake returns a Fake clock set to now.
func NewFake(now time.Time) *Fake {
	return &Fake{now: now}
}

// Now returns the current fake time.
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Set replaces the fake time.
func (f *Fake) Set(now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = now
}

// Advance moves the fake time forward by d. Negative values move it backwards.
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

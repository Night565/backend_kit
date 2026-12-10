package clock_test

import (
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/clock"
)

func TestFakeNowSetAdvance(t *testing.T) {
	start := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	fake := clock.NewFake(start)

	if got := fake.Now(); !got.Equal(start) {
		t.Fatalf("Now() = %v, want %v", got, start)
	}

	next := start.Add(time.Hour)
	fake.Set(next)
	if got := fake.Now(); !got.Equal(next) {
		t.Fatalf("Now() after Set = %v, want %v", got, next)
	}

	fake.Advance(30 * time.Minute)
	if got, want := fake.Now(), next.Add(30*time.Minute); !got.Equal(want) {
		t.Fatalf("Now() after Advance = %v, want %v", got, want)
	}
}

func TestSystemNowIsNotZero(t *testing.T) {
	if got := clock.New().Now(); got.IsZero() {
		t.Fatal("system clock returned zero time")
	}
}

package main

import (
	"testing"
	"time"
)

func TestValidateTimeouts(t *testing.T) {
	if err := validateTimeouts(defaultMigrateTimeout, defaultLockTimeout, defaultUnlockTimeout); err != nil {
		t.Fatalf("default timeouts: %v", err)
	}
	if err := validateTimeouts(6*time.Minute, 5*time.Minute, time.Minute); err == nil {
		t.Fatal("timeout equal to the lock budget must be rejected")
	}
	if err := validateTimeouts(5*time.Minute, 5*time.Minute, time.Minute); err == nil {
		t.Fatal("timeout shorter than the lock budget must be rejected")
	}
}

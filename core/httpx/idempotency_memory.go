package httpx

import (
	"context"
	"sync"
	"time"
)

type MemoryIdempotencyStore struct {
	mu        sync.Mutex
	records   map[string]IdempotencyRecord
	now       func() time.Time
	lastSweep time.Time
}

func NewMemoryIdempotencyStore() *MemoryIdempotencyStore {
	return NewMemoryIdempotencyStoreWithClock(time.Now)
}

func NewMemoryIdempotencyStoreWithClock(now func() time.Time) *MemoryIdempotencyStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryIdempotencyStore{
		records:   make(map[string]IdempotencyRecord),
		now:       now,
		lastSweep: now(),
	}
}

func (s *MemoryIdempotencyStore) Begin(_ context.Context, key, fingerprint string, ttl time.Duration) (IdempotencyRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.sweep(now, ttl)

	if record, ok := s.records[key]; ok && now.Before(record.ExpiresAt) {
		return cloneRecord(record), false, nil
	}

	record := IdempotencyRecord{
		Fingerprint: fingerprint,
		InProgress:  true,
		ExpiresAt:   now.Add(ttl),
	}
	s.records[key] = record
	return cloneRecord(record), true, nil
}

func (s *MemoryIdempotencyStore) Complete(_ context.Context, key string, record IdempotencyRecord, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	record.InProgress = false
	record.ExpiresAt = s.now().Add(ttl)
	s.records[key] = cloneRecord(record)
	return nil
}

func (s *MemoryIdempotencyStore) Abort(_ context.Context, key, fingerprint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.records[key]
	if ok && record.Fingerprint == fingerprint && record.InProgress {
		delete(s.records, key)
	}
	return nil
}

func (s *MemoryIdempotencyStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

func (s *MemoryIdempotencyStore) sweep(now time.Time, ttl time.Duration) {
	interval := ttl / 2
	if interval < time.Minute {
		interval = time.Minute
	}
	if now.Sub(s.lastSweep) < interval {
		return
	}
	for key, record := range s.records {
		if !now.Before(record.ExpiresAt) {
			delete(s.records, key)
		}
	}
	s.lastSweep = now
}

func cloneRecord(record IdempotencyRecord) IdempotencyRecord {
	clone := record
	if record.Header != nil {
		clone.Header = make(map[string][]string, len(record.Header))
		for name, values := range record.Header {
			clone.Header[name] = append([]string(nil), values...)
		}
	}
	if record.Body != nil {
		clone.Body = append([]byte(nil), record.Body...)
	}
	return clone
}

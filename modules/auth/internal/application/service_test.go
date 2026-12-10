package application

import "testing"

type noDummyHasher struct{}

func (noDummyHasher) Hash(password string) (string, error) { return "hash:" + password, nil }
func (noDummyHasher) Compare(_, _ string) error            { return nil }
func (noDummyHasher) NeedsRehash(string) bool              { return false }
func (noDummyHasher) DummyHash() string                    { return "" }

func TestNewValidatesDependencies(t *testing.T) {
	valid := Config{
		Store:  newFakeStore(),
		Hasher: &fakeHasher{},
		Tokens: &fakeTokens{},
	}

	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "missing store", mutate: func(cfg *Config) { cfg.Store = nil }},
		{name: "missing hasher", mutate: func(cfg *Config) { cfg.Hasher = nil }},
		{name: "missing tokens", mutate: func(cfg *Config) { cfg.Tokens = nil }},
		{name: "missing dummy hash", mutate: func(cfg *Config) { cfg.Hasher = noDummyHasher{} }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := valid
			test.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestNewAppliesDefaults(t *testing.T) {
	service, err := New(Config{
		Store:  newFakeStore(),
		Hasher: &fakeHasher{},
		Tokens: &fakeTokens{},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if service.sessionTTL != DefaultSessionTTL {
		t.Fatalf("session TTL = %v, want %v", service.sessionTTL, DefaultSessionTTL)
	}
	if service.idleTTL != DefaultIdleTTL {
		t.Fatalf("idle TTL = %v, want %v", service.idleTTL, DefaultIdleTTL)
	}
	if service.clock == nil {
		t.Fatal("clock must have a default")
	}
	if service.registrationOpen {
		t.Fatal("registration must be closed by default")
	}
}

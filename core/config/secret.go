package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"gopkg.in/yaml.v3"
)

// redacted replaces a secret value wherever a configuration is printed.
const redacted = "[REDACTED]"

// Secret wraps a sensitive configuration value such as a database URL, API key
// or session signing key. It is safe to pass around and to log: every common
// formatting path (fmt, JSON, YAML, slog) renders the redacted marker instead
// of the value. Use Reveal to read the actual secret at the point of use.
type Secret string

// Reveal returns the underlying secret. Call it as late as possible and never
// store the result in a long-lived log field.
func (s Secret) Reveal() string { return string(s) }

// IsSet reports whether the secret has a non-empty value.
func (s Secret) IsSet() bool { return s != "" }

// String implements fmt.Stringer with redaction.
func (s Secret) String() string {
	if s == "" {
		return ""
	}
	return redacted
}

// GoString implements fmt.GoStringer with redaction.
func (s Secret) GoString() string {
	return "config.Secret(" + s.String() + ")"
}

// LogValue implements slog.LogValuer with redaction.
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(s.String())
}

// MarshalJSON redacts the secret.
func (s Secret) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

// MarshalYAML redacts the secret.
func (s Secret) MarshalYAML() (any, error) {
	return s.String(), nil
}

// UnmarshalYAML reads a secret from YAML. Prefer sourcing secrets from
// environment variables via SecretFromEnv.
func (s *Secret) UnmarshalYAML(node *yaml.Node) error {
	var raw string
	if err := node.Decode(&raw); err != nil {
		return err
	}
	*s = Secret(raw)
	return nil
}

// SecretFromEnv reads a required secret from the environment. It returns an
// error naming the variable, never its value.
func SecretFromEnv(name string) (Secret, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("config: environment variable %s is not set", name)
	}
	return Secret(value), nil
}

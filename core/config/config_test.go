package config_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Night565/backend_kit/core/config"
)

type testConfig struct {
	App struct {
		Name     string `yaml:"name" env:"APP_NAME" validate:"required"`
		Env      string `yaml:"env" env:"APP_ENV" validate:"oneof=development production"`
		HTTPAddr string `yaml:"http_addr" env:"APP_HTTP_ADDR"`
	} `yaml:"app"`
	Postgres struct {
		DSNEnv   string        `yaml:"dsn_env" env:"POSTGRES_DSN_ENV" validate:"required"`
		MaxConns int32         `yaml:"max_conns" env:"POSTGRES_MAX_CONNS" validate:"gte=1"`
		Timeout  time.Duration `yaml:"timeout" env:"POSTGRES_TIMEOUT"`
	} `yaml:"postgres"`
	Token config.Secret `yaml:"token" env:"TOKEN"`
}

const validYAML = `
app:
  name: client-store
  env: development
  http_addr: ":8080"
postgres:
  dsn_env: DATABASE_URL
  max_conns: 10
  timeout: 5s
`

func writeTempConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadFromYAMLAndEnvOverrides(t *testing.T) {
	path := writeTempConfig(t, validYAML)
	t.Setenv("APP_HTTP_ADDR", ":9090")
	t.Setenv("POSTGRES_MAX_CONNS", "20")
	t.Setenv("POSTGRES_TIMEOUT", "10s")
	t.Setenv("TOKEN", "super-secret")

	cfg, err := config.Load[testConfig](config.Options{File: path})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.App.Name != "client-store" {
		t.Errorf("name = %q", cfg.App.Name)
	}
	if cfg.App.HTTPAddr != ":9090" {
		t.Errorf("http_addr = %q, want env override", cfg.App.HTTPAddr)
	}
	if cfg.Postgres.MaxConns != 20 {
		t.Errorf("max_conns = %d, want env override", cfg.Postgres.MaxConns)
	}
	if cfg.Postgres.Timeout != 10*time.Second {
		t.Errorf("timeout = %v, want env override", cfg.Postgres.Timeout)
	}
	if cfg.Token.Reveal() != "super-secret" {
		t.Errorf("token = %q, want env override", cfg.Token.Reveal())
	}
}

func TestLoadAppliesEnvPrefix(t *testing.T) {
	path := writeTempConfig(t, validYAML)
	t.Setenv("KIT_APP_NAME", "prefixed-store")

	cfg, err := config.Load[testConfig](config.Options{File: path, EnvPrefix: "KIT"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.App.Name != "prefixed-store" {
		t.Errorf("name = %q, want prefixed env override", cfg.App.Name)
	}
}

func TestLoadRejectsUnknownYAMLKeys(t *testing.T) {
	path := writeTempConfig(t, `
app:
  name: client-store
  http_adr: ":8080"
postgres:
  dsn_env: DATABASE_URL
`)

	_, err := config.Load[testConfig](config.Options{File: path})
	if err == nil {
		t.Fatal("expected an error for an unknown key")
	}
	if !strings.Contains(err.Error(), "http_adr") {
		t.Fatalf("error %q does not mention the unknown key", err)
	}
}

func TestLoadRejectsMultipleDocuments(t *testing.T) {
	path := writeTempConfig(t, validYAML+"---\napp:\n  name: second\n")
	_, err := config.Load[testConfig](config.Options{File: path})
	if err == nil || !strings.Contains(err.Error(), "multiple yaml documents") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadRejectsSecretInYAML(t *testing.T) {
	path := writeTempConfig(t, validYAML+"token: plain-text\n")
	_, err := config.Load[testConfig](config.Options{File: path})
	if err == nil || !strings.Contains(err.Error(), "environment variable") {
		t.Fatalf("error = %v", err)
	}
}

type sliceEnvConfig struct {
	Values []string `yaml:"values" env:"VALUES"`
}

func TestLoadRejectsEnvForUnsupportedType(t *testing.T) {
	_, err := config.LoadFromBytes[sliceEnvConfig]([]byte("values: []\n"), config.Options{})
	if err == nil || !strings.Contains(err.Error(), "unsupported field type") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadReportsAllMissingRequiredFields(t *testing.T) {
	path := writeTempConfig(t, "app:\n  env: development\n")

	_, err := config.Load[testConfig](config.Options{File: path})
	if err == nil {
		t.Fatal("expected a validation error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "app.name: required") {
		t.Errorf("error %q does not mention app.name", msg)
	}
	if !strings.Contains(msg, "postgres.dsn_env: required") {
		t.Errorf("error %q does not mention postgres.dsn_env", msg)
	}
}

func TestLoadRejectsInvalidEnumValue(t *testing.T) {
	path := writeTempConfig(t, `
app:
  name: client-store
  env: staging
postgres:
  dsn_env: DATABASE_URL
`)

	_, err := config.Load[testConfig](config.Options{File: path})
	if err == nil {
		t.Fatal("expected a validation error")
	}
	if !strings.Contains(err.Error(), "app.env: oneof") {
		t.Fatalf("error %q does not mention the enum violation", err)
	}
}

func TestLoadRejectsInvalidEnvValue(t *testing.T) {
	path := writeTempConfig(t, validYAML)
	t.Setenv("POSTGRES_TIMEOUT", "soon")

	_, err := config.Load[testConfig](config.Options{File: path})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "POSTGRES_TIMEOUT") {
		t.Fatalf("error %q does not name the variable", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := config.Load[testConfig](config.Options{File: filepath.Join(t.TempDir(), "absent.yaml")})
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestLoadEnvOnly(t *testing.T) {
	t.Setenv("APP_NAME", "env-only")
	t.Setenv("APP_ENV", "production")
	t.Setenv("POSTGRES_DSN_ENV", "DATABASE_URL")
	t.Setenv("POSTGRES_MAX_CONNS", "1")

	cfg, err := config.Load[testConfig](config.Options{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.App.Name != "env-only" || cfg.App.Env != "production" {
		t.Fatalf("unexpected config: %+v", cfg.App)
	}
}

type rangedConfig struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}

func (c *rangedConfig) Validate() error {
	if c.Max < c.Min {
		return fmt.Errorf("max must be greater than or equal to min")
	}
	return nil
}

func TestLoadCallsValidateMethod(t *testing.T) {
	_, err := config.LoadFromBytes[rangedConfig]([]byte("min: 10\nmax: 5\n"), config.Options{})
	if err == nil {
		t.Fatal("expected a cross-field validation error")
	}
	if !strings.Contains(err.Error(), "max must be greater than or equal to min") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSecretIsRedactedEverywhere(t *testing.T) {
	cfg := testConfig{Token: "super-secret"}
	cfg.App.Name = "client-store"

	if got := cfg.Token.String(); got != "[REDACTED]" {
		t.Errorf("fmt %%s = %q", got)
	}
	if got := fmt.Sprintf("%+v", cfg); strings.Contains(got, "super-secret") {
		t.Errorf("fmt %%+v leaked the secret: %q", got)
	}

	jsonData, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}
	if strings.Contains(string(jsonData), "super-secret") {
		t.Errorf("json leaked the secret: %s", jsonData)
	}

	yamlData, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatalf("yaml marshal: %v", err)
	}
	if strings.Contains(string(yamlData), "super-secret") {
		t.Errorf("yaml leaked the secret: %s", yamlData)
	}

	var buf bytes.Buffer
	for _, handler := range []slog.Handler{
		slog.NewJSONHandler(&buf, nil),
		slog.NewTextHandler(&buf, nil),
	} {
		buf.Reset()
		logger := slog.New(handler)
		logger.Info("config", "config", cfg, "token", cfg.Token)
		if strings.Contains(buf.String(), "super-secret") {
			t.Errorf("%T leaked the secret: %s", handler, buf.String())
		}
		if !strings.Contains(buf.String(), "[REDACTED]") {
			t.Errorf("%T did not render the redaction marker: %s", handler, buf.String())
		}
	}
}

func TestSecretFromEnv(t *testing.T) {
	t.Setenv("SESSION_KEY", "abc")

	secret, err := config.SecretFromEnv("SESSION_KEY")
	if err != nil {
		t.Fatalf("SecretFromEnv: %v", err)
	}
	if secret.Reveal() != "abc" {
		t.Fatalf("secret = %q", secret.Reveal())
	}
	if secret.IsSet() != true {
		t.Fatal("IsSet = false for a set secret")
	}

	_, err = config.SecretFromEnv("KIT_ABSENT_VARIABLE")
	if err == nil {
		t.Fatal("expected an error for an absent variable")
	}
	if !strings.Contains(err.Error(), "KIT_ABSENT_VARIABLE") {
		t.Fatalf("error %q does not name the variable", err)
	}
}

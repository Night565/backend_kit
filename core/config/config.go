// Package config loads a client application's configuration from a YAML file
// and environment variables, then validates it before the application starts.
//
// The package is generic on purpose: every client application declares its own
// configuration struct and passes only the relevant parts to each module.
// Secrets should be referenced by environment variable name (for example
// postgres.dsn_env) rather than stored in YAML or Git.
package config

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/validation"
)

// Options controls how configuration is loaded.
type Options struct {
	// File is the YAML file path. Empty loads environment variables only.
	File string
	// FS optionally resolves File inside an fs.FS (embedded configs, tests).
	// When nil, File is read from the OS filesystem.
	FS fs.FS
	// EnvPrefix is prepended to every env tag value. A trailing underscore is
	// added automatically when missing.
	EnvPrefix string
	// LookupEnv overrides os.LookupEnv, mainly for tests.
	LookupEnv func(string) (string, bool)
}

// Validatable is implemented by configuration structs that need cross-field
// checks after YAML and environment values are applied.
type Validatable interface {
	Validate() error
}

// Load reads configuration of type T, applies environment overrides and
// validates the result. YAML parsing is strict: unknown keys are errors, so a
// typo cannot be silently ignored.
func Load[T any](opts Options) (*T, error) {
	cfg := new(T)

	if opts.File != "" {
		if err := decodeYAML(cfg, opts); err != nil {
			return nil, err
		}
	}

	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	if err := applyEnv(reflect.ValueOf(cfg).Elem(), normalizePrefix(opts.EnvPrefix), lookup); err != nil {
		return nil, err
	}

	if err := validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadFromBytes is a convenience for tests and embedded configuration. The
// data is parsed exactly like a YAML file.
func LoadFromBytes[T any](data []byte, opts Options) (*T, error) {
	cfg := new(T)
	if err := decodeYAMLReader(cfg, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	opts.File = ""

	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	if err := applyEnv(reflect.ValueOf(cfg).Elem(), normalizePrefix(opts.EnvPrefix), lookup); err != nil {
		return nil, err
	}
	if err := validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func decodeYAML[T any](cfg *T, opts Options) error {
	if opts.FS != nil {
		file, err := opts.FS.Open(opts.File)
		if err != nil {
			return fmt.Errorf("config: open %s: %w", opts.File, err)
		}
		defer file.Close()
		return decodeYAMLReader(cfg, file)
	}

	file, err := os.Open(opts.File)
	if err != nil {
		return fmt.Errorf("config: open %s: %w", opts.File, err)
	}
	defer file.Close()
	return decodeYAMLReader(cfg, file)
}

func decodeYAMLReader[T any](cfg *T, reader io.Reader) error {
	decoder := yaml.NewDecoder(reader)
	decoder.KnownFields(true)
	if err := decoder.Decode(cfg); err != nil {
		if err == io.EOF {
			return nil
		}
		return fmt.Errorf("config: decode yaml: %w", err)
	}
	return nil
}

func validate[T any](cfg *T) error {
	vl := validation.New(
		validation.WithTagNameFunc(yamlFieldName),
		validation.WithNamespaceTag("yaml"),
	)
	if err := vl.Struct(cfg); err != nil {
		return fmt.Errorf("config: invalid values: %s", formatValidationDetails(err))
	}

	if v, ok := any(cfg).(Validatable); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("config: %w", err)
		}
	}
	return nil
}

// formatValidationDetails renders a startup-friendly list such as
// "app.name: required". Values are never included.
func formatValidationDetails(err error) string {
	appErr, ok := apperrors.From(err)
	if !ok || len(appErr.Details) == 0 {
		return err.Error()
	}
	parts := make([]string, 0, len(appErr.Details))
	for _, detail := range appErr.Details {
		part := detail.Field
		if detail.Code != "" {
			part += ": " + detail.Code
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

// yamlFieldName resolves the configuration key used in error messages.
func yamlFieldName(field reflect.StructField) string {
	name := strings.SplitN(field.Tag.Get("yaml"), ",", 2)[0]
	if name == "" || name == "-" {
		name = strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
	}
	if name == "" || name == "-" {
		return field.Name
	}
	return name
}

func normalizePrefix(prefix string) string {
	if prefix == "" || strings.HasSuffix(prefix, "_") {
		return prefix
	}
	return prefix + "_"
}

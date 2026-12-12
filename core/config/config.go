package config

import (
	"bytes"
	stderrors "errors"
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

type Options struct {
	File string

	FS fs.FS

	EnvPrefix string

	LookupEnv func(string) (string, bool)
}

type Validatable interface {
	Validate() error
}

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
		defer func() { _ = file.Close() }()
		return decodeYAMLReader(cfg, file)
	}

	file, err := os.Open(opts.File)
	if err != nil {
		return fmt.Errorf("config: open %s: %w", opts.File, err)
	}
	defer func() { _ = file.Close() }()
	return decodeYAMLReader(cfg, file)
}

func decodeYAMLReader[T any](cfg *T, reader io.Reader) error {
	decoder := yaml.NewDecoder(reader)
	decoder.KnownFields(true)
	if err := decoder.Decode(cfg); err != nil {
		if stderrors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("config: decode yaml: %w", err)
	}

	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return fmt.Errorf("config: multiple yaml documents are not supported")
	} else if !stderrors.Is(err, io.EOF) {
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

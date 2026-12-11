package localstore

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
)

const (
	dirPerm  = 0o750
	filePerm = 0o640
)

var keyPattern = regexp.MustCompile(`^assets/[0-9a-f]{2}/[0-9a-f-]{36}/[a-z][a-z0-9_]*\.[a-z0-9]+$`)

type Store struct {
	root string
	temp string
}

func New(root string) (*Store, error) {
	if root == "" {
		return nil, fmt.Errorf("localstore: root directory is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("localstore: resolve root: %w", err)
	}
	if err := os.MkdirAll(absolute, dirPerm); err != nil {
		return nil, fmt.Errorf("localstore: create root: %w", err)
	}
	temp := filepath.Join(absolute, "tmp")
	if err := os.MkdirAll(temp, dirPerm); err != nil {
		return nil, fmt.Errorf("localstore: create temp directory: %w", err)
	}
	probe, err := os.CreateTemp(temp, "probe-*")
	if err != nil {
		return nil, fmt.Errorf("localstore: verify write access: %w", err)
	}
	probeName := probe.Name()
	if err := probe.Close(); err != nil {
		return nil, fmt.Errorf("localstore: close probe: %w", err)
	}
	if err := os.Remove(probeName); err != nil {
		return nil, fmt.Errorf("localstore: remove probe: %w", err)
	}

	return &Store{root: absolute, temp: temp}, nil
}

func (s *Store) Put(ctx context.Context, key string, data []byte) error {
	path, err := s.path(key)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return fmt.Errorf("localstore: create directory: %w", err)
	}

	file, err := os.CreateTemp(s.temp, "blob-*")
	if err != nil {
		return fmt.Errorf("localstore: create temp file: %w", err)
	}
	tempName := file.Name()
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(tempName)
	}

	if err := file.Chmod(filePerm); err != nil {
		cleanup()
		return fmt.Errorf("localstore: chmod temp file: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("localstore: write temp file: %w", err)
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("localstore: sync temp file: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tempName)
		return fmt.Errorf("localstore: close temp file: %w", err)
	}
	if err := ctx.Err(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		_ = os.Remove(tempName)
		return fmt.Errorf("localstore: rename blob: %w", err)
	}
	return nil
}

func (s *Store) Open(_ context.Context, key string) (io.ReadSeekCloser, error) {
	path, err := s.path(key)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		if stderrors.Is(err, fs.ErrNotExist) {
			return nil, ports.ErrBlobNotFound
		}
		return nil, fmt.Errorf("localstore: open blob: %w", err)
	}
	return file, nil
}

func (s *Store) Delete(_ context.Context, key string) error {
	path, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !stderrors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("localstore: delete blob: %w", err)
	}
	return nil
}

func (s *Store) path(key string) (string, error) {
	if !keyPattern.MatchString(key) {
		return "", fmt.Errorf("localstore: invalid key")
	}
	return filepath.Join(s.root, filepath.FromSlash(key)), nil
}

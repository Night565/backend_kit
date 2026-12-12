package migrations

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Source struct {
	Name       string
	FS         fs.FS
	MinVersion int64
	MaxVersion int64
}

func NewMulti(db *sql.DB, sources []Source, cfg Config, log *slog.Logger) (*Runner, error) {
	merged, err := Merge(sources)
	if err != nil {
		return nil, err
	}
	return New(db, merged, cfg, log)
}

func Merge(sources []Source) (fs.FS, error) {
	files := make(map[string][]byte)
	versions := make(map[int64]string)

	for index, source := range sources {
		name := source.Name
		if name == "" {
			name = fmt.Sprintf("source %d", index+1)
		}
		if source.FS == nil {
			return nil, fmt.Errorf("migrations: source %q has no filesystem", name)
		}

		entries, err := fs.ReadDir(source.FS, ".")
		if err != nil {
			return nil, fmt.Errorf("migrations: read source %q: %w", name, err)
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
				continue
			}

			version, ok := migrationVersion(entry.Name())
			if !ok {
				return nil, fmt.Errorf("migrations: source %q: file %q has no numeric version", name, entry.Name())
			}
			if source.MinVersion > 0 || source.MaxVersion > 0 {
				if source.MinVersion <= 0 || source.MaxVersion <= 0 {
					return nil, fmt.Errorf("migrations: source %q must declare both min and max version", name)
				}
				if source.MinVersion > source.MaxVersion {
					return nil, fmt.Errorf("migrations: source %q has an invalid version range %d-%d", name, source.MinVersion, source.MaxVersion)
				}
				if version < source.MinVersion || version > source.MaxVersion {
					return nil, fmt.Errorf("migrations: source %q: version %d is outside the declared range %d-%d", name, version, source.MinVersion, source.MaxVersion)
				}
			}

			location := name + "/" + entry.Name()
			if previous, exists := versions[version]; exists {
				return nil, fmt.Errorf("migrations: duplicate version %d in %s and %s", version, previous, location)
			}

			data, err := fs.ReadFile(source.FS, entry.Name())
			if err != nil {
				return nil, fmt.Errorf("migrations: read %s: %w", location, err)
			}

			versions[version] = location
			files[entry.Name()] = data
		}
	}

	return memoryFS{files: files}, nil
}

func migrationVersion(filename string) (int64, bool) {
	base := strings.TrimSuffix(filename, ".sql")
	index := strings.IndexByte(base, '_')
	if index <= 0 {
		return 0, false
	}
	version, err := strconv.ParseInt(base[:index], 10, 64)
	if err != nil || version <= 0 {
		return 0, false
	}
	return version, true
}

type memoryFS struct {
	files map[string][]byte
}

func (m memoryFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return &memoryDir{fs: m}, nil
	}

	data, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return &memoryFile{
		name:   path.Base(name),
		reader: bytes.NewReader(data),
		size:   int64(len(data)),
	}, nil
}

func (m memoryFS) ReadFile(name string) ([]byte, error) {
	data, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return append([]byte(nil), data...), nil
}

func (m memoryFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	entries := make([]fs.DirEntry, 0, len(m.files))
	for filename, data := range m.files {
		entries = append(entries, fs.FileInfoToDirEntry(memoryInfo{
			name: filename,
			size: int64(len(data)),
		}))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}

type memoryFile struct {
	name   string
	reader *bytes.Reader
	size   int64
}

func (f *memoryFile) Stat() (fs.FileInfo, error) {
	return memoryInfo{name: f.name, size: f.size}, nil
}

func (f *memoryFile) Read(p []byte) (int, error) {
	return f.reader.Read(p)
}

func (f *memoryFile) Close() error {
	return nil
}

type memoryDir struct {
	fs     memoryFS
	offset int
}

func (d *memoryDir) Stat() (fs.FileInfo, error) {
	return memoryInfo{name: ".", dir: true}, nil
}

func (d *memoryDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: ".", Err: fs.ErrInvalid}
}

func (d *memoryDir) Close() error {
	return nil
}

func (d *memoryDir) ReadDir(count int) ([]fs.DirEntry, error) {
	entries, err := d.fs.ReadDir(".")
	if err != nil {
		return nil, err
	}
	remaining := entries[d.offset:]
	if count > 0 && count < len(remaining) {
		remaining = remaining[:count]
	}
	d.offset += len(remaining)
	if count > 0 && len(remaining) == 0 {
		return nil, io.EOF
	}
	return remaining, nil
}

type memoryInfo struct {
	name string
	size int64
	dir  bool
}

func (i memoryInfo) Name() string { return i.name }

func (i memoryInfo) Size() int64 { return i.size }

func (i memoryInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

func (i memoryInfo) ModTime() time.Time { return time.Time{} }

func (i memoryInfo) IsDir() bool { return i.dir }

func (i memoryInfo) Sys() any { return nil }

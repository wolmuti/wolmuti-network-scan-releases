// Package store keeps application data as JSON files that are replaced
// atomically, so a crash never leaves a truncated file behind.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// File is a JSON document held in memory and mirrored on disk.
type File[T any] struct {
	mu   sync.Mutex
	path string
	key  *Key
	data T
}

// Open loads path, starting from def when the file does not exist. A damaged
// file is set aside rather than overwritten. With a key the file is encrypted,
// and with an empty path the data stays in memory.
func Open[T any](path string, key *Key, def T) (*File[T], error) {
	f := &File[T]{path: path, key: key, data: def}
	if path == "" {
		return f, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if b, err = key.open(b); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &f.data); err != nil {
		if err := os.Rename(path, path+".damaged"); err != nil {
			return nil, err
		}
		f.data = def
	}
	return f, nil
}

// View calls fn with the current data. fn must not keep references to it.
func (f *File[T]) View(fn func(T)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f.data)
}

// Update lets fn modify the data and saves the result unless fn fails.
func (f *File[T]) Update(fn func(*T) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := fn(&f.data); err != nil {
		return err
	}
	if f.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(f.data, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	return WriteAtomic(f.path, f.key.seal(b))
}

// WriteAtomic replaces path with a private file containing b.
func WriteAtomic(path string, b []byte) error {
	t, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created with mode 0600
	if err != nil {
		return err
	}
	_, err = t.Write(b)
	if err == nil {
		err = t.Sync()
	}
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(t.Name(), path)
	}
	if err != nil {
		os.Remove(t.Name())
	}
	return err
}

// PortableDir, when it exists next to the executable, holds the data of the
// portable edition.
const PortableDir = "dati-data"

// Dir is the data directory: UNS_DATA_DIR, the portable folder, or the
// configuration folder of the user.
func Dir() string {
	if d := os.Getenv("UNS_DATA_DIR"); d != "" {
		return d
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), PortableDir)
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "UniversalNetworkScan")
}

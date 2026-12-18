package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Pending writes a state of the preferences or the history taken earlier.
//
// Saves run off the UI, each in its own goroutine, so they may finish in
// another order than they were taken. A save older than the last one written
// to its file does nothing, so that it never brings back an older state.
type Pending func() error

// store writes one file, in the order its states were taken.
type store struct {
	mu      sync.Mutex
	taken   uint64 // the latest state taken
	written uint64 // the latest state written
}

var (
	configWriter    store
	historyWriter   store
	favoritesWriter store
	djWriter        store
)

// later encodes v now, and returns the function that writes it.
func (s *store) later(file string, v any) Pending {
	data, err := json.MarshalIndent(v, "", "  ")
	s.mu.Lock()
	s.taken++
	seq := s.taken
	s.mu.Unlock()
	return func() error {
		if err != nil {
			return err
		}
		p, err := filePath(dirName, file)
		if err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if seq <= s.written {
			return nil // a newer state is already there
		}
		if err := writeAtomic(p, append(data, '\n')); err != nil {
			return err
		}
		s.written = seq
		return nil
	}
}

// writeAtomic replaces the file at path with data. The data goes to a
// temporary file next to it, which is then renamed over it: whatever stops
// the app, the file is either the old one or the new one, never half of it.
func writeAtomic(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	// On disk before the rename, or a crash of the system could leave the
	// new name on an empty file.
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Chmod(0o644); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

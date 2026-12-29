package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/tenderclock-govt-tender-deadline-emd/internal/tenders"
)

// Store keeps the tender register in memory and on disk in one plain JSON file.
//
// There is no database and no server beyond the loopback one. The file sits
// wherever -data points, so it can live in a backed-up folder. Writes go to a
// temporary file in the same directory and are renamed over the old one, so a
// crash or a full disk leaves the previous good file intact rather than half a
// new one.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *tenders.Register
}

// OpenStore loads the data file, or starts an empty register if there is not
// one yet. It refuses an empty or unreadable file rather than opening it as new
// — opening a truncated file as a fresh register would silently lose a whole
// bid book.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: tenders.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new register", absolute)
	}
	loaded := tenders.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock.
func (s *Store) Read(fn func(r *tenders.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against a copy of the register under a write lock, saves the
// copy, and only then makes it the register. If fn or the save fails, memory
// and disk both still hold what they held before.
func (s *Store) Write(fn func(r *tenders.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.copy()
	if err != nil {
		return err
	}
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.register = next
	return nil
}

// ReplaceTenders swaps every tender for the ones given (an import that replaces
// rather than merges), keeping the owner's business details and settings.
func (s *Store) ReplaceTenders(replacement []tenders.Tender) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fresh := tenders.New()
	fresh.Business = s.register.Business
	fresh.Settings = s.register.Settings
	fresh.Tenders = replacement
	fresh.Normalise()
	if err := s.save(fresh); err != nil {
		return err
	}
	s.register = fresh
	return nil
}

func (s *Store) copy() (*tenders.Register, error) {
	raw, err := json.Marshal(s.register)
	if err != nil {
		return nil, fmt.Errorf("could not copy the register: %w", err)
	}
	next := tenders.New()
	if err := json.Unmarshal(raw, next); err != nil {
		return nil, fmt.Errorf("could not copy the register: %w", err)
	}
	next.Normalise()
	return next, nil
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target. The register holds a
// business's bid book and EMD records, so it is written owner-readable only.
func (s *Store) save(register *tenders.Register) error {
	raw, err := json.MarshalIndent(register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}

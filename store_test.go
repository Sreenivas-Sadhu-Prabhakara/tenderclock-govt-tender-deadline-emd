package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/tenderclock-govt-tender-deadline-emd/internal/tenders"
)

func TestStorePersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.Write(func(r *tenders.Register) error {
		saved, err := r.Put(tenders.Tender{Ref: "GEM/1", Work: "road", ABCPaise: 1000000000})
		id = saved.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Re-open: the tender is still there, unchanged.
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	again.Read(func(r *tenders.Register) {
		if tn, ok := r.Find(id); ok && tn.Ref == "GEM/1" && tn.ABCPaise == 1000000000 {
			found = true
		}
	})
	if !found {
		t.Error("the saved tender did not survive a reopen")
	}
}

// Trap 23: an empty or truncated data file must be refused, not opened as a new
// (empty) register — that would silently discard the whole bid book.
func TestStoreRefusesEmptyAndBadFile(t *testing.T) {
	dir := t.TempDir()

	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(empty); err == nil {
		t.Error("an empty data file should be refused, not opened as new")
	}

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(bad); err == nil {
		t.Error("invalid JSON should be refused")
	}
}

// A failed write must leave the previous good file intact (atomic replace).
func TestStoreWriteFailureKeepsOldData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(r *tenders.Register) error {
		_, err := r.Put(tenders.Tender{Ref: "KEEP", Work: "keep me"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// A write whose fn errors must not change what is on disk.
	errWrite := s.Write(func(r *tenders.Register) error { return errBoom })
	if errWrite == nil {
		t.Fatal("expected the failing write to error")
	}
	reopen, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	reopen.Read(func(r *tenders.Register) { n = len(r.Tenders) })
	if n != 1 {
		t.Errorf("a failed write changed the data file, now %d tenders", n)
	}
}

var errBoom = &boom{}

type boom struct{}

func (*boom) Error() string { return "boom" }

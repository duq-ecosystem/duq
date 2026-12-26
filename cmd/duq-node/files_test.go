package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostFileStore(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "sample.bin")
	store := hostFileStore{}

	if n, exists, err := store.StatPartial(path); err != nil || exists || n != 0 {
		t.Fatalf("StatPartial(missing) = (%d, %v, %v)", n, exists, err)
	}

	w, err := store.OpenWrite(path, 0o600, true, 0)
	if err != nil {
		t.Fatalf("OpenWrite() error = %v", err)
	}
	if _, err := w.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := w.Pause(); err != nil {
		t.Fatalf("Pause() error = %v", err)
	}
	if n, exists, err := store.StatPartial(path); err != nil || !exists || n != 2 {
		t.Fatalf("StatPartial(paused) = (%d, %v, %v)", n, exists, err)
	}

	w2, err := store.OpenWrite(path, 0o600, true, 2)
	if err != nil {
		t.Fatalf("OpenWrite(resume) error = %v", err)
	}
	if _, err := w2.Write([]byte("!")); err != nil {
		t.Fatal(err)
	}
	if err := w2.Commit(); err != nil {
		t.Fatalf("Commit() error = %v", err)
	}

	r, size, _, err := store.OpenRead(path)
	if err != nil {
		t.Fatalf("OpenRead() error = %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if size != 3 {
		t.Fatalf("size = %d, want 3", size)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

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

	w, err := store.OpenWrite(path, 0o600, true)
	if err != nil {
		t.Fatalf("OpenWrite() error = %v", err)
	}
	if _, err := w.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit() error = %v", err)
	}

	r, size, _, err := store.OpenRead(path)
	if err != nil {
		t.Fatalf("OpenRead() error = %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if size != 2 {
		t.Fatalf("size = %d, want 2", size)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

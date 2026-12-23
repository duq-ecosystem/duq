package atomicfile

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Pipeline: A replaced file is whole or untouched.
// Pipeline: A replaced file is synced before it takes its name.
func TestWriteReplacesTheFileWholeWithItsModeAndLeavesNoOther(t *testing.T) {
	t.Parallel()
	for _, mode := range []fs.FileMode{0o600, 0o644} {
		dir := t.TempDir()
		path := filepath.Join(dir, "file")
		if err := os.WriteFile(path, []byte("an older and longer content"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Write(path, []byte("new"), mode); err != nil {
			t.Fatalf("Write(%s, new, %v) = %v; want nil", path, mode, err)
		}
		data, err := os.ReadFile(path) //nolint:gosec // G304: a file of the test's own directory.
		if err != nil || string(data) != "new" {
			t.Errorf("ReadFile after Write = %q, %v; want %q, nil", data, err, "new")
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("Stat after Write = %v, %v; want the mode %v", info, err, mode)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Errorf("ReadDir after Write = %v, %v; want the file alone", entries, err)
		}
	}
}

// Pipeline: A write that fails leaves the older file and no other.
func TestAWriteThatFailsLeavesTheFileAndNoOther(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// A directory at the path cannot be replaced by a file.
	path := filepath.Join(dir, "file")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("new"), 0o600); err == nil {
		t.Error("Write(a directory, new, 0600) = nil; want an error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Errorf("ReadDir after the failed Write = %v, %v; want the untouched directory alone", entries, err)
	}
}

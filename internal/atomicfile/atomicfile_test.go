package atomicfile_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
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
		if err := atomicfile.Write(path, []byte("new"), mode); err != nil {
			t.Fatalf("Write: %v", err)
		}
		data, err := os.ReadFile(path) //nolint:gosec // G304: a file of the test's own directory.
		if err != nil || string(data) != "new" {
			t.Errorf("the file holds %q, %v; want %q", data, err, "new")
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat = %v", err)
		}
		if info.Mode().Perm() != mode {
			t.Errorf("the file's mode is %v, want %v", info.Mode().Perm(), mode)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Errorf("the directory holds %v, %v; want the file alone", entries, err)
		}
	}
}

func TestAWriteThatFailsLeavesTheFileAndNoOther(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// A directory at the path cannot be replaced by a file.
	path := filepath.Join(dir, "file")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.Write(path, []byte("new"), 0o600); err == nil {
		t.Fatal("Write over a directory = nil, want an error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Errorf("the directory holds %v, %v; want the untouched directory alone", entries, err)
	}
}

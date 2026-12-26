package host

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalFilesReadWriteCommitAndAbort(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.bin")
	want := []byte("streaming payload")
	if err := os.WriteFile(srcPath, want, 0o600); err != nil {
		t.Fatal(err)
	}

	lf := LocalFiles{}
	r, size, mode, err := lf.OpenRead(srcPath)
	if err != nil {
		t.Fatalf("OpenRead() error = %v", err)
	}
	got, err := io.ReadAll(r)
	if closeErr := r.Close(); closeErr != nil {
		t.Fatalf("Close() error = %v", closeErr)
	}
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if !bytes.Equal(got, want) || size != int64(len(want)) || mode == 0 {
		t.Fatalf("OpenRead got len=%d size=%d mode=%o", len(got), size, mode)
	}

	// Relative path rejected.
	if _, _, _, err := lf.OpenRead("relative.bin"); err == nil {
		t.Fatal("OpenRead(relative) expected error")
	}
	// Directory rejected.
	if _, _, _, err := lf.OpenRead(dir); err == nil {
		t.Fatal("OpenRead(dir) expected error")
	}

	// Atomic write + commit.
	dstPath := filepath.Join(dir, "nested", "dst.bin")
	w, err := lf.OpenWrite(dstPath, 0o600, false)
	if err != nil {
		t.Fatalf("OpenWrite() error = %v", err)
	}
	if _, err := w.Write(want); err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(); err != nil {
		t.Fatalf("Commit() error = %v", err)
	}
	readBack, err := os.ReadFile(filepath.Clean(dstPath))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readBack, want) {
		t.Fatalf("dst content = %q, want %q", readBack, want)
	}

	// Overwrite=false refuses existing destination.
	if _, err := lf.OpenWrite(dstPath, 0o600, false); err == nil {
		t.Fatal("OpenWrite(existing, overwrite=false) expected error")
	}

	// Abort removes temp file and leaves destination untouched.
	abortPath := filepath.Join(dir, "aborted.bin")
	w2, err := lf.OpenWrite(abortPath, 0o600, true)
	if err != nil {
		t.Fatal(err)
	}
	tmpName := w2.tmp
	if _, err := w2.Write([]byte("partial")); err != nil {
		t.Fatal(err)
	}
	if err := w2.Abort(); err != nil {
		t.Fatalf("Abort() error = %v", err)
	}
	if _, err := os.Stat(tmpName); !os.IsNotExist(err) {
		t.Fatalf("temp file %s still exists after Abort", tmpName)
	}
	if _, err := os.Stat(abortPath); !os.IsNotExist(err) {
		t.Fatalf("target file %s should not exist after Abort", abortPath)
	}
	// Idempotent Commit/Abort and invalid write path.
	if err := w.Commit(); err != nil {
		t.Fatalf("second Commit() error = %v", err)
	}
	if err := w2.Abort(); err != nil {
		t.Fatalf("second Abort() error = %v", err)
	}
	if _, err := lf.OpenWrite("relative.bin", 0, true); err == nil {
		t.Fatal("OpenWrite(relative) expected error")
	}
	defaultModePath := filepath.Join(dir, "default-mode.bin")
	w3, err := lf.OpenWrite(defaultModePath, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := w3.Commit(); err != nil {
		t.Fatal(err)
	}
}

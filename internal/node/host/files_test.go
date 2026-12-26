package host

import (
	"bytes"
	"crypto/sha256"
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

	// Relative path and directory rejected.
	if _, _, _, err := lf.OpenRead("relative.bin"); err == nil {
		t.Fatal("OpenRead(relative) expected error")
	}
	if _, _, _, err := lf.OpenRead(dir); err == nil {
		t.Fatal("OpenRead(dir) expected error")
	}
	if _, _, err := lf.StatPartial("relative.bin"); err == nil {
		t.Fatal("StatPartial(relative) expected error")
	}

	// Atomic write + commit.
	dstPath := filepath.Join(dir, "nested", "dst.bin")
	w, err := lf.OpenWrite(dstPath, 0o600, false, 0)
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

	// Overwrite=false refuses existing destination; negative offset rejected.
	if _, err := lf.OpenWrite(dstPath, 0o600, false, 0); err == nil {
		t.Fatal("OpenWrite(existing, overwrite=false) expected error")
	}
	if _, err := lf.OpenWrite(dstPath, 0o600, true, -1); err == nil {
		t.Fatal("OpenWrite(negative offset) expected error")
	}

	// Pause preserves .duqpart and resumes cleanly with HashPrefix + Commit.
	resumePath := filepath.Join(dir, "resumed.bin")
	wp, err := lf.OpenWrite(resumePath, 0o600, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wp.Write([]byte("first-half-")); err != nil {
		t.Fatal(err)
	}
	if err := wp.Pause(); err != nil {
		t.Fatalf("Pause() error = %v", err)
	}
	if err := wp.Pause(); err != nil {
		t.Fatalf("second Pause() error = %v", err)
	}
	partBytes, exists, err := lf.StatPartial(resumePath)
	if err != nil || !exists || partBytes != int64(len("first-half-")) {
		t.Fatalf("StatPartial() = (%d, %v, %v)", partBytes, exists, err)
	}
	if _, err := lf.OpenWrite(resumePath, 0o600, false, partBytes+5); err == nil {
		t.Fatal("OpenWrite(offset > partial size) expected error")
	}
	// Truncate partial when resuming at an earlier offset than disk size.
	wrTrunc, err := lf.OpenWrite(resumePath, 0o600, false, partBytes-2)
	if err != nil {
		t.Fatalf("OpenWrite(truncate resume) error = %v", err)
	}
	if _, err := wrTrunc.Write([]byte("f-")); err != nil {
		t.Fatal(err)
	}
	if err := wrTrunc.Pause(); err != nil {
		t.Fatal(err)
	}
	wr, err := lf.OpenWrite(resumePath, 0o600, false, partBytes)
	if err != nil {
		t.Fatalf("OpenWrite(resume) error = %v", err)
	}
	h := sha256.New()
	if n, err := wr.HashPrefix(h); err != nil || n != partBytes {
		t.Fatalf("HashPrefix() = (%d, %v), want %d", n, err, partBytes)
	}
	if _, err := wr.Write([]byte("second-half")); err != nil {
		t.Fatal(err)
	}
	_, _ = h.Write([]byte("second-half"))
	if err := wr.Commit(); err != nil {
		t.Fatalf("Commit(resumed) error = %v", err)
	}
	resumedData, err := os.ReadFile(filepath.Clean(resumePath))
	if err != nil || string(resumedData) != "first-half-second-half" {
		t.Fatalf("resumedData = %q, err = %v", resumedData, err)
	}
	if _, exists, err := lf.StatPartial(resumePath); err != nil || exists {
		t.Fatalf("StatPartial(after commit) = (%v, %v), want false", exists, err)
	}

	// Abort removes partial file and leaves destination untouched.
	abortPath := filepath.Join(dir, "aborted.bin")
	w2, err := lf.OpenWrite(abortPath, 0o600, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	partName := w2.part
	if _, err := w2.Write([]byte("partial")); err != nil {
		t.Fatal(err)
	}
	if err := w2.Abort(); err != nil {
		t.Fatalf("Abort() error = %v", err)
	}
	if _, err := os.Stat(partName); !os.IsNotExist(err) {
		t.Fatalf("partial file %s still exists after Abort", partName)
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
	if _, err := lf.OpenWrite("relative.bin", 0, true, 0); err == nil {
		t.Fatal("OpenWrite(relative) expected error")
	}
	defaultModePath := filepath.Join(dir, "default-mode.bin")
	w3, err := lf.OpenWrite(defaultModePath, 0, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := w3.HashPrefix(io.Discard); err != nil || n != 0 {
		t.Fatalf("HashPrefix(offset=0) = (%d, %v), want (0, nil)", n, err)
	}
	if err := w3.Commit(); err != nil {
		t.Fatal(err)
	}

	// Non-regular .duqpart directory rejected by StatPartial.
	badPartTarget := filepath.Join(dir, "badpart.bin")
	if err := os.Mkdir(partialFilePath(badPartTarget), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lf.StatPartial(badPartTarget); err == nil {
		t.Fatal("StatPartial(dir partial) expected error")
	}
}

package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/duq-ecosystem/duq/internal/credentials/file"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

func TestTheFileKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.CredentialsContract(t, func(t *testing.T) adapter.Credentials {
		t.Helper()
		return file.New(t.TempDir())
	})
}

func TestTheSavedFileIsReadableByItsOwnerOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if err := file.New(dir).Save(t.Context(), "T"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "credential"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("mode = %v, want %v", mode, os.FileMode(0o600))
	}
}

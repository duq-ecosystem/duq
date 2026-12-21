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
		t.Fatalf("Save(%q) = %v; want nil", "T", err)
	}
	info, err := os.Stat(filepath.Join(dir, "credential"))
	if err != nil {
		t.Fatalf("os.Stat of the saved file = %v; want nil", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the saved file has the mode %v; want %v", mode, os.FileMode(0o600))
	}
}

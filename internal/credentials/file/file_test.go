package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/duq-ecosystem/duq/internal/credentials/file"
)

func TestASavedSecretIsLoaded(t *testing.T) {
	t.Parallel()
	c := file.New(t.TempDir())

	if err := c.Save(t.Context(), "T"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	secret, ok, err := c.Load(t.Context())
	if err != nil || !ok || secret != "T" {
		t.Errorf("Load = %q, %v, %v; want %q, true, nil", secret, ok, err, "T")
	}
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

func TestLoadOfNothingReportsThatNothingIsKept(t *testing.T) {
	t.Parallel()

	secret, ok, err := file.New(t.TempDir()).Load(t.Context())
	if err != nil || ok || secret != "" {
		t.Errorf("Load = %q, %v, %v; want \"\", false, nil", secret, ok, err)
	}
}

func TestRemoveThenLoadReportsThatNothingIsKept(t *testing.T) {
	t.Parallel()
	c := file.New(t.TempDir())
	if err := c.Save(t.Context(), "T"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if err := c.Remove(t.Context()); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	secret, ok, err := c.Load(t.Context())
	if err != nil || ok || secret != "" {
		t.Errorf("Load = %q, %v, %v; want \"\", false, nil", secret, ok, err)
	}
}

func TestRemoveOfNothingIsNoError(t *testing.T) {
	t.Parallel()

	if err := file.New(t.TempDir()).Remove(t.Context()); err != nil {
		t.Errorf("Remove: %v", err)
	}
}

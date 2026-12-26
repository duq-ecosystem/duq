package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostActionRunner(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := hostActionRunner{}

	res, err := runner.ListDir(t.Context(), dir, false, 10)
	if err != nil {
		t.Fatalf("ListDir() error = %v", err)
	}
	if res.RootPath != dir || len(res.Entries) != 1 || res.Entries[0].Name != "sample.txt" {
		t.Fatalf("ListDir() = %+v", res)
	}
	if _, err := runner.ListDir(t.Context(), filepath.Join(dir, "missing"), false, 10); err == nil {
		t.Fatal("ListDir(missing) expected error")
	}

	execRes, err := runner.ExecCommand(t.Context(), "echo ok", dir, 10)
	if err != nil {
		t.Fatalf("ExecCommand() error = %v", err)
	}
	if execRes.ExitCode != 0 || !strings.Contains(execRes.Stdout, "ok") {
		t.Fatalf("ExecCommand() = %+v", execRes)
	}
	if _, err := runner.ExecCommand(t.Context(), "", dir, 10); err == nil {
		t.Fatal("ExecCommand(empty) expected error")
	}
}

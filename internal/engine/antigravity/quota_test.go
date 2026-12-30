package antigravity

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// Pipeline: Antigravity adapter parses subscription quota and forwards it over EngineService
func TestPipelineAntigravityQuotaParsesJSONAndEnvironment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Errorf("root.Close: %v", closeErr)
		}
	})

	envOut := filepath.Join(dir, "env.txt")
	argsOut := filepath.Join(dir, "args.txt")
	script := filepath.Join(dir, "agy")
	body := "#!/bin/sh\n" +
		"printf '%s' \"$*\" > " + argsOut + "\n" +
		"env > " + envOut + "\n" +
		"cat <<'EOF'\n" +
		`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":" Gemini Models ","description":" Frontier ","buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","description":"Refreshes soon","window":"weekly","remaining_fraction":0.86,"reset_time":"2027-01-03T20:35:26Z"},{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1.4},{"id":"low","name":"Clamped","window":"5h","remaining_fraction":-0.2}]}]}}}` + "\nEOF\n"
	f, err := root.OpenFile("agy", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(body); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	cfg := adapter.Config{Place: adapter.Place{Command: script, Dir: dir}}
	got, err := Adapter().Quota(t.Context(), cfg)
	if err != nil {
		t.Fatalf("Quota() error = %v", err)
	}
	want := []adapter.QuotaGroup{{
		Name:        "Gemini Models",
		Description: "Frontier",
		Buckets: []adapter.QuotaBucket{
			{ID: "gemini-weekly", Name: "Weekly Limit Remaining", Description: "Refreshes soon", Window: "weekly", RemainingFraction: 0.86, ResetTime: "2027-01-03T20:35:26Z"},
			{ID: "gemini-5h", Name: "Five Hour Limit Remaining", Window: "5h", RemainingFraction: 1},
			{ID: "low", Name: "Clamped", Window: "5h", RemainingFraction: 0},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Quota() = %+v, want %+v", got, want)
	}

	gotArgs, err := root.ReadFile("args.txt")
	if err != nil || string(gotArgs) != "usage --json" {
		t.Fatalf("args = %q (err=%v), want %q", gotArgs, err, "usage --json")
	}
	rawEnv, err := root.ReadFile("env.txt")
	if err != nil {
		t.Fatal(err)
	}
	var filtered []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(rawEnv)), "\n") {
		if strings.HasPrefix(line, "PWD=") || strings.HasPrefix(line, "SHLVL=") || strings.HasPrefix(line, "_=") {
			continue
		}
		filtered = append(filtered, line)
	}
	slices.Sort(filtered)
	wantEnv := []string{
		"AGY_CLI_AUTO_COMPACT_OVERRIDE=100%",
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1",
		"HOME=" + dir,
	}
	if !slices.Equal(filtered, wantEnv) {
		t.Fatalf("env = %q, want %q", filtered, wantEnv)
	}
}

func TestAntigravityQuotaErrors(t *testing.T) {
	t.Parallel()
	if _, err := parseUsageJSON([]byte(`{bad`)); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	if _, err := parseUsageJSON([]byte(`{"status":"ERROR"}`)); err == nil {
		t.Fatal("expected non-SUCCESS status error")
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Quota(canceled, adapter.Config{Place: adapter.Place{Command: "/nonexistent/agy", Dir: t.TempDir()}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Quota error = %v, want context.Canceled", err)
	}
}

package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os/exec"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	var line outputLine
	if err := json.Unmarshal([]byte(`{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s"}`), &line); err != nil {
		t.Fatal(err)
	}
	if _, err := line.outcome(""); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("outcome returned %v, want %v", err, engine.ErrNoUsage)
	}
}

// exitLog returns a configuration whose log is written to the returned buffer.
func exitLog() (engine.Config, *bytes.Buffer) {
	var log bytes.Buffer
	return engine.Config{Log: slog.New(slog.NewJSONHandler(&log, nil))}, &log
}

func TestEngineDoesNotReportAnExitItAskedFor(t *testing.T) {
	cfg, log := exitLog()
	closed, err := launch(cfg, exec.CommandContext(t.Context(), "cat"))
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.close(); err != nil {
		t.Fatal(err)
	}
	stopped, err := launch(cfg, exec.CommandContext(t.Context(), "cat"))
	if err != nil {
		t.Fatal(err)
	}
	if err := stopped.stop(); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Fatalf("the log holds %q after a close and a stop", log.String())
	}
}

func TestEngineReportsAnExitItDidNotAskFor(t *testing.T) {
	cfg, log := exitLog()
	p, err := launch(cfg, exec.CommandContext(t.Context(), "true"))
	if err != nil {
		t.Fatal(err)
	}
	<-p.exited
	if err := p.stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), `"msg":"engine exited"`) {
		t.Fatalf("the log holds %q, without the exit", log.String())
	}
}

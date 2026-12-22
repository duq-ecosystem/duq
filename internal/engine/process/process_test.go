package process_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
)

// exiting returns a process that exits at once with the error failed and answers a kill with kill.
func exiting(failed error, kill func() error, log *slog.Logger) *process.Process {
	_, inW := io.Pipe()
	outR, outW := io.Pipe()
	return process.New(inW, outR, kill, func() error { return errors.Join(outW.Close(), failed) }, log)
}

func logTo() (*slog.Logger, *bytes.Buffer) {
	var log bytes.Buffer
	return slog.New(slog.NewJSONHandler(&log, nil)), &log
}

func TestAnExitTheAdapterAskedForIsNotLogged(t *testing.T) {
	t.Parallel()
	log, written := logTo()
	stopped, _ := processtest.Awaiting(log, io.Discard)
	if err := stopped.Stop(); err != nil {
		t.Fatalf("Stop() = %v; want nil", err)
	}
	if !errors.Is(stopped.Err(), processtest.ErrKilled) || written.Len() != 0 {
		t.Errorf("Err() after Stop() = %v and the log holds %q; want %v and an empty log", stopped.Err(), written.String(), processtest.ErrKilled)
	}
}

func TestAnExitNobodyAskedForIsLoggedAndItsErrorKept(t *testing.T) {
	t.Parallel()
	log, written := logTo()
	failed := errors.New("exit status 2")
	p := exiting(failed, func() error { return nil }, log)
	if !errors.Is(p.Err(), failed) {
		t.Errorf("Err() = %v; want %v", p.Err(), failed)
	}
	if p.Running() {
		t.Error("Running() after the exit = true; want false")
	}
	if err := p.Stdout.Close(); err != nil {
		t.Fatalf("Stdout.Close() = %v; want nil", err)
	}
	if !strings.Contains(written.String(), `"msg":"engine exited"`) || !strings.Contains(written.String(), "exit status 2") {
		t.Errorf("the log holds %q; want the line engine exited with exit status 2", written.String())
	}
}

func TestAProcessThatExitedIsSignalledNoMore(t *testing.T) {
	t.Parallel()
	log, _ := logTo()
	kills := 0
	p := exiting(nil, func() error { kills++; return nil }, log)
	if err := p.Err(); err != nil {
		t.Fatalf("Err() = %v; want nil", err)
	}
	if err := p.Kill(); err != nil {
		t.Errorf("Kill() after the exit = %v; want nil", err)
	}
	if err := p.Stop(); err != nil {
		t.Errorf("Stop() after the exit = %v; want nil", err)
	}
	if kills != 0 {
		t.Errorf("Kill() and Stop() after the exit signalled the runtime %d times; want 0", kills)
	}
}

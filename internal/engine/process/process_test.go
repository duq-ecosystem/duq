package process_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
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
		t.Fatalf("Stop: %v", err)
	}
	if !errors.Is(stopped.Err(), processtest.ErrKilled) || written.Len() != 0 {
		t.Fatalf("Err after Stop = %v and the log holds %q; want %v and nothing", stopped.Err(), written.String(), processtest.ErrKilled)
	}
}

func TestAnExitNobodyAskedForIsLoggedAndItsErrorKept(t *testing.T) {
	t.Parallel()
	log, written := logTo()
	failed := errors.New("exit status 2")
	p := exiting(failed, func() error { return os.ErrProcessDone }, log)
	if !errors.Is(p.Err(), failed) {
		t.Errorf("Err = %v, want %v", p.Err(), failed)
	}
	if p.Running() {
		t.Error("Running after the exit = true")
	}
	if err := p.Kill(); err != nil {
		t.Errorf("Kill after the exit = %v, want nil", err)
	}
	if err := p.Stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(written.String(), `"msg":"engine exited"`) || !strings.Contains(written.String(), "exit status 2") {
		t.Fatalf("the log holds %q, without the exit and its error", written.String())
	}
}

func TestPipelineALongLineOfStandardErrorIsReadWhole(t *testing.T) {
	t.Parallel()
	log, written := logTo()
	long := strings.Repeat("x", 70000)

	stderr, _ := process.Stderr(log)

	if _, err := io.Copy(stderr, strings.NewReader(long+"\nnext\n")); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(written.String(), `"line":"`+long+`"`) || !strings.Contains(written.String(), `"line":"next"`) {
		t.Fatalf("the log holds %d bytes without both lines: %.200q", written.Len(), written.String())
	}
}

func TestPipelineAClosedProcessLogsNothingLater(t *testing.T) {
	t.Parallel()
	log, written := logTo()
	stderr, flush := process.Stderr(log)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	p := process.New(inW, outR, func() error { return inR.CloseWithError(processtest.ErrKilled) }, func() error {
		_, err := io.Copy(io.Discard, inR)
		_, last := io.WriteString(stderr, "last words")
		flush()
		return errors.Join(err, last, outW.Close())
	}, log)

	if err := p.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	if !strings.Contains(written.String(), `"line":"last words"`) {
		t.Fatalf("the log holds %q when Stop returned, without the last line of standard error", written.String())
	}
}

// endless is a step that does not end before its context does.
func endless(ctx context.Context) (struct{}, error) {
	<-ctx.Done()
	return struct{}{}, ctx.Err()
}

func TestPipelineAStepPastItsTimeoutStopsWhatItLeftRunning(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stopped := false
		_, err := process.Timed(t.Context(), time.Minute, endless, func() error {
			stopped = true
			return nil
		})
		if !errors.Is(err, engine.ErrTimeout) || !stopped {
			t.Fatalf("the step ended with %v, stopped %v; want %v and stopped", err, stopped, engine.ErrTimeout)
		}
	})
}

func TestPipelineAStepWhoseCallerIsGoneEndsWithTheCallersError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		caller, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		stopped := false
		_, err := process.Timed(caller, time.Minute, endless, func() error {
			stopped = true
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, engine.ErrTimeout) || !stopped {
			t.Fatalf("the step ended with %v, stopped %v; want the caller's error and stopped", err, stopped)
		}
	})
}

func TestAStopThatFailsIsPartOfTheTimeoutsError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		failed := errors.New("kill failed")
		_, err := process.Timed(t.Context(), time.Minute, endless, func() error { return failed })
		if !errors.Is(err, engine.ErrTimeout) || !errors.Is(err, failed) {
			t.Fatalf("the step ended with %v, want %v and %v", err, engine.ErrTimeout, failed)
		}
	})
}

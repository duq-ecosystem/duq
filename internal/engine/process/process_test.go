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
	p := exiting(failed, func() error { return os.ErrProcessDone }, log)
	if !errors.Is(p.Err(), failed) {
		t.Errorf("Err() = %v; want %v", p.Err(), failed)
	}
	if p.Running() {
		t.Error("Running() after the exit = true; want false")
	}
	if err := p.Kill(); err != nil {
		t.Errorf("Kill() after the exit = %v; want nil", err)
	}
	if err := p.Stdout.Close(); err != nil {
		t.Fatalf("Stdout.Close() = %v; want nil", err)
	}
	if !strings.Contains(written.String(), `"msg":"engine exited"`) || !strings.Contains(written.String(), "exit status 2") {
		t.Errorf("the log holds %q; want the line engine exited with exit status 2", written.String())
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
			t.Errorf("Timed(endless) = %v, stopped %v; want %v and stopped", err, stopped, engine.ErrTimeout)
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
			t.Errorf("Timed(endless) past the caller's deadline = %v, stopped %v; want %v, not %v, and stopped", err, stopped, context.DeadlineExceeded, engine.ErrTimeout)
		}
	})
}

// Pipeline: A step that fails after its context ended returns the context's error.
func TestAStopThatFailsIsPartOfTheErrorOfTheEndThatCameFirst(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		caller time.Duration
		want   error
	}{
		{name: "the_callers_context_ends_first", caller: time.Second, want: context.DeadlineExceeded},
		{name: "the_time_limit_ends_first", caller: time.Hour, want: engine.ErrTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				caller, cancel := context.WithTimeout(t.Context(), tc.caller)
				defer cancel()
				failed := errors.New("kill failed")
				_, err := process.Timed(caller, time.Minute, endless, func() error { return failed })
				if !errors.Is(err, tc.want) || !errors.Is(err, failed) {
					t.Errorf("Timed(endless) with a failing stop = %v; want %v and %v", err, tc.want, failed)
				}
			})
		})
	}
}

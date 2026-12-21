package process_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/process"
)

// errKilled is the error of the wait of a process the test killed.
var errKilled = errors.New("signal: killed")

// awaiting returns a process that runs until its input is closed or it is killed, then closes its output; log gets
// what the process logs.
func awaiting(log *slog.Logger) *process.Process {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	killed := make(chan struct{})
	var kill sync.Once
	return process.New(inW, outR,
		func() error {
			kill.Do(func() { close(killed) })
			return nil
		},
		func() error {
			read := make(chan error, 1)
			go func() {
				_, err := io.Copy(io.Discard, inR)
				read <- err
			}()
			select {
			case err := <-read:
				return errors.Join(err, outW.Close())
			case <-killed:
				return errors.Join(inR.Close(), <-read, outW.Close(), errKilled)
			}
		}, log)
}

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
	closed := awaiting(log)
	if err := closed.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	stopped := awaiting(log)
	if err := stopped.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !errors.Is(stopped.Err(), errKilled) {
		t.Errorf("Err after Stop = %v, want %v", stopped.Err(), errKilled)
	}
	if written.Len() != 0 {
		t.Fatalf("the log holds %q after a close and a stop", written.String())
	}
}

func TestAnExitNobodyAskedForIsLoggedAndItsErrorKept(t *testing.T) {
	t.Parallel()
	log, written := logTo()
	failed := errors.New("exit status 2")
	p := exiting(failed, func() error { return os.ErrProcessDone }, log)
	<-p.Exited()
	if p.Running() {
		t.Error("Running after the exit = true")
	}
	if !errors.Is(p.Err(), failed) {
		t.Errorf("Err = %v, want %v", p.Err(), failed)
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

	process.LogLines(io.NopCloser(strings.NewReader(long+"\nnext\n")), log)

	if !strings.Contains(written.String(), `"line":"`+long+`"`) || !strings.Contains(written.String(), `"line":"next"`) {
		t.Fatalf("the log holds %d bytes without both lines: %.200q", written.Len(), written.String())
	}
}

func TestPipelineAClosedProcessLogsNothingLater(t *testing.T) {
	t.Parallel()
	log, written := logTo()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	stderrR, stderrW := io.Pipe()
	p := process.New(inW, outR, func() error { return inR.CloseWithError(errKilled) }, func() error {
		_, err := io.Copy(io.Discard, inR)
		_, last := io.WriteString(stderrW, "last words\n")
		return errors.Join(err, last, stderrW.Close(), outW.Close())
	}, log)
	process.LogFrom(p, stderrR, log)

	if err := p.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	if !strings.Contains(written.String(), `"line":"last words"`) {
		t.Fatalf("the log holds %q when Stop returned, without the last line of standard error", written.String())
	}
}

// Package process is what the engine adapters share to run a runtime: a step bounded by its timeout, and a started
// runtime with its standard streams.
package process

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Timed runs step within timeout. A step that fails once the time limit, not ctx, has ended returns
// engine.ErrTimeout, joined with the error of stop, when it is set, which stops what the step left running.
func Timed[T any](ctx context.Context, timeout time.Duration, step func(context.Context) (T, error), stop func() error) (T, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := step(limited)
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		var none T
		if stop == nil {
			return none, engine.ErrTimeout
		}
		return none, errors.Join(engine.ErrTimeout, stop())
	}
	return out, err
}

// Process is a started runtime: its standard input and output, and how it is killed and waited for.
type Process struct {
	// Stdin is the runtime's standard input.
	Stdin io.WriteCloser
	// Stdout is the runtime's standard output; it reads to its end once the runtime has exited.
	Stdout io.ReadCloser
	kill   func() error
	// asked is set once Kill, Stop or Close has asked the runtime to end: an exit after it is not logged.
	asked atomic.Bool
	// exited is closed once the wait has returned; err then holds its error.
	exited chan struct{}
	err    error
	// logging is the reader of the standard error, which Stop and Close wait for after the exit.
	logging sync.WaitGroup
}

// New returns the process of the streams, ended by kill and waited for by wait, which one goroutine calls. An exit
// that neither Kill, Stop nor Close asked for is logged to log with the error of the wait.
func New(stdin io.WriteCloser, stdout io.ReadCloser, kill, wait func() error, log *slog.Logger) *Process {
	p := &Process{Stdin: stdin, Stdout: stdout, kill: kill, exited: make(chan struct{})}
	go func() {
		p.err = wait()
		if !p.asked.Load() {
			log.Info("engine exited", "status", p.err)
		}
		close(p.exited)
	}()
	return p
}

// Start starts the runtime's cmd with pipes as its standard streams and writes every line it writes to its standard
// error to log, and returns its process.
func Start(cmd *exec.Cmd, log *slog.Logger) (*Process, error) {
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stdoutW.Close())
	}
	cmd.Stdout, cmd.Stderr = stdoutW, stderrW
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	// The child holds its own copies of the write ends; the reads end when it exits.
	err = errors.Join(err, stdoutW.Close(), stderrW.Close())
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stderrR.Close())
	}
	p := New(stdin, stdoutR, cmd.Process.Kill, cmd.Wait, log)
	p.logFrom(stderrR, log)
	return p, nil
}

// logFrom writes every line of the standard error stderr of p to log until its end.
func (p *Process) logFrom(stderr io.ReadCloser, log *slog.Logger) {
	p.logging.Go(func() { logLines(stderr, log) })
}

// logLines writes every line of the standard error stderr, of any length, to log until its end, and closes it.
func logLines(stderr io.ReadCloser, log *slog.Logger) {
	lines := bufio.NewReader(stderr)
	var err error
	for err == nil {
		var line string
		line, err = lines.ReadString('\n')
		if line != "" {
			log.Info("engine stderr", "line", strings.TrimSuffix(line, "\n"))
		}
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if err := errors.Join(err, stderr.Close()); err != nil {
		log.Error("engine stderr", "error", err)
	}
}

// Exited is closed once the process has exited.
func (p *Process) Exited() <-chan struct{} { return p.exited }

// Running reports whether the process has not exited.
func (p *Process) Running() bool {
	select {
	case <-p.exited:
		return false
	default:
		return true
	}
}

// Err returns the error of the wait, once the process has exited.
func (p *Process) Err() error {
	<-p.exited
	return p.err
}

// Kill kills the process; a process that has exited already is no error.
func (p *Process) Kill() error {
	p.asked.Store(true)
	if err := p.kill(); !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

// Stop kills the process, waits until it has exited, also when the kill failed, and closes its output.
func (p *Process) Stop() error {
	err := p.Kill()
	p.wait()
	return errors.Join(err, p.Stdout.Close())
}

// Close closes the input of the process, waits until it has exited, without a kill, and closes its output.
func (p *Process) Close() error {
	p.asked.Store(true)
	err := p.Stdin.Close()
	p.wait()
	return errors.Join(err, p.Stdout.Close())
}

// wait waits until the process has exited and the reader of its standard error has ended.
func (p *Process) wait() {
	<-p.exited
	p.logging.Wait()
}

// Package process is what the engine adapters share to run a runtime: a step bounded by its timeout, a started
// runtime with its standard streams, and the runtime kept between steps.
package process

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Timed runs step within timeout. A step that fails once the time limit or ctx has ended returns engine.ErrTimeout,
// or the error of ctx when ctx ended first, joined with the error of stop, when it is set, which stops what the step
// left running.
func Timed[T any](ctx context.Context, timeout time.Duration, step func(context.Context) (T, error), stop func() error) (T, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := step(limited)
	if err == nil || limited.Err() == nil {
		return out, err
	}
	err = ctx.Err()
	if err == nil {
		err = engine.ErrTimeout
	}
	if stop != nil {
		err = errors.Join(err, stop())
	}
	var none T
	return none, err
}

// Process is a started runtime: its standard input and output, and how it is killed and waited for.
type Process struct {
	// Stdin is the runtime's standard input.
	Stdin io.WriteCloser
	// Stdout is the runtime's standard output; it reads to its end once the runtime has exited.
	Stdout io.ReadCloser
	kill   func() error
	// asked is set once Kill or Stop has asked the runtime to end: an exit after it is not logged.
	asked atomic.Bool
	// exited is closed once the wait has returned; err then holds its error.
	exited chan struct{}
	err    error
}

// New returns the process of the streams, ended by kill and waited for by wait, which one goroutine calls. An exit
// that neither Kill nor Stop asked for is logged to log with the error of the wait.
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

// Start starts the runtime's cmd as the leader of a process group of its own, with pipes as its standard streams,
// writes every line it writes to its standard error to log, and returns its process. When the runtime exits, what is
// left of its group is killed, so that every pipe reaches its end; the wait of the process ends once standard error
// has.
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
	// Every process the runtime starts is born into its group.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	// The child holds its own copies of the write ends.
	err = errors.Join(err, stdoutW.Close(), stderrW.Close())
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stderrR.Close())
	}
	logged := make(chan error, 1)
	go func() {
		stderr := &lines{log: log}
		_, err := io.Copy(stderr, stderrR)
		stderr.flush()
		logged <- errors.Join(err, stderrR.Close())
	}()
	kill := func() error { return killGroup(cmd.Process.Pid) }
	return New(stdin, stdoutR, kill, func() error {
		err := cmd.Wait()
		return errors.Join(err, kill(), <-logged)
	}, log), nil
}

// killGroup kills every process of the group the runtime of pid leads; a group that is gone already is no error.
func killGroup(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGKILL); !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

// lines is the standard error of a runtime: it writes every line written to it, of any length, to its log.
type lines struct {
	log     *slog.Logger
	partial []byte
}

// Write writes every line p completes to the log and keeps the rest.
func (l *lines) Write(p []byte) (int, error) {
	l.partial = append(l.partial, p...)
	for {
		line, rest, found := bytes.Cut(l.partial, []byte("\n"))
		if !found {
			return len(p), nil
		}
		l.log.Info("engine stderr", "line", string(line))
		l.partial = rest
	}
}

// flush writes the last line, one without a newline, to the log.
func (l *lines) flush() {
	if len(l.partial) > 0 {
		l.log.Info("engine stderr", "line", string(l.partial))
		l.partial = nil
	}
}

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

// Kill kills the process.
func (p *Process) Kill() error {
	p.asked.Store(true)
	return p.kill()
}

// Stop kills the process, waits until it has exited, also when the kill failed, and closes its output.
func (p *Process) Stop() error {
	err := p.Kill()
	<-p.exited
	return errors.Join(err, p.Stdout.Close())
}

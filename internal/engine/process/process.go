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

// Start starts the runtime's cmd with pipes as its standard streams and writes every line it writes to its standard
// error to log, and returns its process. The wait of the process ends when the runtime exits, though a child of it
// still holds its standard error; closing Stdout, after the exit, logs what standard error still holds and closes it.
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
	// The child holds its own copies of the write ends.
	err = errors.Join(err, stdoutW.Close(), stderrW.Close())
	if err != nil {
		return nil, errors.Join(err, stdoutR.Close(), stderrR.Close())
	}
	out := &output{File: stdoutR, stderr: stderrR, read: make(chan struct{})}
	go func() {
		defer close(out.read)
		stderr := &lines{log: log}
		// The copy ends when every holder of the write end has closed it, or when Close has set the read's deadline;
		// what the pipe still holds then is read without waiting.
		_, err := io.Copy(stderr, stderrR)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			err = drain(stderrR, stderr)
		}
		if err != nil {
			log.Error("engine stderr", "error", err)
		}
		stderr.flush()
	}()
	return New(stdin, out, cmd.Process.Kill, cmd.Wait, log), nil
}

// drain writes to w what the pipe r holds now, without waiting for more.
func drain(r *os.File, w io.Writer) error {
	if err := r.SetReadDeadline(time.Time{}); err != nil {
		return err
	}
	conn, err := r.SyscallConn()
	if err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	for {
		var n int
		var readErr error
		if err := conn.Read(func(fd uintptr) bool {
			n, readErr = syscall.Read(int(fd), buf)
			return true
		}); err != nil {
			return err
		}
		switch {
		case errors.Is(readErr, syscall.EAGAIN), readErr == nil && n == 0:
			return nil
		case readErr != nil:
			return readErr
		}
		if _, err := w.Write(buf[:n]); err != nil {
			return err
		}
	}
}

// output is the standard output of a started runtime; closing it closes its standard error too.
type output struct {
	*os.File
	stderr *os.File
	// read is closed once every line of standard error is written to the log.
	read chan struct{}
}

// Close ends the read of standard error by its deadline, so that what the pipe holds is logged without waiting for a
// child of the runtime that still holds it, and closes standard output and standard error.
func (o *output) Close() error {
	err := o.stderr.SetReadDeadline(time.Now())
	<-o.read
	return errors.Join(err, o.File.Close(), o.stderr.Close())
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
	<-p.exited
	return errors.Join(err, p.Stdout.Close())
}

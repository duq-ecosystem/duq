package engine

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ErrClosed is the error of a step on a closed engine.
var ErrClosed = errors.New("the engine is closed")

// Timed runs step within timeout. A step that fails once the time limit, not ctx, has ended returns ErrTimeout, joined
// with the error of stop, when it is set, which stops what the step left running.
func Timed[T any](ctx context.Context, timeout time.Duration, step func(context.Context) (T, error), stop func() error) (T, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := step(limited)
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		var none T
		if stop == nil {
			return none, ErrTimeout
		}
		return none, errors.Join(ErrTimeout, stop())
	}
	return out, err
}

// Start starts the runtime's cmd with pipes as its standard streams and writes every line it writes to its standard
// error to log. It returns the runtime's standard input and output; the output reads to its end once the runtime has
// exited.
func Start(cmd *exec.Cmd, log *slog.Logger) (io.WriteCloser, io.ReadCloser, error) {
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return nil, nil, errors.Join(err, stdoutR.Close(), stdoutW.Close())
	}
	cmd.Stdout, cmd.Stderr = stdoutW, stderrW
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	// The child holds its own copies of the write ends; the reads end when it exits.
	err = errors.Join(err, stdoutW.Close(), stderrW.Close())
	if err != nil {
		return nil, nil, errors.Join(err, stdoutR.Close(), stderrR.Close())
	}
	go func() {
		lines := bufio.NewScanner(stderrR)
		for lines.Scan() {
			log.Info("engine stderr", "line", lines.Text())
		}
		if err := errors.Join(lines.Err(), stderrR.Close()); err != nil {
			log.Error("engine stderr", "error", err)
		}
	}()
	return stdin, stdoutR, nil
}

// WritePrivate writes data to the file at path, readable and writable by its owner only, and creates its directory.
func WritePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	// WriteFile sets the mode of a file it creates only.
	return os.Chmod(path, 0o600)
}

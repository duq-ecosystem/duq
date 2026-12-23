// Package process is what the engine adapters of a vendor's runtime share: a started runtime, whose error output and
// end are logged, and the runtime kept between steps.
package process

import (
	"fmt"
	"io"
	"log/slog"
	"os/exec"

	"github.com/duq-ecosystem/duq/internal/child"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// Process is a started runtime.
type Process = child.Process

// New returns the process of child.New whose exit that neither Kill nor Stop asked for is logged to log with the error
// of the wait.
func New(stdin io.WriteCloser, stdout io.ReadCloser, kill, wait func() error, log *slog.Logger) *Process {
	return child.New(stdin, stdout, kill, wait, exited(log))
}

// Start starts the runtime's cmd as child.Start does, and writes every line of its standard error and an exit that
// was not asked for to log.
func Start(cmd *exec.Cmd, log *slog.Logger) (*Process, error) {
	return child.Start(cmd, func(line string) { log.Info("engine stderr", "line", line) }, exited(log))
}

// exited returns what logs the exit of a runtime to log.
func exited(log *slog.Logger) func(error) {
	return func(status error) { log.Info("engine exited", "status", status) }
}

// SignIn runs cmd, the command of the sign-in of the runtime named name, on the owner's terminal t, where the runtime
// shows and asks on its own. Duq reads nothing of it.
func SignIn(cmd *exec.Cmd, t adapter.Terminal, name string) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.In, t.Out, t.Err
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the %s sign-in failed: %w", name, err)
	}
	return nil
}

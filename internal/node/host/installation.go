// Package host is the node's side of the machine: the switch of the engine of the installation, the readiness
// notification of the service manager, and the installer of the node's unit.
package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/programs"
)

// Installation is the installation the node's own program lies in.
type Installation struct{}

// Switch runs duq switch engine, where duq is the program of that name in the directory of the node's own executable,
// with the node's environment. It returns nil when the program exits with 0; otherwise an error whose text is what the
// program wrote to its standard error, or the error of its start when it wrote nothing.
func (Installation) Switch(ctx context.Context, engine string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, err = filepath.EvalSymlinks(self)
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(self), "duq"), programs.Switch, engine) //nolint:gosec // G204: the program duq beside this program's own executable.
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if text := strings.TrimSpace(stderr.String()); text != "" {
			return errors.New(text)
		}
		return err
	}
	return nil
}

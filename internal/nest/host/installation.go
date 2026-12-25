// Package host is the nest's side of the server machine: switching the Compose engine, signaling systemd readiness,
// and installing duq-nest.service.
package host

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/programs"
)

// Installation is the directory the programs of an installation lie in.
type Installation string

// Switch runs duq switch <engine> in the installation directory.
func (dir Installation) Switch(ctx context.Context, engine string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, filepath.Join(string(dir), "duq"), programs.Switch, engine) //nolint:gosec // G204: fixed installation duq binary.
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if text := strings.TrimSpace(stderr.String()); text != "" {
			return errors.New(text)
		}
		return err
	}
	return nil
}

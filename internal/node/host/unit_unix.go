//go:build !windows

package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
)

// unit is the name of the node's systemd unit.
const unit = "duq-node"

const userUnitTemplate = `[Unit]
Description=Duq node
After=network-online.target
Wants=network-online.target

[Service]
Type=notify
NotifyAccess=main
TimeoutStartSec=infinity
KillMode=process
Environment=ACCESSIBILITY_ENABLED=1
EnvironmentFile=%s
ExecStart=%s
Restart=always
RestartSec=2

[Install]
WantedBy=default.target
`

// InstallUnit writes the systemd unit duq-node.service into unitDir, running executable with envFile, and then
// reloads systemd, enables the unit, and restarts it; each systemctl call writes its standard error to stderr.
func InstallUnit(ctx context.Context, envFile, unitDir, executable string, stderr io.Writer) error {
	return installUnit(ctx, false, unitTemplate, envFile, unitDir, executable, stderr)
}

// InstallUserUnit writes the systemd --user unit duq-node.service into unitDir, running executable with envFile,
// creating unitDir if missing, and enables/restarts the user unit.
func InstallUserUnit(ctx context.Context, envFile, unitDir, executable string, stderr io.Writer) error {
	if err := os.MkdirAll(unitDir, 0o750); err != nil {
		return err
	}
	return installUnit(ctx, true, userUnitTemplate, envFile, unitDir, executable, stderr)
}

func installUnit(ctx context.Context, user bool, tmpl, envFile, unitDir, executable string, stderr io.Writer) error {
	if err := validateEnvFile(envFile); err != nil {
		return err
	}
	text := fmt.Appendf(nil, tmpl, strings.ReplaceAll(envFile, "%", "%%"), strconv.Quote(strings.ReplaceAll(executable, "%", "%%")))
	if err := atomicfile.Write(filepath.Join(unitDir, unit+".service"), text, 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", unit}, {"restart", unit}} {
		if err := runSystemctl(ctx, user, stderr, args...); err != nil {
			return err
		}
	}
	return nil
}

// UninstallUnit stops and disables duq-node.service, removes the unit file and optional envFile, and reloads systemd.
func UninstallUnit(ctx context.Context, user bool, unitDir, envFile string, stderr io.Writer) error {
	disableErr := runSystemctl(ctx, user, stderr, "disable", "--now", unit)
	if err := os.Remove(filepath.Join(unitDir, unit+".service")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(disableErr, err)
	}
	reloadErr := runSystemctl(ctx, user, stderr, "daemon-reload")
	if envFile != "" {
		if err := os.Remove(envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(disableErr, reloadErr, err)
		}
	}
	if reloadErr != nil && disableErr != nil {
		return nil //nolint:nilerr // no active systemd session when both disable and daemon-reload fail.
	}
	return reloadErr
}

func runSystemctl(ctx context.Context, user bool, stderr io.Writer, args ...string) error {
	if user {
		args = append([]string{"--user"}, args...)
	}
	cmd := exec.CommandContext(ctx, "systemctl", args...) //nolint:gosec // G204: systemctl with fixed program arguments.
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// Supervise is only used on Windows Task Scheduler hosts.
func Supervise(context.Context, string, string) error {
	return errors.New("supervise is only supported on Windows")
}

// AttachParentConsole is a no-op on Unix hosts.
func AttachParentConsole() {}

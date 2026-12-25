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

const unitTemplate = `[Unit]
Description=Duq node
After=network-online.target
Wants=network-online.target

[Service]
User=root
Type=notify
NotifyAccess=main
TimeoutStartSec=infinity
EnvironmentFile=%s
ExecStart=%s
Restart=always

[Install]
WantedBy=multi-user.target
`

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
EnvironmentFile=%s
ExecStart=%s
Restart=always
RestartSec=2

[Install]
WantedBy=default.target
`

// unitText returns the text of the node's unit, which runs executable with envFile, each path written as systemd
// reads it. A percent sign begins a specifier in both and is doubled (systemd.unit(5)). The value of EnvironmentFile=
// is the path whole, never quoted. The command line of ExecStart= is split at white space, so the executable is one
// quoted item, its escapes those of systemd.syntax(7), which strconv.Quote writes.
func unitText(envFile, executable string) []byte {
	return fmt.Appendf(nil, unitTemplate, strings.ReplaceAll(envFile, "%", "%%"), strconv.Quote(strings.ReplaceAll(executable, "%", "%%")))
}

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
	if envFile == "" {
		return errors.New("--env-file is required")
	}
	if !filepath.IsAbs(envFile) {
		return fmt.Errorf("--env-file must be an absolute path: %s", envFile)
	}
	info, err := os.Stat(envFile)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("--env-file is not a regular file: %s", envFile)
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

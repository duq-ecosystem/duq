package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// Install writes the systemd unit duq-node.service into unitDir, running this executable with envFile, and then
// reloads systemd, enables the unit, and restarts it; each systemctl call writes its standard error to stderr.
func Install(ctx context.Context, envFile, unitDir string, stderr io.Writer) error {
	if envFile == "" {
		return errors.New("--env-file is required")
	}
	if !filepath.IsAbs(envFile) {
		return fmt.Errorf("--env-file must be an absolute path: %s", envFile)
	}
	if info, err := os.Stat(envFile); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("--env-file is not a regular file: %s", envFile)
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if err := writeUnit(filepath.Join(unitDir, "duq-node.service"), fmt.Sprintf(unitTemplate, envFile, executable)); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "duq-node"}, {"restart", "duq-node"}} {
		cmd := exec.CommandContext(ctx, "systemctl", args...) //nolint:gosec // G204: systemctl with this program's fixed arguments.
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("systemctl %s: %w", strings.Join(args, " "), err)
		}
	}
	return nil
}

// writeUnit replaces the file at path whole with content, with mode 0644 whatever the umask. On failure it removes
// the temporary file it created.
func writeUnit(path, content string) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	if err := replaceWith(f, path, content); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

func replaceWith(f *os.File, path, content string) error {
	if _, err := f.WriteString(content); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Chmod(0o644); err != nil {
		return errors.Join(err, f.Close())
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

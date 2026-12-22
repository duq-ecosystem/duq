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

// unitText returns the text of the node's unit, which runs executable with envFile, each path written as systemd
// reads it. A percent sign begins a specifier in both and is doubled (systemd.unit(5)). The value of EnvironmentFile=
// is the path whole, never quoted. The command line of ExecStart= is split at white space, so the executable is one
// quoted item, its escapes those of systemd.syntax(7), which strconv.Quote writes.
func unitText(envFile, executable string) []byte {
	return fmt.Appendf(nil, unitTemplate, strings.ReplaceAll(envFile, "%", "%%"), strconv.Quote(strings.ReplaceAll(executable, "%", "%%")))
}

// InstallUnit writes the systemd unit duq-node.service into unitDir, running this executable with envFile, and then
// reloads systemd, enables the unit, and restarts it; each systemctl call writes its standard error to stderr.
func InstallUnit(ctx context.Context, envFile, unitDir string, stderr io.Writer) error {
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
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if err := atomicfile.Write(filepath.Join(unitDir, unit+".service"), unitText(envFile, executable), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", unit}, {"restart", unit}} {
		cmd := exec.CommandContext(ctx, "systemctl", args...) //nolint:gosec // G204: systemctl with this program's fixed arguments.
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("systemctl %s: %w", strings.Join(args, " "), err)
		}
	}
	return nil
}

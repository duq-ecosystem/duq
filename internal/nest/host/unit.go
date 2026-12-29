package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/atomicfile"
	"github.com/duq-ecosystem/duq/internal/programs"
)

const unitTemplate = `[Unit]
Description=Duq nest
After=network-online.target
Wants=network-online.target

[Service]
User=root
Type=notify
NotifyAccess=main
TimeoutStartSec=infinity
EnvironmentFile=%s
ExecStart=%s ` + programs.Nest + `
Restart=always

[Install]
WantedBy=multi-user.target
`

const unit = "duq-nest"

func unitText(envFile, executable string) []byte {
	return fmt.Appendf(nil, unitTemplate, strings.ReplaceAll(envFile, "%", "%%"), strconv.Quote(strings.ReplaceAll(executable, "%", "%%")))
}

// InstallUnit writes duq-nest.service into unitDir, running executable nest with envFile, and enables/restarts it
// when installing into /etc/systemd/system (also retiring any legacy server duq-node.service and duq-node binary).
func InstallUnit(ctx context.Context, envFile, unitDir, executable string, stderr io.Writer) error {
	return InstallUnitWithBrowser(ctx, envFile, unitDir, executable, nil, stderr)
}

// InstallUnitWithBrowser writes duq-nest.service into unitDir and, on a real /etc/systemd/system host, provisions a
// headless browser via transport when none is present before enabling and restarting duq-nest.service.
func InstallUnitWithBrowser(ctx context.Context, envFile, unitDir, executable string, transport http.RoundTripper, stderr io.Writer) error {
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
	if err := atomicfile.Write(filepath.Join(unitDir, unit+".service"), unitText(envFile, executable), 0o644); err != nil {
		return err
	}
	if unitDir != "/etc/systemd/system" {
		return nil
	}
	EnsureBrowser(ctx, transport, stderr)
	retireLegacyServerNode(ctx, filepath.Dir(executable))
	for _, args := range [][]string{{"daemon-reload"}, {"enable", unit}, {"restart", unit}} {
		if err := runSystemctl(ctx, stderr, args...); err != nil {
			return err
		}
	}
	return nil
}

func retireLegacyServerNode(ctx context.Context, installDir string) {
	_ = runSystemctl(ctx, io.Discard, "disable", "--now", "duq-node") //nolint:errcheck // best-effort cleanup of legacy server duq-node
	_ = os.Remove("/etc/systemd/system/duq-node.service")             //nolint:errcheck // best-effort cleanup of legacy server duq-node
	_ = os.Remove(filepath.Join(installDir, "duq-node"))              //nolint:errcheck // best-effort cleanup of legacy server duq-node
}

func runSystemctl(ctx context.Context, stderr io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "systemctl", args...) //nolint:gosec // G204: systemctl with fixed program arguments.
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

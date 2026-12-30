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
	"runtime"
	"strings"
	"time"
)

const (
	chromeDebURL          = "https://dl.google.com/linux/direct/google-chrome-stable_current_amd64.deb"
	browserInstallTimeout = 75 * time.Second
	maxChromeDebBytes     = 250 << 20
)

func hostBrowserCandidates() []string {
	return []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
	}
}

// findHostBrowserPath returns the first installed Chrome or Chromium executable found via lookPath.
func findHostBrowserPath(lookPath func(string) (string, error)) string {
	if lookPath == nil {
		return ""
	}
	for _, name := range hostBrowserCandidates() {
		if path, err := lookPath(name); err == nil && strings.TrimSpace(path) != "" {
			return path
		}
	}
	return ""
}

func hasProgram(lookPath func(string) (string, error), name string) bool {
	if lookPath == nil {
		return false
	}
	path, err := lookPath(name)
	return err == nil && strings.TrimSpace(path) != ""
}

type browserProvisioner struct {
	goos      string
	goarch    string
	lookPath  func(string) (string, error)
	transport http.RoundTripper
	debURL    string
	runApt    func(ctx context.Context, stderr io.Writer, args ...string) error
}

// EnsureBrowser installs a headless Chrome or Chromium package on a Debian/Ubuntu Linux host when none is present.
// Provisioning is bounded in time and non-fatal so non-apt distributions still complete unit installation cleanly.
func EnsureBrowser(ctx context.Context, transport http.RoundTripper, stderr io.Writer) {
	runEnsureBrowser(ctx, browserProvisioner{
		goos:      runtime.GOOS,
		goarch:    runtime.GOARCH,
		lookPath:  exec.LookPath,
		transport: transport,
		debURL:    chromeDebURL,
		runApt:    execDefaultAptGet,
	}, stderr)
}

func execDefaultAptGet(ctx context.Context, stderr io.Writer, args ...string) error {
	return execAptBinary(ctx, "apt-get", stderr, args...)
}

func runEnsureBrowser(ctx context.Context, p browserProvisioner, stderr io.Writer) {
	bCtx, cancel := context.WithTimeout(ctx, browserInstallTimeout)
	defer cancel()
	if err := p.ensure(bCtx, stderr); err != nil && stderr != nil {
		if _, wErr := fmt.Fprintf(stderr, "duq nest: headless browser setup skipped: %v\n", err); wErr != nil {
			return
		}
	}
}

func (p browserProvisioner) ensure(ctx context.Context, stderr io.Writer) error {
	if p.goos != "linux" || findHostBrowserPath(p.lookPath) != "" {
		return nil
	}
	if p.lookPath == nil || p.runApt == nil {
		return errors.New("apt-get runner unavailable")
	}
	if !hasProgram(p.lookPath, "apt-get") {
		return nil
	}
	return p.installWithApt(ctx, stderr)
}

func (p browserProvisioner) installWithApt(ctx context.Context, stderr io.Writer) error {
	if err := p.runApt(ctx, stderr, "update", "-qq"); err != nil {
		return err
	}
	if p.tryChromeDeb(ctx, stderr) {
		return nil
	}
	if err := p.runApt(ctx, stderr, "install", "-y", "-qq", "--no-install-recommends", "chromium", "fonts-noto-color-emoji"); err != nil {
		return err
	}
	if findHostBrowserPath(p.lookPath) == "" {
		return errors.New("no chrome or chromium binary found after package installation")
	}
	return nil
}

func (p browserProvisioner) tryChromeDeb(ctx context.Context, stderr io.Writer) bool {
	if p.goarch != "amd64" || p.transport == nil || p.debURL == "" {
		return false
	}
	if err := p.installChromeDeb(ctx, stderr); err != nil {
		return false
	}
	return findHostBrowserPath(p.lookPath) != ""
}

func (p browserProvisioner) installChromeDeb(ctx context.Context, stderr io.Writer) (err error) {
	dir, err := os.MkdirTemp("", "duq-chrome-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // G302: unprivileged _apt user must traverse temp dir to read local .deb
		return err
	}
	debPath := filepath.Join(dir, "google-chrome-stable.deb")
	if err := downloadDebFile(ctx, p.transport, p.debURL, debPath); err != nil {
		return err
	}
	return p.runApt(ctx, stderr, "install", "-y", "-qq", "--no-install-recommends", "fonts-noto-color-emoji", debPath)
}

func downloadDebFile(ctx context.Context, transport http.RoundTripper, url, dst string) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if cErr := resp.Body.Close(); cErr != nil && err == nil {
			err = cErr
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download chrome deb: status %d", resp.StatusCode)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644) //nolint:gosec // G302/G304: _apt user reads local .deb from dedicated temp dir
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	written, err := io.Copy(f, io.LimitReader(resp.Body, maxChromeDebBytes))
	if err != nil {
		return err
	}
	if written == 0 {
		return errors.New("download chrome deb: empty payload")
	}
	return nil
}

func execAptBinary(ctx context.Context, binary string, stderr io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, binary, args...) //nolint:gosec // G204: apt-get called with fixed arguments during root systemd unit setup
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"DEBIAN_FRONTEND=noninteractive",
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("apt-get %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

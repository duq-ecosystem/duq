package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/release"
	"github.com/duq-ecosystem/duq/pkg/node"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

func (p program) runFlags(ctx context.Context, executable string, args []string) error {
	flags := flag.NewFlagSet("duq-node", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFile := flags.String(programs.EnvFileFlag, "", "optional path to the node's .env file")
	supervise := flags.Bool(programs.SuperviseFlag, false, "supervise child node process for Windows Task Scheduler")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	if *supervise {
		if *envFile == "" {
			return errors.New("--env-file is required with --supervise")
		}
		if p.open.supervise == nil {
			return errors.New("supervise is not configured")
		}
		return p.open.supervise(ctx, executable, *envFile)
	}
	lookup, err := envWithOptionalFile(p.env, *envFile)
	if err != nil {
		return err
	}
	return p.nodeWithEnv(ctx, executable, lookup)
}

func (p program) runInstall(ctx context.Context, executable string, args []string) error {
	flags := flag.NewFlagSet(programs.Install, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFile := flags.String(programs.EnvFileFlag, "", "absolute path of the environment file the service reads")
	user := flags.Bool(programs.UserFlag, false, "install a systemd --user unit instead of a system unit")
	unitDir := flags.String("unit-dir", "", "directory the unit file is written to")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	p.setupBrowserBridgeOnInstall(executable)
	dir := *unitDir
	if *user {
		if dir == "" {
			dir = host.DefaultUserUnitDir(p.env)
		}
		if p.open.installUserUnit != nil {
			return p.open.installUserUnit(ctx, *envFile, dir, executable, p.err)
		}
		return host.InstallUserUnit(ctx, *envFile, dir, executable, p.err)
	}
	if dir == "" {
		dir = "/etc/systemd/system"
	}
	if p.open.installUnit != nil {
		return p.open.installUnit(ctx, *envFile, dir, executable, p.err)
	}
	return host.InstallUnit(ctx, *envFile, dir, executable, p.err)
}

func (p program) runUninstall(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet(programs.Uninstall, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFile := flags.String(programs.EnvFileFlag, "", "optional environment file to remove")
	user := flags.Bool(programs.UserFlag, false, "uninstall the systemd --user unit")
	unitDir := flags.String("unit-dir", "", "directory the unit file lives in")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	dir := *unitDir
	if dir == "" {
		if *user {
			dir = host.DefaultUserUnitDir(p.env)
		} else {
			dir = "/etc/systemd/system"
		}
	}
	if p.open.uninstallUnit != nil {
		return p.open.uninstallUnit(ctx, *user, dir, *envFile, p.err)
	}
	return host.UninstallUnit(ctx, *user, dir, *envFile, p.err)
}

func (p program) runUpgrade(ctx context.Context, executable string, args []string) error {
	flags := flag.NewFlagSet(programs.Upgrade, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFile := flags.String(programs.EnvFileFlag, "", "optional path to the node's .env file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	lookup, err := envWithOptionalFile(p.env, *envFile)
	if err != nil {
		return err
	}
	var cfg config
	if err := environment.Parse(lookup, &cfg); err != nil {
		return err
	}
	self, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	conn, err := p.open.dial(cfg.CoreAddr, cfg.TLSPin)
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *config) *string { return &c.CoreAddr }), err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	dlCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	data, ver, err := node.DownloadAndVerifyTarget(dlCtx, conn, cfg.Name, cfg.Key, release.Key(), runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	if err := host.ReplaceExecutable(self)(data); err != nil {
		return err
	}
	_, err = fmt.Fprintf(p.out, "upgraded to %s\n", ver)
	return err
}

func (p program) setupBrowserBridgeOnInstall(executable string) {
	if p.open.installBrowserBridge == nil {
		return
	}
	target := executable
	if resolved, err := filepath.EvalSymlinks(executable); err == nil && resolved != "" {
		target = resolved
	}
	if err := p.open.installBrowserBridge(target, p.env); err != nil && p.err != nil {
		programs.TellError(p.err, "duq-node: browser-bridge", err)
	}
}

func (p program) runBrowserBridge(ctx context.Context) error {
	in := p.in
	if in == nil {
		in = strings.NewReader("")
	}
	if p.open.serveBrowserBridge != nil {
		return p.open.serveBrowserBridge(ctx, p.env, in, p.out)
	}
	return local.ServeBrowserBridge(ctx, p.env, in, p.out)
}

func envWithOptionalFile(base func(string) (string, bool), path string) (func(string) (string, bool), error) {
	if path == "" {
		return base, nil
	}
	fileMap, err := readEnvFile(path)
	if err != nil {
		return nil, err
	}
	return func(k string) (string, bool) {
		if v, ok := fileMap[k]; ok {
			return v, true
		}
		return base(k)
	}, nil
}

func readEnvFile(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // user-specified --env-file path.
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	text := strings.TrimPrefix(string(raw), "\ufeff")
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return out, nil
}

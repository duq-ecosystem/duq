package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/nest"
	nestdaemon "github.com/duq-ecosystem/duq/internal/nest/daemon"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/provision"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
)

type nestConfig struct {
	Addr         string `env:"DUQ_NEST_ADDR,required,notEmpty"`
	Key          string `env:"DUQ_NEST_KEY,required,notEmpty"`
	NotifySocket string `env:"NOTIFY_SOCKET"`
}

func (p program) nest(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == programs.Install {
		return p.nestInstall(ctx, args[1:])
	}
	flags := flag.NewFlagSet("", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	keyFlag := flags.Bool(programs.KeyFlag, false, "read DUQ_NEST_KEY from stdin and store its hash")
	tlsPin := flags.Bool(programs.TLSPinFlag, false, "print the SHA-256 SPKI pin of DUQ_NODES_PORT")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	if *keyFlag || *tlsPin {
		if !*keyFlag {
			return fmt.Errorf("--%s requires --%s", programs.TLSPinFlag, programs.KeyFlag)
		}
		return p.keepNestKey(ctx, *tlsPin)
	}
	return p.runNest(ctx)
}

func (p program) keepNestKey(ctx context.Context, tlsPin bool) error {
	line, err := p.line()
	if err != nil {
		return err
	}
	key, err := nest.ParseKey(line)
	if err != nil {
		return err
	}
	return p.withStore(ctx, func(db database) error {
		if err := provision.NestKey(ctx, db.secrets, key); err != nil {
			return err
		}
		if !tlsPin {
			return nil
		}
		_, pin, err := tunneltls.EnsureCert(ctx, db.secrets)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(p.out, pin)
		return err
	})
}

func (p program) nestInstall(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFile := flags.String(programs.EnvFileFlag, "", "path to .env file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	exe, err := p.open.executable()
	if err != nil {
		return err
	}
	return p.open.installNestUnit(ctx, *envFile, exe, p.err)
}

func (p program) runNest(ctx context.Context) (err error) {
	setTracePropagator()
	var cfg nestConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	key, err := nest.ParseKey(cfg.Key)
	if err != nil {
		return err
	}
	dir, err := p.installDir()
	if err != nil {
		return err
	}
	conn, err := p.dialService(cfg.Addr)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	var execCmd func(context.Context, nest.ExecRequest) (nest.ExecResult, error)
	if p.open.nestExec != nil {
		execCmd = p.open.nestExec(dir, p.environ)
	}
	browser, screen, closeUI := p.openNestUI(dir)
	defer func() { err = errors.Join(err, closeUI()) }()
	var files nestdaemon.FileStore
	if p.open.nestFiles != nil {
		files = p.open.nestFiles()
	}
	var dirLister nestdaemon.DirLister
	if p.open.nestDirLister != nil {
		dirLister = p.open.nestDirLister()
	}
	return nestdaemon.Run(ctx, conn, nestdaemon.Config{
		Revision:     p.revision,
		Log:          slog.New(telemetry.WrapSlogHandler(slog.NewJSONHandler(p.err, nil))),
		SwitchEngine: p.open.nestSwitch(dir),
		ExecCommand:  execCmd,
		TellReady:    p.open.nestReady(cfg.NotifySocket),
		Browser:      browser,
		Screen:       screen,
		Files:        files,
		DirLister:    dirLister,
	}, key)
}

func (p program) openNestUI(dir string) (nest.Browser, nest.Screen, func() error) {
	var browser nest.Browser
	var closeBrowser func() error
	if p.open.nestBrowser != nil {
		browser, closeBrowser = p.open.nestBrowser(dir)
	}
	var screen nest.Screen
	var closeScreen func() error
	if p.open.nestScreen != nil {
		screen, closeScreen = p.open.nestScreen(dir, p.environ)
	}
	return browser, screen, func() error {
		var bErr, sErr error
		if closeBrowser != nil {
			bErr = closeBrowser()
		}
		if closeScreen != nil {
			sErr = closeScreen()
		}
		return errors.Join(bErr, sErr)
	}
}

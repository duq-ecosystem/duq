package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/node/host"
	nodevoice "github.com/duq-ecosystem/duq/internal/node/voice"
	"github.com/duq-ecosystem/duq/internal/release"
	"github.com/duq-ecosystem/duq/pkg/node"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

type config struct {
	ID              string    `env:"DUQ_NODE_ID"`
	Name            node.Name `env:"DUQ_NODE_NAME,required,notEmpty"`
	Title           string    `env:"DUQ_NODE_TITLE"`
	CoreAddr        string    `env:"DUQ_NODE_CORE_ADDR,required,notEmpty"`
	Key             node.Key  `env:"DUQ_NODE_KEY,required,notEmpty"`
	ClientOrigin    string    `env:"DUQ_CLIENT_ORIGIN"`
	HUD             string    `env:"DUQ_NODE_HUD"`
	TLSPin          string    `env:"DUQ_NODE_TLS_PIN"`
	NotifySocket    string    `env:"NOTIFY_SOCKET"`
	WakeDir         string    `env:"DUQ_NODE_WAKE_DIR"`
	WakeThreshold   float32   `env:"DUQ_NODE_WAKE_THRESHOLD"`
	OnnxLib         string    `env:"DUQ_NODE_ONNX_LIB"`
	BrowserMode     string    `env:"DUQ_NODE_BROWSER_MODE"`
	BrowserProfile  string    `env:"DUQ_NODE_BROWSER_PROFILE"`
	BrowserCDP      string    `env:"DUQ_NODE_BROWSER_CDP"`
	BrowserHeadless string    `env:"DUQ_NODE_BROWSER_HEADLESS"`
}

func startNodeHud(ctx context.Context, cfg config, env func(string) (string, bool), open outside, vc *node.VoiceController) (*host.HudServer, func(node.HudSnapshot)) {
	if strings.EqualFold(strings.TrimSpace(cfg.HUD), "off") || open.startHud == nil {
		return nil, nil
	}
	actions := host.HudActions{
		OnPushToTalk:  vc.TriggerListen,
		OnStopListen:  vc.StopListen,
		OnToggleMute:  vc.ToggleMute,
		OnAcceptCall:  vc.AcceptCall,
		OnDeclineCall: vc.DeclineCall,
	}
	srv, url, err := open.startHud(ctx, host.HudConfig{
		NodeID:         strings.TrimSpace(cfg.ID),
		NodeName:       cfg.Name.String(),
		NodeTitle:      strings.TrimSpace(cfg.Title),
		NodeKey:        cfg.Key.Text(),
		ClientOrigin:   strings.TrimSpace(cfg.ClientOrigin),
		Transport:      open.transport,
		Actions:        actions,
		ActNoticeHold:  host.DefaultActNoticeHold,
		ActSessionHold: host.DefaultActSessionHold,
	})
	if err != nil {
		return nil, nil
	}
	if open.openDesktop != nil {
		if desk := open.openDesktop(env, url, srv.ApplyAction); desk != nil {
			srv.AttachDesktop(desk)
		}
	}
	return srv, func(snap node.HudSnapshot) {
		connected := snap.Connected
		srv.Publish(host.HudUpdate{
			Connected:  &connected,
			Phase:      string(snap.Phase),
			Level:      snap.MicLevel,
			Muted:      snap.Muted,
			CallActive: snap.CallActive,
			UserText:   snap.UserText,
			AgentText:  snap.AssistantText,
			StatusText: snap.StatusText,
		})
	}
}

// node reads the configuration from the environment and runs the node over its tunnel to the core until ctx ends,
// logging to the standard output. The installation it switches is the directory of executable, its links resolved.
func (p program) node(ctx context.Context, executable string) (err error) {
	return p.nodeWithEnv(ctx, executable, p.env)
}

func (p program) nodeWithEnv(ctx context.Context, executable string, env func(string) (string, bool)) (err error) {
	var cfg config
	if err := environment.Parse(env, &cfg); err != nil {
		return err
	}
	headlessVal, hasHeadless, err := parseOptionalHeadless(cfg.BrowserHeadless)
	if err != nil {
		return err
	}
	var headless *bool
	if hasHeadless {
		headless = &headlessVal
	}
	self, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	host.CleanOldExecutable(self)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	log := slog.New(traceSlogHandler{next: slog.NewJSONHandler(p.out, nil)})
	setupNodeBrowserBridge(self, env, p.open, log)
	voiceCfg, closeVoice, err := openNodeVoice(ctx, runtime.GOOS, runtime.GOARCH, cfg, env, p.open, log)
	if err != nil {
		return err
	}
	if closeVoice != nil {
		defer func() { err = errors.Join(err, closeVoice()) }()
	}
	vc := node.NewVoiceController()
	hudSrv, onHud := startNodeHud(ctx, cfg, env, p.open, vc)
	if hudSrv != nil {
		defer func() { err = errors.Join(err, hudSrv.Close()) }()
	}
	browser, screen, closeUI := openNodeUI(self, cfg, headless, env, p.open, hudSrv)
	defer func() { err = errors.Join(err, closeUI()) }()
	conn, err := p.open.dial(cfg.CoreAddr, cfg.TLSPin)
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *config) *string { return &c.CoreAddr }), err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	return node.Run(ctx, conn, node.Node{
		Name: cfg.Name, Title: strings.TrimSpace(cfg.Title), Revision: p.revision,
		OS: runtime.GOOS, Arch: runtime.GOARCH,
		Log:               log,
		TellReady:         host.Readiness(cfg.NotifySocket).Ready,
		ReplaceExecutable: host.ReplaceExecutable(self), ReleaseKey: release.Key(), Voice: voiceCfg,
		VoiceControl: vc, OnHud: onHud, Files: hostFileStore{}, Direct: hostDirectTransfer{}, Actions: hostActionRunner{},
		Browser: browser, Screen: screen,
	}, cfg.Key)
}

func openNodeVoice(
	ctx context.Context,
	goos, goarch string,
	cfg config,
	env func(string) (string, bool),
	open outside,
	log *slog.Logger,
) (*node.Voice, func() error, error) {
	opener := open.openVoice
	if opener == nil {
		opener = nodevoice.Open
	}
	wakeDir := strings.TrimSpace(cfg.WakeDir)
	if strings.EqualFold(wakeDir, "off") {
		return nil, nil, nil
	}
	if wakeDir != "" {
		return opener(ctx, nodevoice.Config{
			WakeDir:       wakeDir,
			WakeThreshold: cfg.WakeThreshold,
			OnnxLib:       cfg.OnnxLib,
		})
	}
	if goos != "windows" || goarch != "amd64" || open.transport == nil {
		return nil, nil, nil
	}
	bootstrap := open.bootstrapWindowsVoice
	if bootstrap == nil {
		bootstrap = nodevoice.EnsureWindowsVoiceAssets
	}
	vcfg, err := bootstrap(ctx, nodevoice.BootstrapOptions{
		Env:           env,
		ClientOrigin:  strings.TrimSpace(cfg.ClientOrigin),
		CoreAddr:      strings.TrimSpace(cfg.CoreAddr),
		NodeID:        strings.TrimSpace(cfg.ID),
		NodeName:      cfg.Name.String(),
		NodeKey:       cfg.Key.Text(),
		WakeThreshold: cfg.WakeThreshold,
		Transport:     open.transport,
	})
	if err != nil {
		if log != nil {
			log.Warn("windows voice auto-bootstrap skipped", "error", err)
		}
		return nil, nil, nil
	}
	v, closeVoice, err := opener(ctx, vcfg)
	if err != nil {
		if log != nil {
			log.Warn("windows voice auto-bootstrap skipped", "error", err)
		}
		return nil, nil, nil
	}
	return v, closeVoice, nil
}

func parseOptionalHeadless(raw string) (val, ok bool, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false, false, nil
	}
	parsed, err := strconv.ParseBool(trimmed)
	if err != nil {
		return false, false, fmt.Errorf("%s: invalid boolean %q", environment.Name(func(c *config) *string { return &c.BrowserHeadless }), raw)
	}
	return parsed, true, nil
}

func setupNodeBrowserBridge(self string, env func(string) (string, bool), open outside, log *slog.Logger) {
	if open.installBrowserBridge == nil {
		return
	}
	if err := open.installBrowserBridge(self, env); err != nil && log != nil {
		log.Warn("browser extension setup skipped", "error", err)
	}
}

func openNodeUI(
	self string,
	cfg config,
	headless *bool,
	env func(string) (string, bool),
	open outside,
	hudSrv *host.HudServer,
) (node.BrowserRunner, node.ScreenRunner, func() error) {
	var browser node.BrowserRunner
	var closeBrowser func() error
	if open.openBrowser != nil {
		browser, closeBrowser = open.openBrowser(local.BrowserConfig{
			Mode:        cfg.BrowserMode,
			ProfileDir:  cfg.BrowserProfile,
			CDPEndpoint: cfg.BrowserCDP,
			Headless:    headless,
			Executable:  self,
			Env:         env,
			Hud:         hudSrv,
		})
	}
	var screen node.ScreenRunner
	var closeScreen func() error
	if open.openScreen != nil {
		screen, closeScreen = open.openScreen(filepath.Join(filepath.Dir(self), "desktop-state"), env, hudSrv)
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

type hostFileStore struct{}

func (hostFileStore) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	return host.LocalFiles{}.OpenRead(path)
}

func (hostFileStore) StatPartial(path string) (int64, bool, error) {
	return host.LocalFiles{}.StatPartial(path)
}

func (hostFileStore) OpenWrite(path string, mode uint32, overwrite bool, offset int64) (node.AtomicWriter, error) {
	return host.LocalFiles{}.OpenWrite(path, mode, overwrite, offset)
}

type hostActionRunner struct{}

func (hostActionRunner) ListDir(_ context.Context, path string, recursive bool, maxEntries int32) (node.ListDirResult, error) {
	res, err := host.LocalActions{}.ListDir(path, recursive, maxEntries)
	if err != nil {
		return node.ListDirResult{}, err
	}
	entries := make([]node.DirEntry, 0, len(res.Entries))
	for _, e := range res.Entries {
		entries = append(entries, node.DirEntry{
			Path:        e.Path,
			Name:        e.Name,
			IsDir:       e.IsDir,
			Size:        e.Size,
			ModTimeUnix: e.ModTimeUnix,
		})
	}
	return node.ListDirResult{RootPath: res.RootPath, Entries: entries, Truncated: res.Truncated}, nil
}

func (hostActionRunner) ExecCommand(ctx context.Context, command, workdir string, timeoutSeconds int32) (node.ExecResult, error) {
	res, err := host.LocalActions{}.ExecCommand(ctx, command, workdir, timeoutSeconds)
	if err != nil {
		return node.ExecResult{}, err
	}
	return node.ExecResult{
		ExitCode:  res.ExitCode,
		Stdout:    res.Stdout,
		Stderr:    res.Stderr,
		Truncated: res.Truncated,
	}, nil
}

// traceSlogHandler adds trace_id and span_id when emitting a log record under a valid OpenTelemetry span context.
type traceSlogHandler struct {
	next slog.Handler
}

func (h traceSlogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h traceSlogHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r = r.Clone()
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.next.Handle(ctx, r)
}

func (h traceSlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceSlogHandler{next: h.next.WithAttrs(attrs)}
}

func (h traceSlogHandler) WithGroup(name string) slog.Handler {
	return traceSlogHandler{next: h.next.WithGroup(name)}
}

package local

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/browser"

	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/ui"
)

const (
	defaultLinuxChromeDir = "google-chrome"
	chromeVendorDir       = "Google"
	chromeAppDir          = "Chrome"
	chromeUserDataDir     = "User Data"
	browserPresenceLabel  = "Duq"
	browserPresenceColor  = "#FACC15"
)

type browserBackend struct {
	tabs        func(ctx context.Context) ([]browser.Tab, error)
	openTab     func(ctx context.Context, rawURL string) (browser.Tab, error)
	activateTab func(ctx context.Context, tabID string) error
	closeTab    func(ctx context.Context, tabID string) error
	endSession  func(ctx context.Context)
	snapshot    func(ctx context.Context, opts browser.SnapshotOptions) (cua.Snapshot, error)
	act         func(ctx context.Context, tabID, snapshotID string, steps []browser.Action, vision bool, hooks browser.Hooks) (browser.ActResult, error)
	close       func() error
}

// BrowserConfig configures a local Browser runner for extension-bridged, attached, or managed Chromium sessions.
type BrowserConfig struct {
	Mode        string
	ProfileDir  string
	CDPEndpoint string
	Headless    *bool
	Executable  string
	Env         func(string) (string, bool)
	Hud         *host.HudServer
}

type extensionBridgeHandle struct {
	raw   *browser.ExtensionBridge
	close func() error
}

// Browser implements node.BrowserRunner backed by cua/browser with lazy startup and snapshot ref caching.
type Browser struct {
	cfg        BrowserConfig
	open       func(browser.Config) *browserBackend
	openBridge func(browser.ExtensionBridgeConfig) (*extensionBridgeHandle, error)
	cache      *snapshotCache
	bridge     *extensionBridgeHandle

	mu      sync.Mutex
	closed  bool
	backend *browserBackend
}

// NewBrowser returns a Browser runner that lazily initializes cua/browser according to cfg.
func NewBrowser(cfg BrowserConfig) *Browser {
	return newBrowserWithDeps(
		cfg,
		func(bcfg browser.Config) *browserBackend {
			return newEngineBackend(browser.New(bcfg))
		},
		func(ecfg browser.ExtensionBridgeConfig) (*extensionBridgeHandle, error) {
			br, err := browser.NewExtensionBridge(ecfg)
			if err != nil {
				return nil, err
			}
			return &extensionBridgeHandle{
				raw:   br,
				close: br.Close,
			}, nil
		},
	)
}

func newBrowserWithDeps(
	cfg BrowserConfig,
	open func(browser.Config) *browserBackend,
	openBridge func(browser.ExtensionBridgeConfig) (*extensionBridgeHandle, error),
) *Browser {
	b := &Browser{
		cfg:        cfg,
		open:       open,
		openBridge: openBridge,
		cache:      newSnapshotCache(),
	}
	b.initLiveExtensionBridge()
	return b
}

func (b *Browser) initLiveExtensionBridge() {
	exe := strings.TrimSpace(b.cfg.Executable)
	if exe == "" || b.openBridge == nil || resolveEffectiveHeadless(b.cfg, runtime.GOOS) {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(b.cfg.Mode))
	if (mode != "" && mode != string(browser.ModeAuto)) || strings.TrimSpace(b.cfg.CDPEndpoint) != "" {
		return
	}
	configDir, _, _ := resolveBrowserHostDirs(runtime.GOOS, b.cfg.Env, hostUserConfigDirFallback(b.cfg.Env))
	if configDir == "" {
		return
	}
	nodeDir := filepath.Join(configDir, browserNodeSubdir)
	br, err := b.openBridge(browser.ExtensionBridgeConfig{
		StateDir:   nodeDir,
		GroupTitle: browserPresenceLabel,
		GroupColor: browserPresenceColor,
	})
	if err != nil || br == nil {
		return
	}
	b.bridge = br
}

func newEngineBackend(eng *browser.Engine) *browserBackend {
	return &browserBackend{
		tabs:        eng.Tabs,
		openTab:     eng.OpenTab,
		activateTab: eng.ActivateTab,
		closeTab:    eng.CloseTab,
		endSession:  eng.EndSession,
		snapshot:    eng.Snapshot,
		act:         eng.Act,
		close:       eng.Close,
	}
}

func newBrowserWithOpen(cfg BrowserConfig, open func(browser.Config) *browserBackend) *Browser {
	return newBrowserWithDeps(cfg, open, nil)
}

// BrowserTabs lists, opens, activates, or closes browser tabs, or ends the active browser UI session.
func (b *Browser) BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	if req.EndSession {
		b.mu.Lock()
		backend := b.backend
		b.mu.Unlock()
		if backend != nil && backend.endSession != nil {
			backend.endSession(ctx)
		}
		if b.cfg.Hud != nil {
			b.cfg.Hud.EndActSession(ctx, host.ActDomainBrowser)
		}
		return nil, nil
	}
	backend, err := b.ensureBackend()
	if err != nil {
		return nil, err
	}
	end := b.beginTabsHud(ctx, req)
	defer end()
	res, err := executeTabsOp(ctx, backend, req)
	if err != nil {
		return nil, mapBrowserErr(err)
	}
	b.finishTabsHud(ctx, req, res)
	return res, nil
}

// BrowserSnapshot captures the accessibility tree and optional Set-of-Marks JPEG screenshot of a browser tab.
func (b *Browser) BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	backend, err := b.ensureBackend()
	if err != nil {
		return ui.Snapshot{}, err
	}
	snap, err := backend.snapshot(ctx, browser.SnapshotOptions{
		TabID:   req.TabID,
		Vision:  req.Vision,
		Marks:   req.Marks,
		MaxEdge: req.MaxEdge,
	})
	if err != nil {
		return ui.Snapshot{}, mapBrowserErr(err)
	}
	if b.cfg.Hud != nil {
		b.cfg.Hud.RefreshActSession(ctx, host.ActDomainBrowser, "Inspect page snapshot")
	}
	b.cache.record(snap)
	return toUISnapshot(snap), nil
}

// BrowserAct runs a batch of browser UI actions locally and returns the refreshed post-action snapshot.
func (b *Browser) BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	backend, err := b.ensureBackend()
	if err != nil {
		return ui.ActResult{}, err
	}
	steps, err := toBrowserSteps(req.Steps, req.SnapshotID, b.cache)
	if err != nil {
		return ui.ActResult{}, err
	}
	hooks, noteInterrupt, end := b.buildBrowserHooks(ctx, steps)
	defer end()
	res, actErr := backend.act(ctx, req.TabID, req.SnapshotID, steps, req.Vision, hooks)
	if res.Interrupted && res.InterruptReason != "" {
		noteInterrupt(res.InterruptReason)
	}
	return toUIBrowserActResult(res, b.cache), mapBrowserErr(actErr)
}

func (b *Browser) beginTabsHud(ctx context.Context, req ui.TabsRequest) func() {
	if b.cfg.Hud == nil || req.Op != ui.TabsOpen {
		return func() {}
	}
	target := strings.TrimSpace(req.URL)
	if target == "" {
		target = "about:blank"
	}
	h := b.cfg.Hud.BeginActHandle(ctx, host.ActDomainBrowser)
	h.Step("Open tab "+target, nil)
	return h.End
}

func (b *Browser) finishTabsHud(ctx context.Context, req ui.TabsRequest, _ []ui.Tab) {
	if b.cfg.Hud == nil {
		return
	}
	switch req.Op {
	case "", ui.TabsList:
		b.cfg.Hud.TouchActSession(ctx, host.ActDomainBrowser, "Inspect browser tabs")
	case ui.TabsActivate:
		b.cfg.Hud.TouchActSession(ctx, host.ActDomainBrowser, "Activate tab "+strings.TrimSpace(req.TabID))
	case ui.TabsClose:
		b.cfg.Hud.EndActSession(ctx, host.ActDomainBrowser)
	case ui.TabsOpen:
	}
}

func (b *Browser) buildBrowserHooks(ctx context.Context, steps []browser.Action) (browser.Hooks, func(string), func()) {
	if b.cfg.Hud == nil {
		return browser.Hooks{}, func(string) {}, func() {}
	}
	h := b.cfg.Hud.BeginActHandle(ctx, host.ActDomainBrowser)
	total := len(steps)
	hooks := browser.Hooks{
		OnStep: func(idx int, act browser.Action, bounds *cua.Rect) {
			label := fmt.Sprintf("Step %d/%d: %s", idx+1, total, formatBrowserStepLabel(act))
			h.Step(label, toHudRect(bounds))
		},
		ShouldInterrupt: h.ShouldInterrupt,
	}
	return hooks, h.NoteInterrupt, h.End
}

func formatBrowserStepLabel(act browser.Action) string {
	if act.Kind == browser.ActionKind(ui.ActionNavigate) {
		if target := strings.TrimSpace(act.Text); target != "" {
			return "navigate " + target
		}
		return "navigate"
	}
	if act.Kind == browser.ActionKind(ui.ActionEvalJS) {
		return "eval_js"
	}
	return formatStepLabel(cua.Action{
		Kind:      cua.ActionKind(act.Kind),
		Ref:       act.Ref,
		X:         act.X,
		Y:         act.Y,
		ToX:       act.ToX,
		ToY:       act.ToY,
		Text:      act.Text,
		Key:       act.Key,
		TimeoutMs: act.TimeoutMs,
	})
}

// Close shuts down the underlying browser engine and rejects subsequent operations.
func (b *Browser) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	backend := b.backend
	b.backend = nil
	bridge := b.bridge
	b.bridge = nil
	b.mu.Unlock()

	var closeErr error
	if backend != nil && backend.close != nil {
		closeErr = backend.close()
	}
	if bridge != nil && bridge.close != nil {
		closeErr = errors.Join(closeErr, bridge.close())
	}
	return closeErr
}

func (b *Browser) ensureBackend() (*browserBackend, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return nil, errors.New("browser is closed")
	}
	if b.backend != nil {
		return b.backend, nil
	}

	bcfg, err := resolveBrowserConfig(b.cfg, runtime.GOOS, hostUserConfigDirFallback(b.cfg.Env))
	if err != nil {
		return nil, err
	}
	if b.bridge != nil {
		bcfg.ExtensionBridge = b.bridge.raw
	}
	if b.open == nil {
		return nil, fmt.Errorf("%w: browser opener is nil", ui.ErrUnavailable)
	}
	backend := b.open(bcfg)
	if backend == nil {
		return nil, fmt.Errorf("%w: browser backend is nil", ui.ErrUnavailable)
	}
	b.backend = backend
	return backend, nil
}

func resolveEffectiveHeadless(cfg BrowserConfig, goos string) bool {
	if cfg.Headless != nil {
		return *cfg.Headless
	}
	return defaultManagedHeadless(goos, cfg.Env)
}

func resolveBrowserConfig(cfg BrowserConfig, goos string, userConfigDir func() (string, error)) (browser.Config, error) {
	headless := resolveEffectiveHeadless(cfg, goos)
	mode, err := resolveBrowserMode(cfg.Mode, cfg.CDPEndpoint, headless)
	if err != nil {
		return browser.Config{}, err
	}
	switch mode {
	case browser.ModeAttach:
		return resolveAttachConfig(cfg, goos, userConfigDir)
	case browser.ModeAuto:
		return resolveAutoConfig(cfg, goos, headless, userConfigDir), nil
	case browser.ModeManaged:
		return resolveManagedConfig(cfg, goos, headless, userConfigDir), nil
	default:
		return resolveManagedConfig(cfg, goos, headless, userConfigDir), nil
	}
}

func resolveBrowserMode(rawMode, cdpEndpoint string, headless bool) (browser.Mode, error) {
	switch strings.ToLower(strings.TrimSpace(rawMode)) {
	case "auto":
		return browser.ModeAuto, nil
	case "attach":
		return browser.ModeAttach, nil
	case "managed":
		return browser.ModeManaged, nil
	case "":
		if strings.TrimSpace(cdpEndpoint) != "" {
			return browser.ModeAttach, nil
		}
		if !headless {
			return browser.ModeAuto, nil
		}
		return browser.ModeManaged, nil
	default:
		return "", fmt.Errorf("%w: unsupported browser mode %q", ui.ErrUnavailable, rawMode)
	}
}

func resolveAutoConfig(cfg BrowserConfig, goos string, headless bool, userConfigDir func() (string, error)) browser.Config {
	configDir, _, _ := resolveBrowserHostDirs(goos, cfg.Env, userConfigDir)
	var nodeDir string
	if configDir != "" {
		nodeDir = filepath.Join(configDir, browserNodeSubdir)
	}
	managedProfile := strings.TrimSpace(cfg.ProfileDir)
	if managedProfile == "" && nodeDir != "" {
		managedProfile = filepath.Join(nodeDir, "browser-profile")
	}
	attachProfile := strings.TrimSpace(cfg.ProfileDir)
	if attachProfile == "" {
		attachProfile = defaultAttachProfileDir(goos, cfg.Env, userConfigDir)
	}
	bcfg := browser.Config{
		Mode:              browser.ModeAuto,
		UserDataDir:       managedProfile,
		AttachUserDataDir: attachProfile,
		BridgeStateDir:    nodeDir,
		CDPEndpoint:       strings.TrimSpace(cfg.CDPEndpoint),
		Headless:          headless,
	}
	if !headless {
		bcfg.PresenceLabel = browserPresenceLabel
		bcfg.PresenceColor = browserPresenceColor
	}
	return bcfg
}

func resolveAttachConfig(cfg BrowserConfig, goos string, userConfigDir func() (string, error)) (browser.Config, error) {
	endpoint := strings.TrimSpace(cfg.CDPEndpoint)
	profileDir := strings.TrimSpace(cfg.ProfileDir)
	if endpoint == "" {
		if profileDir == "" {
			profileDir = defaultAttachProfileDir(goos, cfg.Env, userConfigDir)
		}
		if _, err := browser.ReadDevToolsEndpoint(profileDir); err != nil {
			return browser.Config{}, fmt.Errorf("%w: %w", ui.ErrUnavailable, err)
		}
	}
	return browser.Config{
		Mode:          browser.ModeAttach,
		UserDataDir:   profileDir,
		CDPEndpoint:   endpoint,
		PresenceLabel: browserPresenceLabel,
		PresenceColor: browserPresenceColor,
	}, nil
}

func resolveManagedConfig(cfg BrowserConfig, goos string, headless bool, userConfigDir func() (string, error)) browser.Config {
	profileDir := strings.TrimSpace(cfg.ProfileDir)
	if profileDir == "" {
		if configDir, _, _ := resolveBrowserHostDirs(goos, cfg.Env, userConfigDir); configDir != "" {
			profileDir = filepath.Join(configDir, browserNodeSubdir, "browser-profile")
		}
	}
	bcfg := browser.Config{
		Mode:        browser.ModeManaged,
		UserDataDir: profileDir,
		Headless:    headless,
	}
	if !headless {
		bcfg.PresenceLabel = browserPresenceLabel
		bcfg.PresenceColor = browserPresenceColor
	}
	return bcfg
}

func lookupEnvTrimmed(env func(string) (string, bool), key string) string {
	if env == nil {
		return ""
	}
	v, ok := env(key)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func resolveUserConfigDir(userConfigDir func() (string, error)) string {
	if userConfigDir == nil {
		return ""
	}
	d, err := userConfigDir()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(d)
}

func defaultAttachProfileDir(goos string, env func(string) (string, bool), userConfigDir func() (string, error)) string {
	dir := resolveUserConfigDir(userConfigDir)
	switch goos {
	case "windows":
		if localAppData := lookupEnvTrimmed(env, "LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, chromeVendorDir, chromeAppDir, chromeUserDataDir)
		}
		if dir != "" {
			return filepath.Join(dir, chromeVendorDir, chromeAppDir, chromeUserDataDir)
		}
		return ""
	case "darwin":
		if home := lookupEnvTrimmed(env, "HOME"); home != "" {
			return filepath.Join(home, "Library", "Application Support", chromeVendorDir, chromeAppDir)
		}
		if dir != "" {
			return filepath.Join(dir, chromeVendorDir, chromeAppDir)
		}
		return ""
	default:
		if xdg := lookupEnvTrimmed(env, "XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, defaultLinuxChromeDir)
		}
		if home := lookupEnvTrimmed(env, "HOME"); home != "" {
			return filepath.Join(home, ".config", defaultLinuxChromeDir)
		}
		if dir != "" {
			return filepath.Join(dir, defaultLinuxChromeDir)
		}
		return ""
	}
}

func defaultManagedHeadless(goos string, env func(string) (string, bool)) bool {
	if goos == "windows" || goos == "darwin" {
		return false
	}
	if env == nil {
		return true
	}
	if v, ok := env("DISPLAY"); ok && strings.TrimSpace(v) != "" {
		return false
	}
	if v, ok := env("WAYLAND_DISPLAY"); ok && strings.TrimSpace(v) != "" {
		return false
	}
	return true
}

func mapBrowserErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ui.ErrUnavailable) {
		return err
	}
	msg := err.Error()
	if errors.Is(err, exec.ErrNotFound) ||
		strings.Contains(msg, "DevToolsActivePort") ||
		strings.Contains(msg, "chrome://inspect/#remote-debugging") {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, err)
	}
	return err
}

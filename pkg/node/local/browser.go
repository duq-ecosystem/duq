package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/browser"

	"github.com/duq-ecosystem/duq/internal/ui"
)

type browserTabsBackend interface {
	Tabs(ctx context.Context) ([]browser.Tab, error)
	OpenTab(ctx context.Context, rawURL string) (browser.Tab, error)
	ActivateTab(ctx context.Context, tabID string) error
	CloseTab(ctx context.Context, tabID string) error
}

type browserPageBackend interface {
	Snapshot(ctx context.Context, opts browser.SnapshotOptions) (cua.Snapshot, error)
	Act(ctx context.Context, tabID, snapshotID string, steps []cua.Action, vision bool, hooks cua.Hooks) (cua.ActResult, error)
	Close() error
}

// BrowserConfig configures a local Browser runner for managed Chromium launches or CDP attachment.
type BrowserConfig struct {
	Mode        string
	ProfileDir  string
	CDPEndpoint string
	Headless    *bool
	Env         func(string) (string, bool)
}

// Browser implements node.BrowserRunner backed by cua/browser with lazy startup and snapshot ref caching.
type Browser struct {
	cfg   BrowserConfig
	open  func(browser.Config) (browserTabsBackend, browserPageBackend)
	cache *snapshotCache

	mu     sync.Mutex
	closed bool
	tabs   browserTabsBackend
	page   browserPageBackend
}

// NewBrowser returns a Browser runner that lazily initializes cua/browser according to cfg.
func NewBrowser(cfg BrowserConfig) *Browser {
	return newBrowserWithOpen(cfg, func(bcfg browser.Config) (browserTabsBackend, browserPageBackend) {
		eng := browser.New(bcfg)
		return eng, eng
	})
}

func newBrowserWithOpen(cfg BrowserConfig, open func(browser.Config) (browserTabsBackend, browserPageBackend)) *Browser {
	return &Browser{
		cfg:   cfg,
		open:  open,
		cache: newSnapshotCache(),
	}
}

// BrowserTabs lists, opens, activates, or closes browser tabs.
func (b *Browser) BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	tabs, _, err := b.ensureBackend()
	if err != nil {
		return nil, err
	}
	res, err := executeTabsOp(ctx, tabs, req)
	if err != nil {
		return nil, mapBrowserErr(err)
	}
	return res, nil
}

// BrowserSnapshot captures the accessibility tree and optional Set-of-Marks JPEG screenshot of a browser tab.
func (b *Browser) BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	_, page, err := b.ensureBackend()
	if err != nil {
		return ui.Snapshot{}, err
	}
	snap, err := page.Snapshot(ctx, browser.SnapshotOptions{
		TabID:   req.TabID,
		Vision:  req.Vision,
		Marks:   req.Marks,
		MaxEdge: req.MaxEdge,
	})
	if err != nil {
		return ui.Snapshot{}, mapBrowserErr(err)
	}
	b.cache.record(snap)
	return toUISnapshot(snap), nil
}

// BrowserAct runs a batch of browser UI actions locally and returns the refreshed post-action snapshot.
func (b *Browser) BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	_, page, err := b.ensureBackend()
	if err != nil {
		return ui.ActResult{}, err
	}
	steps, err := toCUASteps(req.Steps, req.SnapshotID, b.cache)
	if err != nil {
		return ui.ActResult{}, err
	}
	res, actErr := page.Act(ctx, req.TabID, req.SnapshotID, steps, req.Vision, cua.Hooks{})
	return toUIActResult(res, b.cache), mapBrowserErr(actErr)
}

// Close shuts down the underlying browser engine and rejects subsequent operations.
func (b *Browser) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	page := b.page
	b.tabs = nil
	b.page = nil
	b.mu.Unlock()

	if page != nil {
		return page.Close()
	}
	return nil
}

func (b *Browser) ensureBackend() (browserTabsBackend, browserPageBackend, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return nil, nil, errors.New("browser is closed")
	}
	if b.tabs != nil && b.page != nil {
		return b.tabs, b.page, nil
	}

	bcfg, err := resolveBrowserConfig(b.cfg, runtime.GOOS, os.UserConfigDir)
	if err != nil {
		return nil, nil, err
	}
	if b.open == nil {
		return nil, nil, fmt.Errorf("%w: browser opener is nil", ui.ErrUnavailable)
	}
	tabs, page := b.open(bcfg)
	if tabs == nil || page == nil {
		return nil, nil, fmt.Errorf("%w: browser backend is nil", ui.ErrUnavailable)
	}
	b.tabs = tabs
	b.page = page
	return tabs, page, nil
}

func resolveBrowserConfig(cfg BrowserConfig, goos string, userConfigDir func() (string, error)) (browser.Config, error) {
	mode, err := resolveBrowserMode(cfg.Mode, cfg.CDPEndpoint)
	if err != nil {
		return browser.Config{}, err
	}
	if mode == browser.ModeAttach {
		return resolveAttachConfig(cfg, goos, userConfigDir)
	}
	return resolveManagedConfig(cfg, goos, userConfigDir), nil
}

func resolveBrowserMode(rawMode, cdpEndpoint string) (browser.Mode, error) {
	switch strings.ToLower(strings.TrimSpace(rawMode)) {
	case "attach":
		return browser.ModeAttach, nil
	case "managed":
		return browser.ModeManaged, nil
	case "":
		if strings.TrimSpace(cdpEndpoint) != "" {
			return browser.ModeAttach, nil
		}
		return browser.ModeManaged, nil
	default:
		return "", fmt.Errorf("%w: unsupported browser mode %q", ui.ErrUnavailable, rawMode)
	}
}

func resolveAttachConfig(cfg BrowserConfig, goos string, userConfigDir func() (string, error)) (browser.Config, error) {
	endpoint := strings.TrimSpace(cfg.CDPEndpoint)
	profileDir := strings.TrimSpace(cfg.ProfileDir)
	if endpoint == "" {
		if profileDir == "" {
			profileDir = defaultAttachProfileDir(goos, cfg.Env, userConfigDir)
		}
		ep, err := browser.ReadDevToolsEndpoint(profileDir)
		if err != nil {
			return browser.Config{}, fmt.Errorf("%w: %w", ui.ErrUnavailable, err)
		}
		endpoint = ep
	}
	return browser.Config{
		Mode:        browser.ModeAttach,
		UserDataDir: profileDir,
		CDPEndpoint: endpoint,
	}, nil
}

func resolveManagedConfig(cfg BrowserConfig, goos string, userConfigDir func() (string, error)) browser.Config {
	profileDir := strings.TrimSpace(cfg.ProfileDir)
	if profileDir == "" && userConfigDir != nil {
		if baseDir, err := userConfigDir(); err == nil {
			if trimmed := strings.TrimSpace(baseDir); trimmed != "" {
				profileDir = filepath.Join(trimmed, "duq-node", "browser-profile")
			}
		}
	}
	headless := defaultManagedHeadless(goos, cfg.Env)
	if cfg.Headless != nil {
		headless = *cfg.Headless
	}
	return browser.Config{
		Mode:        browser.ModeManaged,
		UserDataDir: profileDir,
		Headless:    headless,
	}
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
			return filepath.Join(localAppData, "Google", "Chrome", "User Data")
		}
		if dir != "" {
			return filepath.Join(dir, "Google", "Chrome", "User Data")
		}
		return ""
	case "darwin":
		if dir != "" {
			return filepath.Join(dir, "Google", "Chrome")
		}
		return ""
	default:
		if xdg := lookupEnvTrimmed(env, "XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "google-chrome")
		}
		if home := lookupEnvTrimmed(env, "HOME"); home != "" {
			return filepath.Join(home, ".config", "google-chrome")
		}
		if dir != "" {
			return filepath.Join(dir, "google-chrome")
		}
		return ""
	}
}

func defaultManagedHeadless(goos string, env func(string) (string, bool)) bool {
	if goos == "windows" {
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
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, err)
	}
	return err
}

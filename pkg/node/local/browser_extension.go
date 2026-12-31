package local

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/duq-ecosystem/cua/browser"
)

const (
	// BrowserBridgeCommand is the duq-node subcommand invoked by Chrome Native Messaging.
	BrowserBridgeCommand = "browser-bridge"
	// BrowserNativeHostName is the Chrome Native Messaging host identifier registered by duq-node.
	BrowserNativeHostName = "com.duq.cua_browser"

	browserExtensionName   = "Duq Browser Bridge"
	browserNativeHostDesc  = "Duq Browser Bridge Native Host"
	browserNodeSubdir      = "duq-node"
	browserExtensionSubdir = "chrome-extension"
)

// BrowserExtensionInstall describes the unpacked Chrome extension and Native Messaging host manifests written to disk.
type BrowserExtensionInstall struct {
	ExtensionID   string
	ExtensionDir  string
	ManifestPaths []string
}

// InstallBrowserExtension unpacks the embedded Duq Browser Bridge Manifest V3 extension into
// <UserConfigDir>/duq-node/chrome-extension and registers com.duq.cua_browser.json across Chromium browsers.
func InstallBrowserExtension(executable string, env func(string) (string, bool)) (BrowserExtensionInstall, error) {
	return installBrowserExtensionForOS(executable, runtime.GOOS, env, hostUserConfigDirFallback(env), false)
}

func hostUserConfigDirFallback(env func(string) (string, bool)) func() (string, error) {
	if env != nil {
		return nil
	}
	return os.UserConfigDir
}

func installBrowserExtensionForOS(
	executable, goos string,
	env func(string) (string, bool),
	userConfigDir func() (string, error),
	skipWindowsRegistry bool,
) (BrowserExtensionInstall, error) {
	exe := strings.TrimSpace(executable)
	if exe == "" {
		return BrowserExtensionInstall{}, errors.New("empty executable path for browser extension setup")
	}
	configDir, homeDir, localAppData := resolveBrowserHostDirs(goos, env, userConfigDir)
	if configDir == "" {
		return BrowserExtensionInstall{}, errors.New("unable to resolve user configuration directory")
	}

	nodeDir := filepath.Join(configDir, browserNodeSubdir)
	extDir := filepath.Join(nodeDir, browserExtensionSubdir)

	extID, err := browser.WriteExtensionWithConfig(extDir, browser.ExtensionConfig{
		Name:       browserExtensionName,
		ShortName:  browserPresenceLabel,
		NativeHost: BrowserNativeHostName,
		GroupTitle: browserPresenceLabel,
		GroupColor: browserPresenceColor,
	})
	if err != nil {
		return BrowserExtensionInstall{}, err
	}

	manifests, err := browser.InstallNativeMessagingHosts(browser.NativeHostOptions{
		HostName:            BrowserNativeHostName,
		Description:         browserNativeHostDesc,
		StateDir:            nodeDir,
		CommandPath:         exe,
		CommandArgs:         []string{BrowserBridgeCommand},
		ExtensionIDs:        []string{extID},
		GOOS:                goos,
		ConfigDir:           configDir,
		HomeDir:             homeDir,
		LocalAppData:        localAppData,
		SkipWindowsRegistry: skipWindowsRegistry,
	})
	if err != nil {
		return BrowserExtensionInstall{}, err
	}

	return BrowserExtensionInstall{
		ExtensionID:   extID,
		ExtensionDir:  extDir,
		ManifestPaths: manifests,
	}, nil
}

// ServeBrowserBridge runs the Chrome Native Messaging stdio loop resolving the active node ExtensionBridge endpoint.
func ServeBrowserBridge(ctx context.Context, env func(string) (string, bool), in io.Reader, out io.Writer) error {
	return serveBrowserBridgeForOS(ctx, runtime.GOOS, env, hostUserConfigDirFallback(env), in, out)
}

func serveBrowserBridgeForOS(
	ctx context.Context,
	goos string,
	env func(string) (string, bool),
	userConfigDir func() (string, error),
	in io.Reader,
	out io.Writer,
) error {
	configDir, _, _ := resolveBrowserHostDirs(goos, env, userConfigDir)
	if configDir == "" {
		return errors.New("unable to resolve user configuration directory")
	}
	return browser.ServeNativeMessaging(ctx, filepath.Join(configDir, browserNodeSubdir), in, out)
}

func resolveBrowserHostDirs(
	goos string,
	env func(string) (string, bool),
	userConfigDir func() (string, error),
) (configDir, homeDir, localAppData string) {
	homeDir = lookupEnvTrimmed(env, "HOME")
	localAppData = lookupEnvTrimmed(env, "LOCALAPPDATA")

	switch goos {
	case "windows":
		if homeDir == "" {
			homeDir = lookupEnvTrimmed(env, "USERPROFILE")
		}
		configDir = firstNonEmpty(
			lookupEnvTrimmed(env, "APPDATA"),
			resolveUserConfigDir(userConfigDir),
			localAppData,
		)
	case "darwin":
		var homeAppSupport string
		if homeDir != "" {
			homeAppSupport = filepath.Join(homeDir, "Library", "Application Support")
		}
		configDir = firstNonEmpty(homeAppSupport, resolveUserConfigDir(userConfigDir))
	default:
		var homeConfig string
		if homeDir != "" {
			homeConfig = filepath.Join(homeDir, ".config")
		}
		configDir = firstNonEmpty(
			lookupEnvTrimmed(env, "XDG_CONFIG_HOME"),
			homeConfig,
			resolveUserConfigDir(userConfigDir),
		)
	}
	return configDir, homeDir, localAppData
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

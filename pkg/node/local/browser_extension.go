package local

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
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

	duqBrandBlackR  = 9
	duqBrandBlackG  = 9
	duqBrandBlackB  = 11
	duqBrandYellowR = 250
	duqBrandYellowG = 204
	duqBrandYellowB = 21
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

	extID, err := unpackBrandExtension(extDir)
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

func unpackBrandExtension(extDir string) (string, error) {
	extID, err := browser.WriteExtensionWithConfig(extDir, browser.ExtensionConfig{
		Name:       browserExtensionName,
		ShortName:  browserPresenceLabel,
		NativeHost: BrowserNativeHostName,
		GroupTitle: browserPresenceLabel,
		GroupColor: browserPresenceColor,
	})
	if err != nil {
		return "", err
	}
	if err := writeBrandExtensionIcons(extDir); err != nil {
		return "", err
	}
	return extID, nil
}

func writeBrandExtensionIcons(extDir string) error {
	iconsDir := filepath.Join(extDir, "icons")
	for _, size := range []int{16, 32, 48, 128} {
		dst := filepath.Join(iconsDir, fmt.Sprintf("icon-%d.png", size))
		if err := writePNGAtomic(dst, renderBrandExtensionIcon(size)); err != nil {
			return err
		}
	}
	return nil
}

func writePNGAtomic(dst string, img image.Image) error {
	f, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".*")
	if err != nil {
		return err
	}
	err = png.Encode(f, img)
	if err == nil {
		err = f.Chmod(0o644)
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), dst)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

func renderBrandExtensionIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	pad := size / 16
	hi := size - pad
	inner := 3 * pad
	dot := 6 * pad
	black := image.NewUniform(color.NRGBA{R: duqBrandBlackR, G: duqBrandBlackG, B: duqBrandBlackB, A: 255})
	yellow := image.NewUniform(color.NRGBA{R: duqBrandYellowR, G: duqBrandYellowG, B: duqBrandYellowB, A: 255})
	draw.Draw(img, image.Rect(2*pad, pad, hi-pad, hi), yellow, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(pad, 2*pad, hi, hi-pad), yellow, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(inner, inner, size-inner, size-inner), black, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(dot, dot, size-dot, size-dot), yellow, image.Point{}, draw.Src)
	return img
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

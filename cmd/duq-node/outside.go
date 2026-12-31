package main

import (
	"context"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	"github.com/duq-ecosystem/duq/internal/node/host"
	nodevoice "github.com/duq-ecosystem/duq/internal/node/voice"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
	"github.com/duq-ecosystem/duq/pkg/node"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

// outside is what the node takes of the machine.
type outside struct {
	// dial returns the connection to the core at an address, pinned to tlsPin when non-empty.
	dial func(addr, tlsPin string) (*grpc.ClientConn, error)
	// executable returns the path of the running program.
	executable func() (string, error)
	// transport is the HTTP transport used by the HUD history proxy.
	transport http.RoundTripper
	// startHud starts the loopback HUD server.
	startHud func(context.Context, host.HudConfig) (*host.HudServer, string, error)
	// openDesktop opens the native desktop HUD overlay and tray.
	openDesktop func(func(string) (string, bool), string, func(string)) host.HudDesktop
	// bootstrapWindowsVoice provisions wake-word models and native DLLs on Windows x64 when DUQ_NODE_WAKE_DIR is unset.
	bootstrapWindowsVoice func(context.Context, nodevoice.BootstrapOptions) (nodevoice.Config, error)
	// openVoice opens native device audio capture, playback, Opus codec, and wake-word detection.
	openVoice func(context.Context, nodevoice.Config) (*node.Voice, func() error, error)
	// openBrowser opens the local browser runner for the node.
	openBrowser func(local.BrowserConfig) (node.BrowserRunner, func() error)
	// openScreen opens the local desktop screen runner for the node.
	openScreen func(stateDir string, env func(string) (string, bool), hud *host.HudServer) (node.ScreenRunner, func() error)
	// installBrowserBridge unpacks the Chrome MV3 extension and registers Native Messaging manifests.
	installBrowserBridge func(executable string, env func(string) (string, bool)) error
	// serveBrowserBridge proxies Chrome Native Messaging stdio to the active node ExtensionBridge.
	serveBrowserBridge func(ctx context.Context, env func(string) (string, bool), in io.Reader, out io.Writer) error
	// supervise runs the node supervisor loop for a Windows scheduled task.
	supervise func(ctx context.Context, executable, envFile string) error
	// installUnit, installUserUnit, uninstallUnit manage the systemd unit on the host.
	installUnit     func(ctx context.Context, envFile, unitDir, executable string, stderr io.Writer) error
	installUserUnit func(ctx context.Context, envFile, unitDir, executable string, stderr io.Writer) error
	uninstallUnit   func(ctx context.Context, user bool, unitDir, envFile string, stderr io.Writer) error
}

func defaultOutside() outside {
	return outside{
		dial:            dialCore,
		transport:       &http.Transport{},
		supervise:       host.Supervise,
		installUnit:     host.InstallUnit,
		installUserUnit: host.InstallUserUnit,
		uninstallUnit:   host.UninstallUnit,
		startHud: func(ctx context.Context, cfg host.HudConfig) (*host.HudServer, string, error) {
			srv, err := host.NewHudServer(cfg)
			if err != nil {
				return nil, "", err
			}
			url, err := srv.Start(ctx)
			if err != nil {
				if cErr := srv.Close(); cErr != nil {
					return nil, "", cErr
				}
				return nil, "", err
			}
			return srv, url, nil
		},
		openDesktop: func(env func(string) (string, bool), url string, onAction func(string)) host.HudDesktop {
			if d := nodevoice.OpenDesktop(env, url, nodevoice.DesktopCallbacks{
				OnToggleVisible: func() { onAction("toggle_visible") },
				OnPushToTalk:    func() { onAction("push_to_talk") },
				OnToggleMute:    func() { onAction("toggle_mute") },
			}); d != nil {
				return d
			}
			return host.OpenWindowsDesktop(env, url, onAction)
		},
		bootstrapWindowsVoice: nodevoice.EnsureWindowsVoiceAssets,
		openVoice:             nodevoice.Open,
		openBrowser: func(cfg local.BrowserConfig) (node.BrowserRunner, func() error) {
			b := local.NewBrowser(cfg)
			return b, b.Close
		},
		openScreen: func(stateDir string, env func(string) (string, bool), hud *host.HudServer) (node.ScreenRunner, func() error) {
			s := local.NewScreen(stateDir, env, hud)
			return s, s.Close
		},
		installBrowserBridge: func(executable string, env func(string) (string, bool)) error {
			_, err := local.InstallBrowserExtension(executable, env)
			return err
		},
		serveBrowserBridge: local.ServeBrowserBridge,
	}
}

// dialCore returns the connection to the core at addr, with SPKI pinning when tlsPin is set.
func dialCore(addr, tlsPin string) (*grpc.ClientConn, error) {
	creds := insecure.NewCredentials()
	if tlsPin != "" {
		var err error
		creds, err = tunneltls.ClientCredentials(tlsPin)
		if err != nil {
			return nil, err
		}
	}
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(creds),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithInitialWindowSize(16<<20),
		grpc.WithInitialConnWindowSize(32<<20),
		grpc.WithReadBufferSize(1<<20),
		grpc.WithWriteBufferSize(1<<20),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(8<<20),
			grpc.MaxCallSendMsgSize(8<<20),
		),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                15 * time.Second,
			Timeout:             5 * time.Second,
			PermitWithoutStream: true,
		}),
	)
}

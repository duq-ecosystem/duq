package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/node/host"
	nodevoice "github.com/duq-ecosystem/duq/internal/node/voice"
	"github.com/duq-ecosystem/duq/pkg/node"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

// nodeEnvironment is a valid configuration of the node named alpha.
func nodeEnvironment() map[string]string {
	return map[string]string{
		"DUQ_NODE_NAME": "alpha", "DUQ_NODE_CORE_ADDR": "passthrough:///core", "DUQ_NODE_KEY": strings.Repeat("a1", 32),
	}
}

// closedOutside is what the node takes of the machine when a test fails at a dial of the core; the path of the
// program is /opt/duq/duq-node.
func closedOutside(t *testing.T) outside {
	t.Helper()
	return outside{
		dial: func(string, string) (*grpc.ClientConn, error) {
			t.Error("the run dialled the core")
			return nil, errors.New("no core")
		},
		executable: func() (string, error) { return "/opt/duq/duq-node", nil },
		uninstallUnit: func(_ context.Context, _ bool, unitDir, envFile string, _ io.Writer) error {
			if err := os.Remove(filepath.Join(unitDir, "duq-node.service")); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if envFile != "" {
				if err := os.Remove(envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			return nil
		},
	}
}

// runNode calls the function main calls with the revision, the environment env and the arguments, and returns its
// exit code and what it wrote to its standard error. The run must not dial the core.
func runNode(t *testing.T, revision string, env map[string]string, args ...string) (int, string) {
	t.Helper()
	return runNodeWith(t, closedOutside(t), revision, env, args...)
}

// runNodeWith is runNode with what the run takes of the machine.
func runNodeWith(t *testing.T, open outside, revision string, env map[string]string, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
	code := run(t.Context(), program{revision: revision, env: lookup, out: &stdout, err: &stderr, open: open}, args)
	return code, stderr.String()
}

func TestNodeBuiltWithoutARevisionExits(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "", nodeEnvironment()); code != 1 ||
		stderr != "duq-node: built without a revision\n" {
		t.Errorf("duq-node built without a revision = %d, stderr %q; want 1 and the missing revision", code, stderr)
	}
}

func TestNodeRefusesAnUnknownSubcommand(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nodeEnvironment(), "frobnicate"); code != 1 ||
		stderr != "duq-node: unknown command: frobnicate\n" {
		t.Errorf("duq-node frobnicate = %d, stderr %q; want 1 and the unknown command", code, stderr)
	}
}

// Pipeline: A node without one of its variables does not start.
func TestNodeRefusesAnAbsentVariable(t *testing.T) {
	t.Parallel()
	env := nodeEnvironment()
	delete(env, "DUQ_NODE_CORE_ADDR")
	if code, stderr := runNode(t, "rev", env); code != 1 || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "DUQ_NODE_CORE_ADDR") {
		t.Errorf("duq-node without DUQ_NODE_CORE_ADDR = %d, stderr %q; want 1 and one line naming DUQ_NODE_CORE_ADDR", code, stderr)
	}
}

func TestNodeFailsFastWhenWakeDirSetWithoutPipeWire(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(t.TempDir(), "duq-node")
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	open := closedOutside(t)
	open.executable = func() (string, error) { return exe, nil }
	env := nodeEnvironment()
	env["DUQ_NODE_WAKE_DIR"] = t.TempDir()
	env["DUQ_NODE_WAKE_THRESHOLD"] = "0.6"
	if code, stderr := runNodeWith(t, open, "rev", env); code != 1 || stderr == "" {
		t.Errorf("duq-node with DUQ_NODE_WAKE_DIR = %d, stderr %q; want 1 and non-empty error", code, stderr)
	}
}

// Pipeline: A name and a key are read from a variable.
// Pipeline: Node key of a wrong form.
func TestANameAndAKeyAreReadFromAVariable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ variable, value, stderr string }{
		{variable: "DUQ_NODE_NAME", value: "Alpha.1", stderr: "duq-node: DUQ_NODE_NAME: invalid node name\n"},
		{variable: "DUQ_NODE_KEY", value: "abc", stderr: "duq-node: DUQ_NODE_KEY: the node's key is not 64 hexadecimal digits\n"},
	} {
		env := nodeEnvironment()
		env[c.variable] = c.value
		if code, stderr := runNode(t, "rev", env); code != 1 || stderr != c.stderr || strings.Contains(stderr, env["DUQ_NODE_KEY"]) {
			t.Errorf("duq-node with %s=%s = %d, stderr %q; want 1 and %q", c.variable, c.value, code, stderr, c.stderr)
		}
	}
}

// Pipeline: A core the node cannot dial is told by the variable of its address.
func TestACoreTheNodeCannotDialIsToldByTheVariableOfItsAddress(t *testing.T) {
	t.Parallel()
	open := closedOutside(t)
	open.executable = func() (string, error) { return t.TempDir(), nil }
	open.dial = func(addr, _ string) (*grpc.ClientConn, error) { return nil, errors.New("no way to " + addr) }
	if code, stderr := runNodeWith(t, open, "rev", nodeEnvironment()); code != 1 ||
		stderr != "duq-node: DUQ_NODE_CORE_ADDR: no way to passthrough:///core\n" {
		t.Errorf("duq-node whose dial fails = %d, stderr %q; want 1 and the failure under DUQ_NODE_CORE_ADDR", code, stderr)
	}
}

// Pipeline: A node whose program has no path does not start.
func TestANodeWhoseProgramHasNoPathDoesNotStart(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "duq-node")
	for name, c := range map[string]struct {
		executable func() (string, error)
		args       []string
		stderr     string
	}{
		"no_path":            {executable: func() (string, error) { return "", errors.New("no program") }, stderr: "duq-node: no program\n"},
		"no_path_to_install": {executable: func() (string, error) { return "", errors.New("no program") }, args: []string{"install"}, stderr: "duq-node: no program\n"},
		"a_path_of_nothing":  {executable: func() (string, error) { return missing, nil }, stderr: "duq-node: lstat " + missing + ": no such file or directory\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			open := closedOutside(t)
			open.executable = c.executable
			if code, stderr := runNodeWith(t, open, "rev", nodeEnvironment(), c.args...); code != 1 || stderr != c.stderr {
				t.Errorf("duq-node = %d, stderr %q; want 1 and %q", code, stderr, c.stderr)
			}
		})
	}
}

func TestBuildHudWiresVoiceControllerAndPublishesSnapshots(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	name, err := node.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	key, err := node.ParseKey(strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	vc := node.NewVoiceController()
	offCfg := config{Name: name, Key: key, HUD: "off"}
	srv, onHud := startNodeHud(ctx, offCfg, func(string) (string, bool) { return "", false }, outside{}, vc)
	if srv != nil || onHud != nil {
		t.Fatalf("startNodeHud(off) = (%v, %v), want (nil, nil)", srv, onHud != nil)
	}

	cfg := config{
		ID:           "11111111-1111-4111-8111-111111111111",
		Name:         name,
		Title:        "Ноутбук",
		Key:          key,
		ClientOrigin: "https://duq.example",
	}
	open := outside{
		startHud: func(_ context.Context, hc host.HudConfig) (*host.HudServer, string, error) {
			s, err := host.NewHudServer(hc)
			if err != nil {
				return nil, "", err
			}
			return s, "http://127.0.0.1:45123" + s.PathPrefix(), nil
		},
	}
	srv, onHud = startNodeHud(ctx, cfg, func(string) (string, bool) { return "", false }, open, vc)
	if srv == nil || onHud == nil {
		t.Fatalf("startNodeHud(on) = (%v, %v), want non-nil", srv, onHud != nil)
	}
	defer func() {
		if err := srv.Close(); err != nil {
			t.Error(err)
		}
	}()

	tok := strings.Trim(srv.PathPrefix(), "/")
	h := srv.Handler()
	pttReq := httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+tok+"/action", bytes.NewBufferString(`{"action":"push_to_talk"}`))
	pttRec := httptest.NewRecorder()
	h.ServeHTTP(pttRec, pttReq)
	if pttRec.Code != http.StatusOK {
		t.Fatalf("push_to_talk failed: code=%d", pttRec.Code)
	}
	stopReq := httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+tok+"/action", bytes.NewBufferString(`{"action":"stop_listen"}`))
	stopRec := httptest.NewRecorder()
	h.ServeHTTP(stopRec, stopReq)
	if stopRec.Code != http.StatusOK {
		t.Fatalf("stop_listen failed: code=%d", stopRec.Code)
	}

	muteReq := httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+tok+"/action", bytes.NewBufferString(`{"action":"toggle_mute"}`))
	muteRec := httptest.NewRecorder()
	h.ServeHTTP(muteRec, muteReq)
	if muteRec.Code != http.StatusOK || !vc.Muted() {
		t.Fatalf("toggle_mute failed: code=%d muted=%v", muteRec.Code, vc.Muted())
	}

	onHud(node.HudSnapshot{Phase: node.HudSpeaking, MicLevel: 0.5, CallActive: true, UserText: "привет", AssistantText: "пока"})
	stRec := httptest.NewRecorder()
	h.ServeHTTP(stRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+tok+"/state", nil))
	var view map[string]any
	if err := json.Unmarshal(stRec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view["phase"] != "speaking" || view["callActive"] != true || view["userText"] != "привет" || view["agentText"] != "пока" {
		t.Fatalf("unexpected HUD state: %+v", view)
	}
}

func TestProgramNodeStartsHudAndDefaultOutside(t *testing.T) {
	t.Parallel()
	def := defaultOutside()
	if def.dial == nil || def.transport == nil || def.startHud == nil || def.openDesktop == nil || def.openBrowser == nil || def.openScreen == nil {
		t.Fatalf("defaultOutside() incomplete: %+v", def)
	}
	if d := def.openDesktop(func(string) (string, bool) { return "", false }, "http://127.0.0.1:1/", func(string) {}); d != nil {
		t.Fatalf("defaultOutside().openDesktop(headless) = %v, want nil", d)
	}
	defB, closeDefB := def.openBrowser(local.BrowserConfig{ProfileDir: t.TempDir()})
	defS, closeDefS := def.openScreen(t.TempDir(), func(string) (string, bool) { return "", false }, nil)
	if defB == nil || closeDefB == nil || defS == nil || closeDefS == nil {
		t.Fatalf("defaultOutside().openBrowser/openScreen returned nil")
	}
	if err := closeDefB(); err != nil {
		t.Fatalf("closeDefB: %v", err)
	}
	if err := closeDefS(); err != nil {
		t.Fatalf("closeDefS: %v", err)
	}

	exeDir := t.TempDir()
	exe := filepath.Join(exeDir, "duq-node")
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var hudStarted, deskAttached, browserClosed, screenClosed bool
	var gotBrowserCfg local.BrowserConfig
	var gotScreenDir string
	var gotScreenHud *host.HudServer
	var actionFn func(string)
	open := closedOutside(t)
	open.executable = func() (string, error) { return exe, nil }
	open.dial = func(string, string) (*grpc.ClientConn, error) { return nil, errors.New("dial stopped") }
	open.startHud = func(_ context.Context, hc host.HudConfig) (*host.HudServer, string, error) {
		hudStarted = true
		s, err := host.NewHudServer(hc)
		if err != nil {
			return nil, "", err
		}
		return s, "http://127.0.0.1:45123" + s.PathPrefix(), nil
	}
	open.openDesktop = func(_ func(string) (string, bool), _ string, onAction func(string)) host.HudDesktop {
		deskAttached = true
		actionFn = onAction
		return nil
	}
	open.openBrowser = func(cfg local.BrowserConfig) (node.BrowserRunner, func() error) {
		gotBrowserCfg = cfg
		b := local.NewBrowser(cfg)
		return b, func() error { browserClosed = true; return b.Close() }
	}
	open.openScreen = func(stateDir string, env func(string) (string, bool), hud *host.HudServer) (node.ScreenRunner, func() error) {
		gotScreenDir = stateDir
		gotScreenHud = hud
		s := local.NewScreen(stateDir, env, hud)
		return s, func() error { screenClosed = true; return s.Close() }
	}

	env := nodeEnvironment()
	env["DUQ_NODE_BROWSER_MODE"] = "attach"
	env["DUQ_NODE_BROWSER_PROFILE"] = "/tmp/chrome-prof"
	env["DUQ_NODE_BROWSER_CDP"] = "http://127.0.0.1:9222"
	env["DUQ_NODE_BROWSER_HEADLESS"] = "false"
	code, _ := runNodeWith(t, open, "rev", env)
	if code != 1 || !hudStarted || !deskAttached || actionFn == nil || !browserClosed || !screenClosed {
		t.Fatalf("runNodeWith = code:%d hud:%v desk:%v bClosed:%v sClosed:%v", code, hudStarted, deskAttached, browserClosed, screenClosed)
	}
	if gotBrowserCfg.Mode != "attach" || gotBrowserCfg.ProfileDir != "/tmp/chrome-prof" || gotBrowserCfg.CDPEndpoint != "http://127.0.0.1:9222" || gotBrowserCfg.Headless == nil || *gotBrowserCfg.Headless || gotBrowserCfg.Hud == nil {
		t.Fatalf("gotBrowserCfg = %+v", gotBrowserCfg)
	}
	if gotScreenDir != filepath.Join(exeDir, "desktop-state") || gotScreenHud == nil {
		t.Fatalf("gotScreenDir=%q gotScreenHud=%v", gotScreenDir, gotScreenHud)
	}
	actionFn("toggle_visible")
	actionFn("toggle_mute")

	badEnv := nodeEnvironment()
	badEnv["DUQ_NODE_BROWSER_HEADLESS"] = "not-a-bool"
	if badCode, stderr := runNode(t, "rev", badEnv); badCode != 1 || !strings.Contains(stderr, "DUQ_NODE_BROWSER_HEADLESS") {
		t.Fatalf("invalid DUQ_NODE_BROWSER_HEADLESS = (%d, %q), want 1 naming DUQ_NODE_BROWSER_HEADLESS", badCode, stderr)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestOpenNodeVoiceLinuxAndWindowsAutoBootstrap(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	name, err := node.ParseName("pc")
	if err != nil {
		t.Fatal(err)
	}
	key, err := node.ParseKey(strings.Repeat("c3", 32))
	if err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	fakeVoice := &node.Voice{}

	// 1. Explicit WakeDir="off" disables voice even on Windows.
	errUnexpectedTrip := errors.New("unexpected roundtrip")
	v, cl, err := openNodeVoice(ctx, "windows", "amd64", config{Name: name, Key: key, WakeDir: " OFF "}, nil, outside{
		transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Error("unexpected network call when WakeDir=off")
			return nil, errUnexpectedTrip
		}),
	}, log)
	if err != nil || v != nil || cl != nil {
		t.Fatalf("WakeDir=off -> (%v, %v, %v), want nil", v, cl != nil, err)
	}

	// 2. Linux or non-amd64 Windows without WakeDir returns nil without auto-bootstrapping.
	for _, target := range [][2]string{{"linux", "amd64"}, {"windows", "arm64"}} {
		v, cl, err = openNodeVoice(ctx, target[0], target[1], config{Name: name, Key: key}, nil, outside{
			transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Errorf("unexpected network call on %s/%s", target[0], target[1])
				return nil, errUnexpectedTrip
			}),
		}, log)
		if err != nil || v != nil || cl != nil {
			t.Fatalf("%s/%s empty WakeDir -> (%v, %v, %v), want nil", target[0], target[1], v, cl != nil, err)
		}
	}

	// 3. Explicit WakeDir preserves fail-fast error propagation.
	wantErr := errors.New("explicit wake failure")
	_, _, err = openNodeVoice(ctx, "windows", "amd64", config{Name: name, Key: key, WakeDir: "/custom/wake"}, nil, outside{
		openVoice: func(context.Context, nodevoice.Config) (*node.Voice, func() error, error) {
			return nil, nil, wantErr
		},
	}, log)
	if !errors.Is(err, wantErr) {
		t.Fatalf("explicit WakeDir err = %v, want %v", err, wantErr)
	}

	// 4. Windows amd64 without WakeDir: bootstrap error logs warning and returns (nil, nil, nil) so node still connects.
	v, cl, err = openNodeVoice(ctx, "windows", "amd64", config{
		Name:     name,
		Key:      key,
		CoreAddr: "duq.example:9090",
	}, func(string) (string, bool) { return "", false }, outside{
		transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader(""))}, nil
		}),
	}, log)
	if err != nil || v != nil || cl != nil || !strings.Contains(logBuf.String(), "windows voice auto-bootstrap skipped") {
		t.Fatalf("bootstrap skip -> (%v, %v, %v) log=%q", v, cl != nil, err, logBuf.String())
	}

	// 5. Windows amd64 auto-bootstrap succeeds -> opens voice and returns cleanup; if openVoice fails (headless VM), skips gracefully.
	var gotOpts nodevoice.BootstrapOptions
	var gotVoiceCfg nodevoice.Config
	closed := false
	v, cl, err = openNodeVoice(ctx, "windows", "amd64", config{
		ID:            "uuid-pc",
		Name:          name,
		Key:           key,
		ClientOrigin:  "https://duq.example",
		CoreAddr:      "duq.example:9090",
		WakeThreshold: 0.55,
	}, func(string) (string, bool) { return "", false }, outside{
		transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errUnexpectedTrip }),
		bootstrapWindowsVoice: func(_ context.Context, opts nodevoice.BootstrapOptions) (nodevoice.Config, error) {
			gotOpts = opts
			return nodevoice.Config{WakeDir: `C:\Users\danny\AppData\Local\Duq\voice\wake`, WakeThreshold: opts.WakeThreshold, OnnxLib: `C:\onnxruntime.dll`}, nil
		},
		openVoice: func(_ context.Context, vc nodevoice.Config) (*node.Voice, func() error, error) {
			gotVoiceCfg = vc
			return fakeVoice, func() error { closed = true; return nil }, nil
		},
	}, log)
	if err != nil || v != fakeVoice || cl == nil {
		t.Fatalf("windows auto-bootstrap success -> (%v, %v, %v)", v, cl != nil, err)
	}
	if gotOpts.NodeID != "uuid-pc" || gotOpts.NodeName != "pc" || gotOpts.ClientOrigin != "https://duq.example" || gotVoiceCfg.WakeThreshold != 0.55 {
		t.Fatalf("gotOpts=%+v gotVoiceCfg=%+v", gotOpts, gotVoiceCfg)
	}
	if err := cl(); err != nil || !closed {
		t.Fatalf("closeVoice err=%v closed=%v", err, closed)
	}

	logBuf.Reset()
	v, cl, err = openNodeVoice(ctx, "windows", "amd64", config{Name: name, Key: key}, nil, outside{
		transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errUnexpectedTrip }),
		bootstrapWindowsVoice: func(context.Context, nodevoice.BootstrapOptions) (nodevoice.Config, error) {
			return nodevoice.Config{WakeDir: `C:\wake`}, nil
		},
		openVoice: func(context.Context, nodevoice.Config) (*node.Voice, func() error, error) {
			return nil, nil, errors.New("no WASAPI endpoint")
		},
	}, log)
	if err != nil || v != nil || cl != nil || !strings.Contains(logBuf.String(), "windows voice auto-bootstrap skipped") {
		t.Fatalf("openVoice skip -> (%v, %v, %v) log=%q", v, cl != nil, err, logBuf.String())
	}
}

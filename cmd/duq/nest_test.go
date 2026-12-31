package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/nest"
	nestlink "github.com/duq-ecosystem/duq/internal/nest/link"
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	nodesmanager "github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/ui"
)

func TestNestCommandKeyAndTLSPin(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	open := inMemory(identitytest.New(), store)
	key := strings.Repeat("ab", nest.KeyDigits/2)

	r := runCoreOn(t, open, key+"\n", "rev", coreEnvironment(t), "nest", "--key", "--tls-pin")
	if r.code != 0 || strings.TrimSpace(r.stdout) == "" {
		t.Fatalf("duq nest --key --tls-pin = %+v, want code 0 and pin", r)
	}
	parsed, err := nest.ParseKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(t.Context(), secrets.Nest()); err != nil || got != parsed.Hash() {
		t.Fatalf("stored nest key = (%q, %v), want %q", got, err, parsed.Hash())
	}

	if r := runCoreOn(t, open, "bad\n", "rev", coreEnvironment(t), "nest", "--key"); r.code != 1 {
		t.Fatalf("duq nest --key invalid = %+v, want code 1", r)
	}
	if r := runCoreOn(t, open, "", "rev", coreEnvironment(t), "nest", "--tls-pin"); r.code != 1 {
		t.Fatalf("duq nest --tls-pin without --key = %+v, want code 1", r)
	}
	if r := runCoreOn(t, open, "", "rev", coreEnvironment(t), "nest", "extra"); r.code != 1 {
		t.Fatalf("duq nest extra = %+v, want code 1", r)
	}
	if r := runCoreOn(t, open, "", "rev", coreEnvironment(t), "nest", "--bogus"); r.code != 1 {
		t.Fatalf("duq nest --bogus = %+v, want code 1", r)
	}
	if r := runCoreOn(t, open, "", "rev", coreEnvironment(t), "nest", "install", "extra"); r.code != 1 {
		t.Fatalf("duq nest install extra = %+v, want code 1", r)
	}
	if r := runCoreOn(t, open, "", "rev", coreEnvironment(t), "nest", "install", "--bogus"); r.code != 1 {
		t.Fatalf("duq nest install --bogus = %+v, want code 1", r)
	}
	if r := runCoreOn(t, open, "", "rev", map[string]string{}, "nest"); r.code != 1 {
		t.Fatalf("duq nest missing env = %+v, want code 1", r)
	}
	if r := runCoreOn(t, open, "", "rev", map[string]string{"DUQ_NEST_ADDR": "127.0.0.1:9095", "DUQ_NEST_KEY": "bad"}, "nest"); r.code != 1 {
		t.Fatalf("duq nest bad key = %+v, want code 1", r)
	}
}

func TestNestCommandInstall(t *testing.T) {
	t.Parallel()
	var gotEnv, gotExe string
	open := listening(t)
	open.executable = func() (string, error) { return "/opt/duq/duq", nil }
	open.installNestUnit = func(_ context.Context, envFile, executable string, _ io.Writer) error {
		gotEnv, gotExe = envFile, executable
		return nil
	}
	r := runCoreWith(t, open, "rev", coreEnvironment(t), "nest", "install", "--env-file", "/opt/duq/.env")
	if r.code != 0 || gotEnv != "/opt/duq/.env" || gotExe != "/opt/duq/duq" {
		t.Fatalf("duq nest install = (%+v, env=%q, exe=%q)", r, gotEnv, gotExe)
	}
}

func TestNestCommandDaemon(t *testing.T) {
	t.Parallel()
	rawKey := strings.Repeat("cd", nest.KeyDigits/2)
	parsedKey, err := nest.ParseKey(rawKey)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), parsedKey.Hash()); err != nil {
		t.Fatal(err)
	}
	lnk := nestlink.New(keys, slog.New(slog.DiscardHandler))
	srv := grpc.NewServer(grpc.StreamInterceptor(lnk.Authenticate))
	srv.RegisterService(lnk.Service())
	lis := bufconn.Listen(1 << 20)
	go srv.Serve(lis) //nolint:errcheck // stopped via t.Cleanup
	t.Cleanup(srv.Stop)

	dir := t.TempDir()
	exe := filepath.Join(dir, "duq")
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	readyCalled := make(chan struct{})
	switched := make(chan string, 1)
	open := listening(t)
	open.executable = func() (string, error) { return exe, nil }
	open.serviceDial = func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }
	open.nestReady = func(string) func(context.Context) error {
		return func(context.Context) error { close(readyCalled); return nil }
	}
	open.nestSwitch = func(d string) func(context.Context, string) error {
		return func(_ context.Context, engine string) error {
			switched <- d + ":" + engine
			return nil
		}
	}
	open.nestExec = func(d string, environ []string) func(context.Context, nest.ExecRequest) (nest.ExecResult, error) {
		return func(_ context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
			if len(environ) == 0 {
				t.Error("expected non-empty environ forwarded to nestExec")
			}
			return nest.ExecResult{ExitCode: 0, Stdout: d + ":" + req.Command}, nil
		}
	}
	browserClosed := make(chan struct{})
	screenClosed := make(chan struct{})
	memUI := nesttest.New()
	memUI.Connect(nesttest.Peer{
		Tabs:    []ui.Tab{{ID: "t1", URL: "https://duq.test", Title: "Duq", Active: true}},
		Windows: []ui.Window{{ID: "w1", Title: "Term", Focused: true}},
	})
	open.nestBrowser = func(d string) (nest.Browser, func() error) {
		if d != dir {
			t.Errorf("nestBrowser dir = %q, want %q", d, dir)
		}
		return memUI, func() error { close(browserClosed); return nil }
	}
	open.nestScreen = func(d string, environ []string) (nest.Screen, func() error) {
		if d != dir || len(environ) == 0 {
			t.Errorf("nestScreen args = (%q, len=%d)", d, len(environ))
		}
		return memUI, func() error { close(screenClosed); return nil }
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	env := map[string]string{"DUQ_NEST_ADDR": "127.0.0.1:9095", "DUQ_NEST_KEY": rawKey}
	go func() {
		p := coreProgram(t, open, "", "rev-1", env)
		done <- p.run(ctx, []string{"nest"})
	}()

	select {
	case <-readyCalled:
	case err := <-done:
		t.Fatalf("nest daemon exited before ready: %v", err)
	}
	if err := lnk.SwitchEngine(t.Context(), "req-1", "claude"); err != nil {
		t.Fatalf("SwitchEngine: %v", err)
	}
	if got := <-switched; got != dir+":claude" {
		t.Fatalf("switched = %q, want %s:claude", got, dir)
	}
	execRes, err := lnk.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "req-2", Command: "uname -s"})
	if err != nil || execRes.Stdout != dir+":uname -s" {
		t.Fatalf("ExecCommand = (%+v, %v), want %s:uname -s", execRes, err, dir)
	}
	tabs, err := lnk.BrowserTabs(t.Context(), ui.TabsRequest{RequestID: "req-3", Op: ui.TabsList})
	if err != nil || len(tabs) != 1 || tabs[0].ID != "t1" {
		t.Fatalf("BrowserTabs = (%+v, %v)", tabs, err)
	}
	wins, err := lnk.ScreenWindows(t.Context(), ui.WindowsRequest{RequestID: "req-4"})
	if err != nil || len(wins) != 1 || wins[0].ID != "w1" {
		t.Fatalf("ScreenWindows = (%+v, %v)", wins, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("nest daemon exit = %v, want nil", err)
	}
	select {
	case <-browserClosed:
	default:
		t.Fatal("expected nestBrowser Close to be called")
	}
	select {
	case <-screenClosed:
	default:
		t.Fatal("expected nestScreen Close to be called")
	}

	realOut := realOutside()
	rb, closeRB := realOut.nestBrowser(t.TempDir())
	rs, closeRS := realOut.nestScreen(t.TempDir(), nil)
	if rb == nil || closeRB == nil || rs == nil || closeRS == nil || realOut.nestFiles == nil || realOut.nestDirLister == nil {
		t.Fatalf("realOutside nest builders nil")
	}
	if realOut.nestFiles() == nil || realOut.nestDirLister() == nil {
		t.Fatalf("realOutside nestFiles/nestDirLister returned nil")
	}
	if err := closeRB(); err != nil {
		t.Fatalf("closeRB: %v", err)
	}
	if err := closeRS(); err != nil {
		t.Fatalf("closeRS: %v", err)
	}

	// Verify runNest wires nestFiles and nestDirLister through NestService over the reverse tunnel.
	hostDir := t.TempDir()
	samplePath := filepath.Join(hostDir, "hello.txt")
	if err := os.WriteFile(samplePath, []byte("from-nest"), 0o600); err != nil {
		t.Fatal(err)
	}
	readyFiles := make(chan struct{})
	open.nestReady = func(string) func(context.Context) error {
		return func(context.Context) error { close(readyFiles); return nil }
	}
	open.nestFiles = realOut.nestFiles
	open.nestDirLister = realOut.nestDirLister
	open.nestBrowser = nil
	open.nestScreen = nil

	ctx2, cancel2 := context.WithCancel(t.Context())
	done2 := make(chan error, 1)
	go func() {
		p := coreProgram(t, open, "", "rev-2", env)
		done2 <- p.run(ctx2, []string{"nest"})
	}()
	select {
	case <-readyFiles:
	case err := <-done2:
		t.Fatalf("nest daemon (files) exited before ready: %v", err)
	}
	dirRes, err := lnk.ListDir(t.Context(), "req-dir", hostDir, false, 10)
	if err != nil || dirRes.Truncated || len(dirRes.Entries) != 1 || dirRes.Entries[0].Name != "hello.txt" {
		t.Fatalf("lnk.ListDir = (%+v, %v)", dirRes, err)
	}
	cancel2()
	if err := <-done2; err != nil {
		t.Fatalf("nest daemon (files) exit = %v", err)
	}
}

func TestBuildExtraToolsIncludesServerBashAndUITools(t *testing.T) {
	t.Parallel()
	cfg := setup{
		config: config{
			JournalTurns:      10,
			JournalText:       100,
			JournalResult:     100,
			MediaSendMaxBytes: 1024,
		},
	}
	records := journaltest.New()
	nodesMgr := nodesmanager.New(nodesmanager.Dependencies{Now: time.Now})
	nLink := nestlink.New(secretstest.New(), slog.New(slog.DiscardHandler))
	ndLink := link.New(secretstest.New(), slog.New(slog.DiscardHandler))

	cheapEng := enginetest.New(enginetest.Answer("DONE: ok"))
	withBoth, chatTools, err := buildExtraTools(cfg, records, identitytest.New(), nLink, ndLink, nodesMgr, nil, nil, cheapEng, nil)
	if err != nil {
		t.Fatalf("buildExtraTools(with nest+nodes) = %v", err)
	}
	if len(chatTools) != 2 {
		t.Fatalf("chatTools len = %d; want 2 (chat_action, send_file)", len(chatTools))
	}
	for _, want := range []string{
		"bash",
		"chat_action",
		"send_file",
		"manage_chats",
		"browser_tabs",
		"browser_snapshot",
		"browser_act",
		"screen_windows",
		"screen_snapshot",
		"screen_act",
		"ui_task",
	} {
		if !slices.ContainsFunc(withBoth, func(tl tools.Tool) bool { return tl.Name == want && !tl.Consequences }) {
			t.Fatalf("buildExtraTools(with nest+nodes) missing free tool %q: %+v", want, withBoth)
		}
	}

	withoutCheap, _, err := buildExtraTools(cfg, records, identitytest.New(), nLink, ndLink, nodesMgr, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("buildExtraTools(without cheapEng) = %v", err)
	}
	if slices.ContainsFunc(withoutCheap, func(tl tools.Tool) bool { return tl.Name == "ui_task" }) {
		t.Fatalf("buildExtraTools(without cheapEng) unexpectedly included ui_task")
	}

	withoutLinks, _, err := buildExtraTools(cfg, records, nil, nil, nil, nodesMgr, nil, nil, cheapEng, nil)
	if err != nil {
		t.Fatalf("buildExtraTools(without links) = %v", err)
	}
	for _, absent := range []string{
		"bash",
		"manage_chats",
		"browser_tabs",
		"browser_snapshot",
		"browser_act",
		"screen_windows",
		"screen_snapshot",
		"screen_act",
		"ui_task",
	} {
		if slices.ContainsFunc(withoutLinks, func(tl tools.Tool) bool { return tl.Name == absent }) {
			t.Fatalf("buildExtraTools(without links) unexpectedly included tool %q", absent)
		}
	}
}

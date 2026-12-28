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

	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/nest"
	nestlink "github.com/duq-ecosystem/duq/internal/nest/link"
	nodesmanager "github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tools"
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
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("nest daemon exit = %v, want nil", err)
	}
}

func TestBuildExtraToolsIncludesServerBashWhenNestPresent(t *testing.T) {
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
	lnk := nestlink.New(secretstest.New(), slog.New(slog.DiscardHandler))

	withNest, err := buildExtraTools(cfg, records, lnk, nodesMgr, nil, nil)
	if err != nil {
		t.Fatalf("buildExtraTools(with nest) = %v", err)
	}
	if !slices.ContainsFunc(withNest, func(tl tools.Tool) bool { return tl.Name == "bash" && !tl.Consequences }) {
		t.Fatalf("buildExtraTools(with nest) missing free bash tool: %+v", withNest)
	}

	withoutNest, err := buildExtraTools(cfg, records, nil, nodesMgr, nil, nil)
	if err != nil {
		t.Fatalf("buildExtraTools(without nest) = %v", err)
	}
	if slices.ContainsFunc(withoutNest, func(tl tools.Tool) bool { return tl.Name == "bash" }) {
		t.Fatalf("buildExtraTools(without nest) unexpectedly included bash tool")
	}
}

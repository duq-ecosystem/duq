package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// runtimeEngine returns the name of a registered engine adapter with a runtime.
func runtimeEngine(t *testing.T) string {
	t.Helper()
	return registeredEngine(t, "a runtime", func(adapter engine.Adapter) bool { return adapter.Runtime })
}

// providerEngine returns the name of a registered engine adapter without a runtime that calls a model provider at
// its address.
func providerEngine(t *testing.T) string {
	t.Helper()
	return registeredEngine(t, "no runtime and the address of a model provider", func(adapter engine.Adapter) bool {
		return !adapter.Runtime && adapter.Setup.URL != ""
	})
}

// registeredEngine returns the name of the first registered engine adapter that has what has reports, or fails
// naming what.
func registeredEngine(t *testing.T, what string, has func(engine.Adapter) bool) string {
	t.Helper()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if has(adapter) {
			return name
		}
	}
	t.Fatalf("no engine adapter has %s", what)
	return ""
}

// engineEnvironment is a valid configuration of duq engine whose runtime no test starts.
func engineEnvironment(t *testing.T) map[string]string {
	t.Helper()
	return with(runtimeEnvironment(t, runtimeEngine(t)), "DUQ_ENGINE_GRPC_ADDR", ":9091")
}

func TestExtraArgumentAfterEngine(t *testing.T) {
	t.Parallel()
	if r := runCore(t, "rev", nil, "engine", "extra"); r.code != 1 || r.stderr != "duq: unexpected argument: extra\n" {
		t.Errorf("exit code %d, stderr %q; want 1 and %q", r.code, r.stderr, "duq: unexpected argument: extra")
	}
}

func TestEngineNamesAMissingVariable(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"DUQ_ENGINE", "DUQ_ENGINE_COMMAND", "DUQ_ENGINE_DIR", "DUQ_ENGINE_TIMEOUT", "DUQ_ENGINE_GRPC_ADDR"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			if r := runCore(t, "rev", without(engineEnvironment(t), key), "engine"); r.code != 1 || !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 || !strings.Contains(r.stderr, key) {
				t.Errorf("exit code %d, stderr %q; want 1 and one line that names %s", r.code, r.stderr, key)
			}
		})
	}
}

func TestEngineRefusesAnUnknownEngineName(t *testing.T) {
	t.Parallel()
	if r := runCore(t, "rev", with(engineEnvironment(t), "DUQ_ENGINE", "nothing"), "engine"); r.code != 1 || !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 || !strings.Contains(r.stderr, "DUQ_ENGINE") {
		t.Errorf("exit code %d, stderr %q; want 1 and one line that names %s", r.code, r.stderr, "DUQ_ENGINE")
	}
}

func TestEngineRefusesAnEngineWithoutARuntime(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Runtime {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runCore(t, "rev", with(engineEnvironment(t), "DUQ_ENGINE", name), "engine")
			if r.code != 1 || r.stderr != "duq: DUQ_ENGINE: the engine "+name+" has no runtime\n" {
				t.Errorf("exit code %d, stderr %q; want 1 and %q", r.code, r.stderr, "duq: DUQ_ENGINE: the engine "+name+" has no runtime")
			}
		})
	}
}

func TestEngineRefusesARelativeEngineDirectory(t *testing.T) {
	t.Parallel()
	if r := runCore(t, "rev", with(engineEnvironment(t), "DUQ_ENGINE_DIR", "work"), "engine"); r.code != 1 || !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 || !strings.Contains(r.stderr, "DUQ_ENGINE_DIR") {
		t.Errorf("exit code %d, stderr %q; want 1 and one line that names %s", r.code, r.stderr, "DUQ_ENGINE_DIR")
	}
}

// servedOn returns what the core opens outside its process when duq engine listens on lis and its health check dials
// it.
func servedOn(t *testing.T, lis *bufconn.Listener) outside {
	t.Helper()
	open := closedOutside(t)
	open.engineListen = func(context.Context, string, string) (net.Listener, error) { return lis, nil }
	open.engineDial = func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }
	return open
}

func TestEngineHealthcheckOfAServingEngine(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	open := servedOn(t, lis)
	env := engineEnvironment(t)
	served := make(chan int, 1)
	serving := coreProgram(t, open, "", "rev", env)
	go func() { served <- run(serving, []string{"engine"}) }()

	r := runCoreWith(t, open, "rev", map[string]string{"DUQ_ENGINE_GRPC_ADDR": env["DUQ_ENGINE_GRPC_ADDR"]}, "engine", "healthcheck")

	if err := lis.Close(); err != nil {
		t.Error(err)
	}
	if code, stderr := <-served, read(t, serving.err.Name()); code != 1 || stderr != "duq: closed\n" {
		t.Errorf("the serving run exited with %d, stderr %q; want 1 and the end of its listener", code, stderr)
	}
	if r.code != 0 || r.stderr != "" {
		t.Errorf("the health check exited with %d, stderr %q; want 0 and nothing", r.code, r.stderr)
	}
}

func TestEngineHealthcheckOfAnEngineThatDoesNotServe(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	if err := lis.Close(); err != nil {
		t.Fatal(err)
	}
	r := runCoreWith(t, servedOn(t, lis), "rev", map[string]string{"DUQ_ENGINE_GRPC_ADDR": ":9091"}, "engine", "healthcheck")
	if r.code != 1 || !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 || !strings.Contains(r.stderr, "Unavailable") {
		t.Errorf("exit code %d, stderr %q; want 1 and one line that names %s", r.code, r.stderr, "Unavailable")
	}
}

func TestCoreNamesAMissingEngineAddress(t *testing.T) {
	t.Parallel()
	env := with(coreEnvironment(t), "DUQ_ENGINE", runtimeEngine(t))
	if r := runCore(t, "rev", without(env, "DUQ_ENGINE_ADDR")); r.code != 1 || !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 || !strings.Contains(r.stderr, "DUQ_ENGINE_ADDR") {
		t.Errorf("exit code %d, stderr %q; want 1 and one line that names %s", r.code, r.stderr, "DUQ_ENGINE_ADDR")
	}
}

// failingDatabase is what the core opens outside its process when its database cannot be opened: the run gets as far
// as the database and ends there.
func failingDatabase(t *testing.T) outside {
	t.Helper()
	open := closedOutside(t)
	open.database = func(context.Context, *pgxpool.Config) (database, error) {
		return database{}, errors.New("no database here")
	}
	return open
}

func TestCoreReadsNeitherTheRuntimesCommandNorItsDirectory(t *testing.T) {
	t.Parallel()
	env := without(without(with(coreEnvironment(t), "DUQ_ENGINE", runtimeEngine(t)), "DUQ_ENGINE_COMMAND"), "DUQ_ENGINE_DIR")
	if r := runCoreWith(t, failingDatabase(t), "rev", env); r.code != 1 || r.stderr != "duq: no database here\n" {
		t.Errorf("exit code %d, stderr %q; want 1 and %q", r.code, r.stderr, "duq: no database here")
	}
}

func TestACoreOnAnEngineWithoutARuntimeStartsWithoutTheRuntimesVariables(t *testing.T) {
	t.Parallel()
	env := with(with(coreEnvironment(t), "DUQ_ENGINE", providerEngine(t)), "DUQ_ENGINE_URL", "http://provider.invalid")
	r := runCoreWith(t, failingDatabase(t), "rev", without(without(env, "DUQ_ENGINE_COMMAND"), "DUQ_ENGINE_DIR"))
	if r.code != 1 || r.stderr != "duq: no database here\n" {
		t.Errorf("exit code %d, stderr %q; want 1 and the failure of the database", r.code, r.stderr)
	}
}

// answering is an engine.Engine of the test that answers every step with the text answer.
type answering string

func (a answering) Step(context.Context, engine.Request) (engine.Reply, error) {
	return engine.Reply{Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: string(a)}}}}, nil
}

func (answering) Close() error { return nil }

func TestTheCoresEngineOfARuntimeIsTheEngineServedAtItsAddress(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	enginev1.RegisterEngineServiceServer(srv, remote.NewServer(answering("served")))
	done := make(chan error, 1)
	go func() { done <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("Serve: %v", err)
		}
	})
	p := program{env: func(key string) (string, bool) {
		value, ok := map[string]string{"DUQ_ENGINE_ADDR": "engine:9091"}[key]
		return value, ok
	}, open: servedOn(t, lis)}
	e, err := p.readCoreEngine(runtimeEngine(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	eng, err := p.newEngine(e, secretstest.New())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := eng.Close(); err != nil {
			t.Error(err)
		}
	})
	reply, err := eng.Step(t.Context(), engine.Request{})
	if err != nil || reply.Message.Text() != "served" {
		t.Errorf("the step returned %q, %v; want the served engine's answer", reply.Message.Text(), err)
	}
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"testing"
	"testing/synctest"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	"github.com/duq-ecosystem/duq/internal/environment"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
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
	assertExit(t, runCore(t, "rev", nil, "engine", "extra"), 1, "duq: unexpected argument: extra")
}

func TestEngineNamesAMissingVariable(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"DUQ_ENGINE", "DUQ_ENGINE_COMMAND", "DUQ_ENGINE_DIR", "DUQ_ENGINE_TIMEOUT", "DUQ_ENGINE_GRPC_ADDR"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			assertOneLineError(t, runCore(t, "rev", without(engineEnvironment(t), key), "engine"), key)
		})
	}
}

func TestEngineRefusesAnUnknownEngineName(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(engineEnvironment(t), "DUQ_ENGINE", "nothing"), "engine"), "DUQ_ENGINE")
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
			assertExit(t, r, 1, "duq: DUQ_ENGINE: the engine "+name+" has no runtime")
		})
	}
}

func TestEngineRefusesARelativeEngineDirectory(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(engineEnvironment(t), "DUQ_ENGINE_DIR", "work"), "engine"), "DUQ_ENGINE_DIR")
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
	engine := coreProgram(t, open, "", "rev", env)
	go func() { served <- run(engine, []string{"engine"}) }()

	r := runCoreWith(t, open, "rev", map[string]string{"DUQ_ENGINE_GRPC_ADDR": env["DUQ_ENGINE_GRPC_ADDR"]}, "engine", "healthcheck")

	if err := lis.Close(); err != nil {
		t.Error(err)
	}
	<-served
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit code %d, stderr %q; want 0 and nothing", r.code, r.stderr)
	}
}

func TestEngineHealthcheckOfAnEngineThatDoesNotServe(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	if err := lis.Close(); err != nil {
		t.Fatal(err)
	}
	r := runCoreWith(t, servedOn(t, lis), "rev", map[string]string{"DUQ_ENGINE_GRPC_ADDR": ":9091"}, "engine", "healthcheck")
	assertOneLineError(t, r, "Unavailable")
}

func TestCoreNamesAMissingEngineAddress(t *testing.T) {
	t.Parallel()
	env := with(coreEnvironment(t), "DUQ_ENGINE", runtimeEngine(t))
	assertOneLineError(t, runCore(t, "rev", without(env, "DUQ_ENGINE_ADDR")), "DUQ_ENGINE_ADDR")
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
	assertExit(t, runCoreWith(t, failingDatabase(t), "rev", env), 1, "duq: no database here")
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
	newEngine, err := p.coreEngine(runtimeEngine(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	eng, err := newEngine(secretstest.New())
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

func TestTheRuntimeIsGivenThePathOfTheProgram(t *testing.T) {
	t.Parallel()
	env := with(runtimeEnvironment(t, runtimeEngine(t)), "PATH", "/runtime/bin")
	var cfg RuntimeConfig
	if err := environment.Parse(func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}, &cfg); err != nil {
		t.Fatal(err)
	}
	adapter, err := engineAdapter(cfg.Engine)
	if err != nil {
		t.Fatal(err)
	}
	engineCfg, err := cfg.engineConfig(adapter, slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	if engineCfg.Path != "/runtime/bin" {
		t.Errorf("the engine's configuration has the PATH %q, want %q", engineCfg.Path, "/runtime/bin")
	}
}

func TestTheCoresEngineWithoutARuntimeRunsInItsProcess(t *testing.T) {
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
			env := with(with(coreEnvironment(t), "DUQ_ENGINE", name), "DUQ_ENGINE_URL", "http://provider.invalid")
			p := program{env: func(key string) (string, bool) {
				value, ok := env[key]
				return value, ok
			}, open: closedOutside(t)}
			newEngine, err := p.coreEngine(name, slog.New(slog.DiscardHandler))
			if err != nil {
				t.Fatal(err)
			}
			eng, err := newEngine(secretstest.New())
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := eng.(remoteEngine); ok {
				t.Error("the core calls the engine through the engine port; want it built in the core's process")
			}
			if err := eng.Close(); err != nil {
				t.Error(err)
			}
		})
	}
}

// heldStep is an engine.Engine of the test whose step runs until release is closed, and whose Close closes closed.
type heldStep struct{ started, release, closed chan struct{} }

func (e heldStep) Step(context.Context, engine.Request) (engine.Reply, error) {
	close(e.started)
	<-e.release
	return engine.Reply{}, nil
}

func (e heldStep) Close() error {
	close(e.closed)
	return nil
}

func TestPipelineAStopWaitsForTheStep(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		lis := bufconn.Listen(1 << 20)
		eng := heldStep{started: make(chan struct{}), release: make(chan struct{}), closed: make(chan struct{})}
		ctx, stop := context.WithCancel(t.Context())
		served := make(chan error, 1)
		go func() { served <- serveOn(ctx, lis, eng) }()
		client, err := program{open: servedOn(t, lis)}.remoteEngine("engine:9091")
		if err != nil {
			t.Fatal(err)
		}
		stepped := make(chan error, 1)
		go func() {
			_, err := client.Step(t.Context(), engine.Request{})
			stepped <- err
		}()
		<-eng.started

		stop()
		synctest.Wait()

		select {
		case <-eng.closed:
			t.Error("the engine was closed while its step ran")
		default:
		}
		close(eng.release)
		if err := <-stepped; err == nil {
			t.Error("the step's call ended without an error, although the service stopped under it")
		}
		if err := errors.Join(<-served, client.Close()); err != nil {
			t.Error(err)
		}
	})
}

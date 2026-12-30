package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/models"
)

// runtimeEngine returns the name of a registered engine adapter with a runtime.
func runtimeEngine(t *testing.T) string {
	t.Helper()
	return registeredEngine(t, "a runtime", func(adapter engineadapter.Adapter) bool { return adapter.Runtime })
}

// providerEngine returns the name of a registered engine adapter without a runtime, which calls a model provider.
func providerEngine(t *testing.T) string {
	t.Helper()
	return registeredEngine(t, "no runtime", func(adapter engineadapter.Adapter) bool { return !adapter.Runtime })
}

// registeredEngine returns the name of the first registered engine adapter that has what has reports, or fails
// naming what.
func registeredEngine(t *testing.T, what string, has func(engineadapter.Adapter) bool) string {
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

func TestEngineNamesAMissingVariable(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"DUQ_ENGINE", "DUQ_ENGINE_COMMAND", "DUQ_ENGINE_DIR", "DUQ_ENGINE_TIMEOUT", "DUQ_ENGINE_GRPC_ADDR"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			r := runCore(t, "rev", without(engineEnvironment(t), key), "engine")
			if r.code != 1 || !strings.Contains(told(r), key) {
				t.Errorf("duq engine without %s left %+v; want 1 and one line of duq: naming it", key, r)
			}
		})
	}
}

func TestEngineRefusesAnUnknownEngineName(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", with(engineEnvironment(t), "DUQ_ENGINE", "nothing"), "engine")
	if r.code != 1 || !strings.Contains(told(r), "DUQ_ENGINE") {
		t.Errorf("duq engine with DUQ_ENGINE=nothing left %+v; want 1 and one line of duq: naming DUQ_ENGINE", r)
	}
}

// Pipeline: The runtime's command refuses an engine without a runtime.
// Pipeline: The service of the runtime refuses an engine without a runtime.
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
			if want := (ran{code: 1, stderr: "duq: DUQ_ENGINE: the engine " + name + " has no runtime\n"}); r != want {
				t.Errorf("duq engine with DUQ_ENGINE=%s left %+v; want %+v", name, r, want)
			}
		})
	}
}

// Native engine names the model of the configuration.
func TestEveryEngineIsConfiguredWithTheModelTheTableNamesForTheLevelDefault(t *testing.T) {
	t.Parallel()
	table, err := models.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := coreProgram(t, closedOutside(t), "", "rev", with(coreEnvironment(t), "DUQ_ENGINE_URL", "http://provider.invalid"))
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := p.engineConfig(namedEngine{name: name, adapter: adapter}, slog.New(slog.DiscardHandler))
		if want := table.Levels[models.Default][name]; err != nil || cfg.Model != want {
			t.Errorf("the configuration of the engine %s names the model %q, %v; want %q, nil", name, cfg.Model, err, want)
		}
	}
}

// Pipeline: A model without a window stops the core.
func TestAModelWithoutAWindowStopsTheCore(t *testing.T) {
	t.Parallel()
	table := models.Table{Levels: map[models.Level]map[string]string{models.Default: {"a": "m"}}}
	bounded := engineadapter.Adapter{RequestBytes: engineadapter.Window.RequestBytes}
	_, err := fits(table, namedEngine{name: "a", adapter: bounded})
	if want := `models.json: the model "m" of the engine adapter "a": no context window above the longest answer`; err == nil || err.Error() != want {
		t.Errorf("the measure of an engine whose model has no window: %v; want %s", err, want)
	}
}

// Pipeline: Core startup validates windows for all levels of native engine.
func TestFitsAllFailsWhenCheapOrStrongHasNoWindow(t *testing.T) {
	t.Parallel()
	for _, missing := range []models.Level{models.Cheap, models.Strong} {
		t.Run(string(missing), func(t *testing.T) {
			t.Parallel()
			levels := map[models.Level]map[string]string{
				models.Default: {"a": "m-default"},
				models.Cheap:   {"a": "m-cheap"},
				models.Strong:  {"a": "m-strong"},
			}
			windows := map[string]models.Window{
				"m-default": {Context: 1000, Output: 100},
				"m-cheap":   {Context: 1000, Output: 100},
				"m-strong":  {Context: 1000, Output: 100},
			}
			delete(windows, levels[missing]["a"])
			table := models.Table{Levels: levels, Windows: windows}
			bounded := engineadapter.Adapter{RequestBytes: engineadapter.Window.RequestBytes}
			_, err := fitsAll(table, namedEngine{name: "a", adapter: bounded})
			want := `models.json: the model "` + levels[missing]["a"] + `" of the engine adapter "a": no context window above the longest answer`
			if err == nil || err.Error() != want {
				t.Errorf("fitsAll with missing %s window = %v; want %s", missing, err, want)
			}
		})
	}
}

// Pipeline: The shipped table gives every engine its measure.
func TestTheShippedTableGivesEveryEngineItsMeasure(t *testing.T) {
	t.Parallel()
	table, err := models.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if measure, err := fits(table, namedEngine{name: name, adapter: adapter}); err != nil || measure == nil {
			t.Errorf("the measure of the engine %s: %v; want one", name, err)
		}
	}
}

func TestEngineRefusesARelativeEngineDirectory(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", with(engineEnvironment(t), "DUQ_ENGINE_DIR", "work"), "engine")
	if r.code != 1 || !strings.Contains(told(r), "DUQ_ENGINE_DIR") {
		t.Errorf("duq engine with DUQ_ENGINE_DIR=work left %+v; want 1 and one line of duq: naming DUQ_ENGINE_DIR", r)
	}
}

// servedOn returns what the program opens outside its process when a service listens on lis and its health check dials
// it.
func servedOn(t *testing.T, lis *bufconn.Listener) outside {
	t.Helper()
	open := closedOutside(t)
	open.listen = func(context.Context, string) (net.Listener, error) { return lis, nil }
	open.serviceDial = func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }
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
		t.Errorf("duq engine exited with %d, stderr %q; want 1 and the end of its listener", code, stderr)
	}
	if r.code != 0 || r.stderr != "" {
		t.Errorf("duq engine healthcheck exited with %d, stderr %q; want 0 and nothing", r.code, r.stderr)
	}
}

func TestEngineHealthcheckOfAnEngineThatDoesNotServe(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	if err := lis.Close(); err != nil {
		t.Fatal(err)
	}
	r := runCoreWith(t, servedOn(t, lis), "rev", map[string]string{"DUQ_ENGINE_GRPC_ADDR": ":9091"}, "engine", "healthcheck")
	if r.code != 1 || !strings.Contains(told(r), "Unavailable") {
		t.Errorf("duq engine healthcheck of a closed listener left %+v; want 1 and one line of duq: naming Unavailable", r)
	}
}

// failingDatabase is what the core opens outside its process when its database cannot be opened: the run gets as far
// as the database and ends there.
func failingDatabase(t *testing.T) outside {
	t.Helper()
	open := closedOutside(t)
	open.database = func(context.Context, string, string) (database, error) {
		return database{}, errors.New("no database here")
	}
	return open
}

func TestCoreReadsNeitherTheRuntimesCommandNorItsDirectory(t *testing.T) {
	t.Parallel()
	env := without(without(with(coreEnvironment(t), "DUQ_ENGINE", runtimeEngine(t)), "DUQ_ENGINE_COMMAND"), "DUQ_ENGINE_DIR")
	if r, want := runCoreWith(t, failingDatabase(t), "rev", env), (ran{code: 1, stderr: "duq: no database here\n"}); r != want {
		t.Errorf("duq on an engine with a runtime, without its command and directory, left %+v; want %+v", r, want)
	}
}

// Pipeline: The native adapter is given no place of a runtime.
// Pipeline: A core on an engine without a runtime starts without the runtime's variables.
func TestACoreOnAnEngineWithoutARuntimeStartsWithoutTheRuntimesVariables(t *testing.T) {
	t.Parallel()
	env := with(with(coreEnvironment(t), "DUQ_ENGINE", providerEngine(t)), "DUQ_ENGINE_URL", "http://provider.invalid")
	r := runCoreWith(t, failingDatabase(t), "rev", without(without(env, "DUQ_ENGINE_COMMAND"), "DUQ_ENGINE_DIR"))
	if want := (ran{code: 1, stderr: "duq: no database here\n"}); r != want {
		t.Errorf("duq on an engine without a runtime, without its command and directory, left %+v; want %+v", r, want)
	}
}

// Pipeline: An address the service cannot listen at is named.
func TestEngineNamesAnAddressItCannotListenAt(t *testing.T) {
	t.Parallel()
	open := closedOutside(t)
	open.listen = func(context.Context, string) (net.Listener, error) { return nil, errors.New("address in use") }
	r := runCoreWith(t, open, "rev", engineEnvironment(t), "engine")
	if want := (ran{code: 1, stderr: "duq: DUQ_ENGINE_GRPC_ADDR: address in use\n"}); r != want {
		t.Errorf("duq engine at an address it cannot listen at left %+v; want %+v", r, want)
	}
}

func TestPipelineAServiceStoppedBeforeItServesEndsWithoutAnError(t *testing.T) {
	t.Parallel()
	stopped, stop := context.WithCancel(t.Context())
	stop()
	lis := &idle{closed: make(chan struct{})}
	open := closedOutside(t)
	open.listen = func(context.Context, string) (net.Listener, error) { return lis, nil }

	if err := coreProgram(t, open, "", "rev", engineEnvironment(t)).run(stopped, []string{"engine"}); err != nil {
		t.Errorf("duq engine stopped before it served ended with %v; want no error", err)
	}
	<-lis.closed
}

func TestPipelineAServiceWhoseListenerFailsEndsWithItsError(t *testing.T) {
	t.Parallel()
	lis := &idle{broken: make(chan error, 1), closed: make(chan struct{})}
	lis.broken <- errors.New("broken")
	open := closedOutside(t)
	open.listen = func(context.Context, string) (net.Listener, error) { return lis, nil }

	r := runCoreWith(t, open, "rev", engineEnvironment(t), "engine")

	if want := (ran{code: 1, stderr: "duq: broken\n"}); r != want {
		t.Errorf("duq engine whose listener failed left %+v; want %+v", r, want)
	}
}

type blockingEngine struct {
	entered      chan struct{}
	release      chan struct{}
	stepReturned *atomic.Bool
}

func (b blockingEngine) Step(context.Context, engine.Request) (engine.Reply, error) {
	close(b.entered)
	<-b.release
	b.stepReturned.Store(true)
	return engine.Reply{}, nil
}

func (blockingEngine) Close() error { return nil }

// Pipeline: A stop waits for the step.
func TestPipelineAStopWaitsForTheStep(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	var stepReturned atomic.Bool
	var closedAfterStep atomic.Bool
	eng := blockingEngine{entered: entered, release: release, stepReturned: &stepReturned}
	lis := bufconn.Listen(1 << 20)
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		defer func() {
			closedAfterStep.Store(stepReturned.Load())
			if err := eng.Close(); err != nil {
				t.Errorf("eng.Close() = %v; want nil", err)
			}
		}()
		served <- serveUntil(ctx, lis, func(s *grpc.Server) {
			enginev2.RegisterEngineServiceServer(s, remote.NewServer(eng))
		})
	}()
	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("conn.Close() = %v; want nil", err)
		}
	})
	stepDone := make(chan error, 1)
	go func() {
		_, err := remote.NewClient(conn, 30*time.Second).Step(t.Context(), engine.Request{})
		stepDone <- err
	}()
	<-entered
	stop()
	close(release)
	if err := <-served; err != nil {
		t.Errorf("serveUntil = %v; want nil", err)
	}
	if err := <-stepDone; err != nil && !errors.Is(err, engine.ErrUnreachable) {
		t.Errorf("Step = %v; want nil or %v", err, engine.ErrUnreachable)
	}
	if !closedAfterStep.Load() {
		t.Error("the engine was closed before the running step returned; want close after the step")
	}
}

func TestServeUntilPermitsKeepaliveWithoutStream(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		served <- serveUntil(ctx, lis, func(*grpc.Server) {})
	}()
	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             5 * time.Second,
			PermitWithoutStream: true,
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("conn.Close() = %v; want nil", err)
		}
	})
	resp, err := grpc_health_v1.NewHealthClient(conn).Check(t.Context(), &grpc_health_v1.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Health.Check() = %v; want nil", err)
	}
	if resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("Health.Check() status = %v; want SERVING", resp.GetStatus())
	}
	stop()
	if err := <-served; err != nil {
		t.Errorf("serveUntil = %v; want nil", err)
	}
}

func TestLevelSlots(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		level models.Level
		want  []string
	}{
		{level: models.Default, want: []string{""}},
		{level: models.Cheap, want: []string{"cheap", "cheap-2", "cheap-3"}},
		{level: models.Strong, want: []string{"strong"}},
	} {
		t.Run(string(tc.level), func(t *testing.T) {
			t.Parallel()
			if got := levelSlots(tc.level); !slices.Equal(got, tc.want) {
				t.Errorf("levelSlots(%q) = %v; want %v", tc.level, got, tc.want)
			}
		})
	}
}

type slotStubEngine struct {
	slot    string
	onStep  func(context.Context, string, engine.Request) (engine.Reply, error)
	closed  atomic.Int32
	running atomic.Int32
}

func (s *slotStubEngine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	s.running.Add(1)
	defer s.running.Add(-1)
	return s.onStep(ctx, s.slot, req)
}

func (s *slotStubEngine) Close() error {
	s.closed.Add(1)
	return nil
}

func TestServeEngineServesConcurrentCheapStepsAcrossBothSlotsAndClosesAllOnShutdown(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	open := servedOn(t, lis)
	env := engineEnvironment(t)
	name := runtimeEngine(t)

	cheapEntered := make(chan struct{})
	releaseCheap := make(chan struct{})

	var mu sync.Mutex
	var builtSlots []string
	var built []*slotStubEngine

	fakeAdapter := engineadapter.Adapter{
		Runtime:     true,
		Credentials: true,
		New: func(cfg engineadapter.Config) engine.Engine {
			stub := &slotStubEngine{
				slot: cfg.Slot,
				onStep: func(ctx context.Context, slot string, req engine.Request) (engine.Reply, error) {
					if slot == "cheap" && req.System == "ui_task" {
						close(cheapEntered)
						select {
						case <-releaseCheap:
						case <-ctx.Done():
							return engine.Reply{}, ctx.Err()
						}
					}
					return engine.Reply{
						Message: dialog.TextMessage(dialog.Assistant, slot+":"+req.System),
						Session: slot,
					}, nil
				},
			}
			mu.Lock()
			builtSlots = append(builtSlots, cfg.Slot)
			built = append(built, stub)
			mu.Unlock()
			return stub
		},
	}

	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	p := coreProgram(t, open, "", "rev", env)
	go func() {
		served <- p.serveNamedEngine(ctx, env["DUQ_ENGINE_GRPC_ADDR"], namedEngine{name: name, adapter: fakeAdapter})
	}()

	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("conn.Close() = %v; want nil", err)
		}
	})

	cheapClient := remote.NewLevelClient(conn, models.Cheap, 30*time.Second)

	type stepOutcome struct {
		reply engine.Reply
		err   error
	}
	uiDone := make(chan stepOutcome, 1)
	go func() {
		reply, err := cheapClient.Step(t.Context(), engine.Request{System: "ui_task"})
		uiDone <- stepOutcome{reply: reply, err: err}
	}()

	<-cheapEntered

	voiceReply, err := cheapClient.Step(t.Context(), engine.Request{System: "talker"})
	if err != nil || voiceReply.Session != "cheap-2" || voiceReply.Message.Text() != "cheap-2:talker" {
		t.Fatalf("concurrent cheap Step(talker) = (%+v, %v); want cheap-2:talker, nil", voiceReply, err)
	}

	close(releaseCheap)
	uiOut := <-uiDone
	if uiOut.err != nil || uiOut.reply.Session != "cheap" || uiOut.reply.Message.Text() != "cheap:ui_task" {
		t.Fatalf("cheap Step(ui_task) = (%+v, %v); want cheap:ui_task, nil", uiOut.reply, uiOut.err)
	}

	stop()
	if err := <-served; err != nil {
		t.Fatalf("serveNamedEngine = %v; want nil", err)
	}

	mu.Lock()
	gotSlots := slices.Clone(builtSlots)
	gotBuilt := slices.Clone(built)
	mu.Unlock()

	wantSlots := []string{"", "cheap", "cheap-2", "cheap-3", "strong"}
	if !slices.Equal(gotSlots, wantSlots) {
		t.Errorf("built engine slots = %v; want %v", gotSlots, wantSlots)
	}
	for _, stub := range gotBuilt {
		if closed := stub.closed.Load(); closed != 1 {
			t.Errorf("slot %q closed count = %d; want 1", stub.slot, closed)
		}
	}
}

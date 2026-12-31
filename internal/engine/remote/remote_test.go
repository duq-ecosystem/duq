package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	grpchealth "google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// client returns a Client of a Server that serves e, joined by bufconn.
func client(t *testing.T, e engine.Engine) *Client {
	t.Helper()
	return NewClient(connect(t, serve(t, NewServer(e))), 30*time.Second)
}

// serve serves the engine service server and health server on a listener of the test's process until the test ends.
func serve(t *testing.T, server enginev2.EngineServiceServer, options ...grpc.ServerOption) *bufconn.Listener {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(options...)
	enginev2.RegisterEngineServiceServer(srv, server)
	grpc_health_v1.RegisterHealthServer(srv, grpchealth.NewServer())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("Serve: %v", err)
		}
	})
	return lis
}

// connect returns a connection to the server behind lis.
func connect(t *testing.T, lis *bufconn.Listener) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return conn
}

func TestStepReturnsTheReplyOfTheServedEngine(t *testing.T) {
	t.Parallel()
	sent := engine.Request{
		System:  "system",
		Summary: "summary",
		Messages: []dialog.Message{
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}},
			{Role: dialog.Assistant, Parts: []dialog.Part{
				{Type: dialog.Reasoning, Content: "thinking"},
				{Type: dialog.ToolCall, ID: "c1", Name: "ping", Arguments: json.RawMessage(`{"x":1}`)},
				{Type: dialog.ToolResponse, ID: "c1", Name: "ping", Content: "boom", IsError: true},
				{Type: dialog.Text, Content: "hi"},
			}},
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "how are you"}}},
		},
		Session: "session-1",
	}
	want := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
			{Type: dialog.Reasoning, Content: "a thought"},
			{Type: dialog.ToolCall, ID: "c2", Name: "ping", Arguments: json.RawMessage(`{"x":2}`)},
			{Type: dialog.ToolResponse, ID: "c2", Name: "ping", Content: "ok"},
			{Type: dialog.Text, Content: "fine"},
		}},
		Usage:   dialog.Usage{InputTokens: 10, OutputTokens: 2, CacheReadInputTokens: 7},
		Session: "session-2",
	}
	received := make(chan engine.Request, 1)
	c := client(t, enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		req.Watch, req.Joining = nil, nil
		received <- req
		return want, nil
	}))

	got, err := c.Step(t.Context(), sent)
	if err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step(req) = %+v; want %+v", got, want)
	}
	if req := <-received; !reflect.DeepEqual(req, sent) {
		t.Errorf("Step(sent) gave the served engine %+v; want %+v", req, sent)
	}
}

func TestUsageWireRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		in   dialog.Usage
	}{
		{name: "zero", in: dialog.Usage{}},
		{name: "unavailable", in: dialog.Usage{UsageState: dialog.UsageUnavailable}},
		{name: "all_fields", in: dialog.Usage{
			InputTokens:              1200,
			OutputTokens:             340,
			CacheReadInputTokens:     700,
			CacheCreationInputTokens: 250,
			ReasoningOutputTokens:    120,
		}},
		{name: "unavailable_with_state_only", in: dialog.Usage{CacheCreationInputTokens: 10, ReasoningOutputTokens: 5, UsageState: dialog.UsageUnavailable}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			want := engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok"), Usage: tc.in, Session: "s1", Joined: 2}
			if got := fromReply(toReply(want)); !reflect.DeepEqual(got, want) {
				t.Errorf("fromReply(toReply(%+v)) = %+v; want %+v", want, got, want)
			}
			c := client(t, enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
				return want, nil
			}))
			got, err := c.Step(t.Context(), engine.Request{})
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("Step() = %+v, %v; want %+v, nil", got, err, want)
			}
		})
	}
	if got := fromReply(&enginev2.Reply{}).Usage; got != (dialog.Usage{UsageState: dialog.UsageUnavailable}) {
		t.Errorf("fromReply(empty).Usage = %+v; want unavailable", got)
	}
	if got := fromUsage(nil); got != (dialog.Usage{UsageState: dialog.UsageUnavailable}) {
		t.Errorf("fromUsage(nil) = %+v; want unavailable", got)
	}
}

func TestFailureCarriesPartialUsage(t *testing.T) {
	t.Parallel()
	boom := errors.New("failed mid-step")
	for _, tc := range []struct {
		name  string
		usage dialog.Usage
	}{
		{name: "partial_tokens", usage: dialog.Usage{
			InputTokens: 500, OutputTokens: 90, CacheReadInputTokens: 300, CacheCreationInputTokens: 80, ReasoningOutputTokens: 40,
		}},
		{name: "unavailable", usage: dialog.Usage{UsageState: dialog.UsageUnavailable}},
		{name: "explicit_zero", usage: dialog.Usage{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := client(t, enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
				return engine.Reply{Usage: tc.usage}, boom
			}))
			reply, err := c.Step(t.Context(), engine.Request{})
			if err == nil || err.Error() != boom.Error() || reply.Usage != tc.usage {
				t.Errorf("Step() = %+v, %v; want usage %+v and %q", reply, err, tc.usage, boom.Error())
			}
		})
	}
}

// Pipeline: A step through the service keeps the engine's contract: the second of two reported messages arrives last.
func TestTheLastReportedMessageAlwaysArrives(t *testing.T) {
	t.Parallel()
	thinking := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Reasoning, Content: "thinking"}}}
	writing := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
		{Type: dialog.Reasoning, Content: "thinking"}, {Type: dialog.Text, Content: "hel"},
	}}
	want := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}},
		Usage:   dialog.Usage{InputTokens: 3, OutputTokens: 1},
	}
	c := client(t, enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		req.Watch(thinking)
		req.Watch(writing)
		return want, nil
	}))

	var watched []dialog.Message
	got, err := c.Step(t.Context(), engine.Request{
		Messages: []dialog.Message{{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hi"}}}},
		Watch:    func(m dialog.Message) { watched = append(watched, m) },
	})
	if err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	if len(watched) == 0 || !reflect.DeepEqual(watched[len(watched)-1], writing) {
		t.Errorf("Step(req) reported %+v; want %+v last", watched, writing)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step(req) = %+v; want %+v", got, want)
	}
}

func TestStepWithoutWatchIgnoresWhatTheEngineReports(t *testing.T) {
	t.Parallel()
	want := engine.Reply{Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}}}
	c := client(t, enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		req.Watch(want.Message)
		return want, nil
	}))

	got, err := c.Step(t.Context(), engine.Request{})
	if err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step(req) = %+v; want %+v", got, want)
	}
}

// Pipeline: A failure of the served engine keeps its text.
func TestAFailureOfTheServedEngineKeepsItsText(t *testing.T) {
	t.Parallel()
	for _, failed := range []error{
		engine.ErrSignedOut, engine.ErrNoText, engine.ErrCutOff, engine.ErrRefused, engine.ErrTimeout, engine.ErrNoUsage,
		engine.ErrUnreachable, fmt.Errorf("%w The runtime said: quota exceeded", engine.ErrNoUsage),
		errors.New("example: the runtime exited with status 2"),
	} {
		t.Run(failed.Error(), func(t *testing.T) {
			t.Parallel()
			c := client(t, enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
				return engine.Reply{}, failed
			}))
			if _, err := c.Step(t.Context(), engine.Request{}); err == nil || err.Error() != failed.Error() {
				t.Errorf("Step(req) = %v; want the text %q", err, failed.Error())
			}
		})
	}
}

// Pipeline: A cancelled step is cancelled in the served engine.
func TestCancelledStepIsCancelledInTheServedEngine(t *testing.T) {
	t.Parallel()
	entered := make(chan struct{})
	cancelled := make(chan struct{})
	c := client(t, enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		return engine.Reply{}, ctx.Err()
	}))
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		_, err := c.Step(ctx, engine.Request{})
		result <- err
	}()

	<-entered
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("Step(req) after cancel() = %v; want %v", err, context.Canceled)
	}
	<-cancelled
}

// Pipeline: A step waits for the end of a cancelled one.
func TestAStepWaitsForTheEndOfACancelledOne(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		steps, release := make(chan string, 2), make(chan struct{})
		c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			steps <- req.System
			if req.System == "cancelled" {
				<-ctx.Done()
				<-release
				return engine.Reply{}, ctx.Err()
			}
			return engine.Reply{Session: req.System}, nil
		}))
		ctx, cancel := context.WithCancel(t.Context())
		first := make(chan error, 1)
		go func() {
			_, err := c.Step(ctx, engine.Request{System: "cancelled"})
			first <- err
		}()
		if got := <-steps; got != "cancelled" {
			t.Fatalf("the engine was given the step %q; want %q", got, "cancelled")
		}
		cancel()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Errorf("Step(cancelled) = %v; want %v", err, context.Canceled)
		}
		next := make(chan error, 1)
		var got engine.Reply
		go func() {
			var err error
			got, err = c.Step(t.Context(), engine.Request{System: "next"})
			next <- err
		}()

		synctest.Wait()
		if len(steps) != 0 {
			t.Error("the engine was given the next step before the cancelled one ended; want it to wait")
		}
		close(release)

		if err := <-next; err != nil || got.Session != "next" {
			t.Errorf("Step(next) = %+v, %v; want the reply of the session %q, nil", got, err, "next")
		}
	})
}

// Pipeline: A step waits until the engine's service serves.
func TestAStepWaitsUntilTheEnginesServiceServes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		lis := serve(t, NewServer(enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
			return engine.Reply{Session: "served"}, nil
		})))
		refused := false
		conn, err := grpc.NewClient("passthrough:///engine",
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
				if !refused {
					refused = true
					return nil, errors.New("connection refused")
				}
				return lis.DialContext(ctx)
			}),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatalf("grpc.NewClient: %v", err)
		}
		c := NewClient(conn, 30*time.Second)

		got, err := c.Step(t.Context(), engine.Request{})
		if err != nil || got.Session != "served" || !refused {
			t.Errorf("Step(req) = %+v, %v after a refused connection (%t); want the reply of the session served, nil", got, err, refused)
		}
		if err := c.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
}

// Pipeline: The stop of the engine's service during a step cuts the step.
func TestTheStopOfTheEnginesServiceDuringAStepCutsTheStep(t *testing.T) {
	t.Parallel()
	entered := make(chan struct{})
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	grpc_health_v1.RegisterHealthServer(srv, grpchealth.NewServer())
	enginev2.RegisterEngineServiceServer(srv, NewServer(enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		close(entered)
		<-ctx.Done()
		return engine.Reply{}, ctx.Err()
	})))
	served := make(chan error, 1)
	go func() { served <- srv.Serve(lis) }()
	c := NewClient(connect(t, lis), 30*time.Second)
	result := make(chan error, 1)
	go func() {
		_, err := c.Step(t.Context(), engine.Request{})
		result <- err
	}()

	<-entered
	srv.Stop()
	if err := <-result; !errors.Is(err, engine.ErrUnreachable) {
		t.Errorf("Step(req) of a service stopped during it = %v; want %v", err, engine.ErrUnreachable)
	}
	if err := <-served; err != nil {
		t.Errorf("Serve: %v", err)
	}
}

// Pipeline: Each tool call of a served step returns the result of its own tool.
// Pipeline: The caller's provider is given one tool call at a time.
// Pipeline: Remote engine forwards tool listings and tool calls over gRPC.
func TestForwardsToolListingsAndCalls(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	pingTool := tools.Tool{
		Name:        "ping",
		Description: "Checks reachability.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"x":{"type":"integer"}}}`),
	}
	failTool := tools.Tool{
		Name:        "boom",
		Description: "Returns a tool error.",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}
	provider.Add(pingTool, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "pong:" + string(args)}, nil
	})
	provider.Add(failTool, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "failed", IsError: true}, nil
	})
	want := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "done"}}},
		Usage:   dialog.Usage{InputTokens: 5, OutputTokens: 3},
	}
	var gotList []tools.Tool
	var gotPing, gotFail tools.Result
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if req.Tools == nil {
			return engine.Reply{}, errors.New("req.Tools is nil")
		}
		var err error
		gotList, err = req.Tools.List(ctx)
		if err != nil {
			return engine.Reply{}, err
		}
		gotPing, err = req.Tools.Call(ctx, "ping", json.RawMessage(`{"x":1}`))
		if err != nil {
			return engine.Reply{}, err
		}
		gotFail, err = req.Tools.Call(ctx, "boom", json.RawMessage(`{}`))
		if err != nil {
			return engine.Reply{}, err
		}
		return want, nil
	}))

	got, err := c.Step(t.Context(), engine.Request{
		Messages: []dialog.Message{{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "ping"}}}},
		Tools:    provider,
	})
	if err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step(req) = %+v; want %+v", got, want)
	}
	wantList := []tools.Tool{pingTool, failTool}
	for i := range gotList {
		gotList[i].Call = nil
	}
	if !reflect.DeepEqual(gotList, wantList) {
		t.Errorf("List() in the served engine = %+v; want %+v", gotList, wantList)
	}
	if !gotPing.Equal(tools.Result{Content: `pong:{"x":1}`}) {
		t.Errorf("Call(ping) in the served engine = %+v; want %+v", gotPing, tools.Result{Content: `pong:{"x":1}`})
	}
	if !gotFail.Equal(tools.Result{Content: "failed", IsError: true}) {
		t.Errorf("Call(boom) in the served engine = %+v; want %+v", gotFail, tools.Result{Content: "failed", IsError: true})
	}
	wantCalls := []toolstest.Call{
		{Name: "ping", Arguments: json.RawMessage(`{"x":1}`)},
		{Name: "boom", Arguments: json.RawMessage(`{}`)},
	}
	if calls := provider.Calls(); !reflect.DeepEqual(calls, wantCalls) {
		t.Errorf("the provider was called %+v; want %+v", calls, wantCalls)
	}
}

func TestToolCallErrorFailsStepAndCancelsServedEngine(t *testing.T) {
	t.Parallel()
	boom := errors.New("journal append failed")
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "ping"}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{}, boom
	})
	serverErr := make(chan error, 1)
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "ping", json.RawMessage(`{}`))
		serverErr <- err
		return engine.Reply{}, err
	}))

	_, err := c.Step(t.Context(), engine.Request{Tools: provider})
	if !errors.Is(err, boom) {
		t.Errorf("Step(req) = %v; want %v", err, boom)
	}
	if sErr := <-serverErr; !errors.Is(sErr, context.Canceled) {
		t.Errorf("Call(ping) in the served engine = %v; want %v", sErr, context.Canceled)
	}
}

// A step through the client that fails once its context has ended returns the error of the context.
func TestAStepThroughTheClientThatFailsOnceItsContextHasEndedIsStopped(t *testing.T) {
	t.Parallel()
	caller, stop := context.WithCancel(t.Context())
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "ping"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		stop()
		return tools.Result{}, errors.New("journal append failed")
	})
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "ping", json.RawMessage(`{}`))
		return engine.Reply{}, err
	}))

	if _, err := c.Step(caller, engine.Request{Tools: provider}); !errors.Is(err, context.Canceled) {
		t.Errorf("Step(req) whose tool failed once the caller had stopped = %v; want %v", err, context.Canceled)
	}
}

// toolCallServer starts every Run with the tool call call and serves it until the client ends it.
type toolCallServer struct {
	enginev2.UnimplementedEngineServiceServer
	call *enginev2.ToolCall
}

func (s toolCallServer) Run(stream grpc.BidiStreamingServer[enginev2.RunRequest, enginev2.RunResponse]) error {
	if _, err := stream.Recv(); err != nil {
		return err
	}
	if err := stream.Send(&enginev2.RunResponse{
		Event: &enginev2.RunResponse_ToolCall{ToolCall: s.call},
	}); err != nil {
		return err
	}
	_, err := stream.Recv()
	return err
}

// Pipeline: A tool call with no tool offered ends the call.
func TestAToolCallWithNoToolOfferedEndsTheCall(t *testing.T) {
	t.Parallel()
	c := NewClient(connect(t, serve(t, toolCallServer{
		call: &enginev2.ToolCall{Id: "tc-1", Name: "ping", Arguments: []byte(`{}`)},
	})), 30*time.Second)

	_, err := c.Step(t.Context(), engine.Request{})
	if err == nil || !strings.Contains(err.Error(), `"ping"`) {
		t.Errorf("Step(req) = %v; want an error that names the tool %q", err, "ping")
	}
}

type failingListProvider struct {
	err error
}

func (p failingListProvider) List(context.Context) ([]tools.Tool, error) {
	return nil, p.err
}

func (p failingListProvider) Call(context.Context, string, json.RawMessage) (tools.Result, error) {
	return tools.Result{}, errors.New("unexpected call")
}

func TestToolListErrorFailsStep(t *testing.T) {
	t.Parallel()
	boom := errors.New("cannot list tools")
	c := client(t, enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
		t.Error("Step called the served engine; want no call when List fails")
		return engine.Reply{}, nil
	}))

	_, err := c.Step(t.Context(), engine.Request{Tools: failingListProvider{err: boom}})
	if !errors.Is(err, boom) {
		t.Errorf("Step(req) = %v; want %v", err, boom)
	}
}

func TestCancelledStepDuringToolCallCancelsBothSides(t *testing.T) {
	t.Parallel()
	inTool := make(chan struct{})
	toolErr := make(chan error, 1)
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "wait"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
		close(inTool)
		<-ctx.Done()
		toolErr <- ctx.Err()
		return tools.Result{}, ctx.Err()
	})
	serverErr := make(chan error, 1)
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "wait", json.RawMessage(`{}`))
		serverErr <- err
		return engine.Reply{}, err
	}))

	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		_, err := c.Step(ctx, engine.Request{Tools: provider})
		result <- err
	}()

	<-inTool
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("Step(req) after cancel() = %v; want %v", err, context.Canceled)
	}
	if err := <-toolErr; !errors.Is(err, context.Canceled) {
		t.Errorf("Call(wait) in the provider ended with %v; want %v", err, context.Canceled)
	}
	if err := <-serverErr; !errors.Is(err, context.Canceled) {
		t.Errorf("Call(wait) in the served engine = %v; want %v", err, context.Canceled)
	}
}

func TestToolCallsAreAnsweredWhileMessagesAreReported(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "ping"}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: string(args)}, nil
	})
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 5 {
				req.Watch(dialog.Message{
					Role:  dialog.Assistant,
					Parts: []dialog.Part{{Type: dialog.Reasoning, Content: fmt.Sprintf("step %d", i)}},
				})
			}
		}()
		for i := range 5 {
			res, err := req.Tools.Call(ctx, "ping", json.RawMessage(fmt.Sprintf(`{"i":%d}`, i)))
			if err != nil {
				wg.Wait()
				return engine.Reply{}, err
			}
			want := fmt.Sprintf(`{"i":%d}`, i)
			if res.Content != want {
				wg.Wait()
				return engine.Reply{}, fmt.Errorf("got %q; want %q", res.Content, want)
			}
		}
		wg.Wait()
		return engine.Reply{
			Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "ok"}}},
		}, nil
	}))

	var watched []string
	reply, err := c.Step(t.Context(), engine.Request{
		Tools: provider,
		Watch: func(m dialog.Message) { watched = append(watched, m.Parts[0].Content) },
	})
	if err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	if reply.Message.Text() != "ok" {
		t.Errorf("Step(req) = the text %q; want %q", reply.Message.Text(), "ok")
	}
	if len(watched) == 0 || watched[len(watched)-1] != "step 4" {
		t.Errorf("Step(req) reported %q; want \"step 4\" last", watched)
	}
}

func TestWatchDoesNotBlockTheServedEngine(t *testing.T) {
	t.Parallel()
	reported := make(chan struct{})
	large := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: strings.Repeat("a", 1<<20)}}}
	want := engine.Reply{Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "done"}}}}
	c := client(t, enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		for range 16 {
			req.Watch(large)
		}
		close(reported)
		return want, nil
	}))
	got, err := c.Step(t.Context(), engine.Request{Watch: func(dialog.Message) { <-reported }})
	if err != nil {
		t.Fatalf("Step(req) = %v; want nil", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Step(req) = %+v; want %+v", got, want)
	}
}

// Pipeline: A provider that lists no tool offers none to the served engine.
func TestAProviderThatListsNoToolOffersNoneToTheServedEngine(t *testing.T) {
	t.Parallel()
	offered := make(chan bool, 1)
	c := client(t, enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		offered <- req.Tools != nil
		return engine.Reply{}, nil
	}))
	if _, err := c.Step(t.Context(), engine.Request{Tools: toolstest.New()}); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if <-offered {
		t.Error("Step(req) offered the served engine a provider; want none")
	}
}

// Pipeline: A tool result nobody waits for ends the step.
func TestAToolResultNoCallWaitsForEndsTheToolCalls(t *testing.T) {
	t.Parallel()
	called := make(chan error, 1)
	lis := serve(t, NewServer(enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "ping", json.RawMessage(`{}`))
		called <- err
		return engine.Reply{}, err
	})))
	stream, err := enginev2.NewEngineServiceClient(connect(t, lis)).Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, event := range []*enginev2.RunRequest{
		{Event: &enginev2.RunRequest_Start{Start: &enginev2.RunStart{Tools: []*enginev2.Tool{{Name: "ping"}}}}},
		{Event: &enginev2.RunRequest_ToolResult{ToolResult: &enginev2.ToolResult{Id: "9"}}},
	} {
		if err := stream.Send(event); err != nil {
			t.Fatalf("Send(%v): %v", event, err)
		}
	}
	if err := <-called; status.Code(err) != codes.InvalidArgument {
		t.Errorf("Call(ping) in the served engine = %v; want the code InvalidArgument", err)
	}
	for {
		if _, err := stream.Recv(); err != nil {
			if status.Code(err) != codes.InvalidArgument {
				t.Errorf("Recv() = %v; want the stream ended with the code InvalidArgument", err)
			}
			return
		}
	}
}

// Pipeline: A tool result above gRPC's bound fails the step by name.
func TestAToolResultAboveGRPCsBoundFailsTheStepByName(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: strings.Repeat("a", 5<<20)}, nil
	})
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "read_note", json.RawMessage(`{}`))
		return engine.Reply{}, err
	}))
	_, err := c.Step(t.Context(), engine.Request{Tools: provider})
	if err == nil || !strings.Contains(err.Error(), "larger than max") || !strings.Contains(err.Error(), "4194304") {
		t.Errorf("Step(req) with a result of 5 MiB = %v; want an error that names the size larger than max 4194304", err)
	}
}

// Pipeline: A step through the service keeps the engine's contract.
func TestAStepThroughTheServiceKeepsTheEnginesContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(t *testing.T, script enginetest.Script) engine.Engine {
		t.Helper()
		return client(t, enginetest.Scripted(script))
	})
}

// The provider's call returns once every message was forwarded, while the served engine takes none.
//
// Pipeline: A message and a tool's result cross the service together
func TestAMessageAndAToolsResultCrossTheServiceTogether(t *testing.T) {
	t.Parallel()
	texts := []string{"not that file", "the other one", "please"}
	joining := make(chan dialog.Message)
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		for _, text := range texts {
			joining <- dialog.TextMessage(dialog.User, text)
		}
		return tools.Result{Content: "the note"}, nil
	})
	var read []string
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		res, err := req.Tools.Call(ctx, "read_note", json.RawMessage(`{}`))
		if err != nil {
			return engine.Reply{}, err
		}
		read = append(read, res.Content)
		for range texts[1:] {
			m := <-req.Joining
			read = append(read, m.Text())
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Done."), Joined: len(texts) - 1}, nil
	}))

	reply, err := c.Step(t.Context(), engine.Request{Tools: provider, Joining: joining})

	if want := []string{"the note", texts[0], texts[1]}; err != nil || reply.Joined != 2 || !slices.Equal(read, want) {
		t.Errorf("Step(req) = %d joined, %v after the engine read %q; want 2, nil and %q", reply.Joined, err, read, want)
	}
}

// Pipeline: Closing the remote client closes its connection.
func TestClosingTheRemoteClientClosesItsConnection(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("passthrough:///engine", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	if err := NewClient(conn, 30*time.Second).Close(); err != nil || conn.GetState() != connectivity.Shutdown {
		t.Errorf("Close() = %v and left the connection %v; want nil and %v", err, conn.GetState(), connectivity.Shutdown)
	}
}

// reading is a server stream that records whether a receive has ended the stream's reading.
type reading struct {
	grpc.ServerStream
	ended atomic.Bool
}

func (r *reading) RecvMsg(m any) error {
	err := r.ServerStream.RecvMsg(m)
	if err != nil {
		r.ended.Store(true)
	}
	return err
}

// Pipeline: The handler of a step returns after its reader.
func TestTheHandlerOfAStepReturnsAfterItsReader(t *testing.T) {
	t.Parallel()
	for _, failed := range []error{nil, errors.New("the runtime failed")} {
		returned := make(chan bool, 1)
		interceptor := func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			r := &reading{ServerStream: ss}
			err := handler(srv, r)
			returned <- r.ended.Load()
			return err
		}
		lis := serve(t, NewServer(enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
			return engine.Reply{}, failed
		})), grpc.StreamInterceptor(interceptor))
		_, err := NewClient(connect(t, lis), 30*time.Second).Step(t.Context(), engine.Request{})
		if (err != nil) != (failed != nil) || !<-returned {
			t.Errorf("Step(req) of a step that fails with %v = %v, or the handler returned before its reader ended; want the step's outcome, after the reader", failed, err)
		}
	}
}

func TestPipelineAServingServiceDoesNotCallWaitingAndRunsOneHealthCheckBeforeTheStream(t *testing.T) {
	t.Parallel()
	var methods []string
	var mu sync.Mutex
	record := func(method string) {
		mu.Lock()
		methods = append(methods, method)
		mu.Unlock()
	}
	lis := serve(t, NewServer(enginetest.New(enginetest.Answer("ok"))),
		grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
			record(info.FullMethod)
			return handler(ctx, req)
		}),
		grpc.StreamInterceptor(func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			record(info.FullMethod)
			return handler(srv, ss)
		}),
	)
	var waiting atomic.Int32
	c := NewClient(connect(t, lis), 30*time.Second)
	reply, err := c.Step(t.Context(), engine.Request{Waiting: func() { waiting.Add(1) }})
	if err != nil || reply.Message.Text() != "ok" || waiting.Load() != 0 {
		t.Fatalf("Step = (%+v, %v), waiting=%d; want ok, nil, 0", reply, err, waiting.Load())
	}
	want := []string{"/grpc.health.v1.Health/Check", "/duq.engine.v2.EngineService/Run"}
	if !reflect.DeepEqual(methods, want) {
		t.Errorf("calls = %q; want %q", methods, want)
	}
}

func TestPipelineDelayedServiceWaitBounds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		delay       time.Duration
		wantWaiting int32
	}{
		{name: "Pipeline_A_service_starting_within_the_bound_replies_without_calling_Waiting", delay: 10 * time.Second, wantWaiting: 0},
		{name: "Pipeline_A_service_starting_after_the_bound_calls_Waiting_once_and_then_replies", delay: time.Hour, wantWaiting: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var ready atomic.Bool
				lis := serve(t, NewServer(enginetest.New(enginetest.Answer("ok"))))
				conn, err := grpc.NewClient("passthrough:///engine",
					grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
						if !ready.Load() {
							return nil, errors.New("connection refused")
						}
						return lis.DialContext(ctx)
					}),
					grpc.WithTransportCredentials(insecure.NewCredentials()))
				if err != nil {
					t.Fatalf("grpc.NewClient: %v", err)
				}
				t.Cleanup(func() {
					if err := conn.Close(); err != nil {
						t.Errorf("Close: %v", err)
					}
				})

				c := NewClient(conn, 30*time.Second)
				var waiting atomic.Int32
				done := make(chan error, 1)
				var reply engine.Reply
				go func() {
					var err error
					reply, err = c.Step(t.Context(), engine.Request{Waiting: func() { waiting.Add(1) }})
					done <- err
				}()

				waitCtx, cancel := context.WithTimeout(t.Context(), tc.delay)
				<-waitCtx.Done()
				cancel()
				ready.Store(true)

				if err := <-done; err != nil || reply.Message.Text() != "ok" {
					t.Fatalf("Step = (%+v, %v); want ok, nil", reply, err)
				}
				if got := waiting.Load(); got != tc.wantWaiting {
					t.Errorf("Waiting calls = %d; want %d", got, tc.wantWaiting)
				}
			})
		})
	}
}

// Pipeline: Context cancellation while waiting returns the context error without calling Waiting.
func TestPipelineContextCancellationWhileWaitingReturnsContextErrorWithoutCallingWaiting(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		conn, err := grpc.NewClient("passthrough:///engine",
			grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
				return nil, errors.New("connection refused")
			}),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatalf("grpc.NewClient: %v", err)
		}
		t.Cleanup(func() {
			if err := conn.Close(); err != nil {
				t.Errorf("Close: %v", err)
			}
		})

		c := NewClient(conn, 30*time.Second)
		ctx, cancel := context.WithCancel(t.Context())
		var waiting atomic.Int32
		done := make(chan error, 1)
		go func() {
			_, err := c.Step(ctx, engine.Request{Waiting: func() { waiting.Add(1) }})
			done <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || waiting.Load() != 0 {
			t.Errorf("Step = %v, waiting=%d; want context.Canceled, 0", err, waiting.Load())
		}
	})
}

// Pipeline: Default and cheap levels execute concurrently over EngineService.
// Pipeline: Remote engine client routes calls by level.
func TestPipelineDefaultAndCheapExecuteConcurrently(t *testing.T) {
	t.Parallel()
	defStarted := make(chan struct{})
	gate := make(chan struct{})
	lis := serve(t, NewLevelsServer(map[models.Level]engine.Engine{
		models.Default: enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
			close(defStarted)
			select {
			case <-gate:
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "default ok")}, nil
			case <-ctx.Done():
				return engine.Reply{}, ctx.Err()
			}
		}),
		models.Cheap: enginetest.New(enginetest.Answer("cheap ok")),
	}))

	defClient := NewLevelClient(connect(t, lis), models.Default, 30*time.Second)
	cheapClient := NewLevelClient(connect(t, lis), models.Cheap, 30*time.Second)

	type outcome struct {
		reply engine.Reply
		err   error
	}
	defDone := make(chan outcome, 1)
	go func() {
		reply, err := defClient.Step(t.Context(), engine.Request{})
		defDone <- outcome{reply, err}
	}()

	<-defStarted

	cheapReply, err := cheapClient.Step(t.Context(), engine.Request{})
	if err != nil || cheapReply.Message.Text() != "cheap ok" {
		t.Fatalf("cheap Step = (%+v, %v); want cheap ok, nil", cheapReply, err)
	}
	select {
	case out := <-defDone:
		t.Fatalf("default Step finished before gate was closed: %+v", out)
	default:
	}

	close(gate)
	defOut := <-defDone
	if defOut.err != nil || defOut.reply.Message.Text() != "default ok" {
		t.Fatalf("default Step = (%+v, %v); want default ok, nil", defOut.reply, defOut.err)
	}
}

// Pipeline: Empty level in RunStart selects default.
func TestPipelineEmptyLevelSelectsDefault(t *testing.T) {
	t.Parallel()
	lis := serve(t, NewLevelsServer(map[models.Level]engine.Engine{
		models.Default: enginetest.New(enginetest.Answer("default ok")),
		models.Cheap:   enginetest.New(enginetest.Answer("cheap ok")),
	}))
	reply, err := NewClient(connect(t, lis), 30*time.Second).Step(t.Context(), engine.Request{})
	if err != nil || reply.Message.Text() != "default ok" {
		t.Fatalf("Step = (%+v, %v); want default ok, nil", reply, err)
	}
}

// Pipeline: Unknown level in RunStart fails with InvalidArgument.
func TestPipelineUnknownLevelFailsWithInvalidArgument(t *testing.T) {
	t.Parallel()
	lis := serve(t, NewLevelsServer(map[models.Level]engine.Engine{
		models.Default: enginetest.New(enginetest.Answer("default ok")),
	}))
	_, err := NewLevelClient(connect(t, lis), models.Level("unknown"), 30*time.Second).Step(t.Context(), engine.Request{})
	if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("Step error = %v (code %v); want InvalidArgument naming %q", err, status.Code(err), "unknown")
	}
}

func TestConcurrentToolCallsCompleteOutOfOrderAndPropagateCallIndex(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		slowEntered := make(chan struct{})
		fastFinished := make(chan struct{})
		provider := toolstest.New()
		provider.Add(tools.Tool{Name: "slow"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			if idx, ok := tools.CallIndex(ctx); !ok || idx != 0 {
				return tools.Result{}, fmt.Errorf("slow CallIndex = %d, %t; want 0, true", idx, ok)
			}
			close(slowEntered)
			<-fastFinished
			return tools.Result{Content: "slow-ok"}, nil
		})
		provider.Add(tools.Tool{Name: "fast"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			if idx, ok := tools.CallIndex(ctx); !ok || idx != 1 {
				return tools.Result{}, fmt.Errorf("fast CallIndex = %d, %t; want 1, true", idx, ok)
			}
			close(fastFinished)
			return tools.Result{Content: "fast-ok"}, nil
		})
		c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			var slowRes, fastRes tools.Result
			var slowErr, fastErr error
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				slowRes, slowErr = req.Tools.Call(ctx, "slow", json.RawMessage(`{}`))
			}()
			<-slowEntered
			wg.Add(1)
			go func() {
				defer wg.Done()
				fastRes, fastErr = req.Tools.Call(ctx, "fast", json.RawMessage(`{}`))
			}()
			wg.Wait()
			if err := errors.Join(slowErr, fastErr); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, slowRes.Content+"/"+fastRes.Content),
				Usage:   dialog.Usage{InputTokens: 1, OutputTokens: 1},
			}, nil
		}))

		reply, err := c.Step(t.Context(), engine.Request{Tools: provider})
		if err != nil || reply.Message.Text() != "slow-ok/fast-ok" {
			t.Fatalf("Step = (%+v, %v); want slow-ok/fast-ok, nil", reply, err)
		}
	})
}

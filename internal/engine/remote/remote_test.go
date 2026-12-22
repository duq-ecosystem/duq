package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// client returns a Client of a Server that serves e, joined by bufconn.
func client(t *testing.T, e engine.Engine) *Client {
	t.Helper()
	return NewClient(connect(t, serve(t, NewServer(e))))
}

// serve serves the engine service server on a listener of the test's process until the test ends.
func serve(t *testing.T, server enginev1.EngineServiceServer) *bufconn.Listener {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	enginev1.RegisterEngineServiceServer(srv, server)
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
		req.Watch = nil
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

// Pipeline: Every error of the port crosses the engine service.
func TestNamedErrorKeepsItsNameAndText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		named error
	}{
		{name: "signed_out", named: engine.ErrSignedOut},
		{name: "no_text", named: engine.ErrNoText},
		{name: "cut_off", named: engine.ErrCutOff},
		{name: "refused", named: engine.ErrRefused},
		{name: "timeout", named: engine.ErrTimeout},
		{name: "no_usage", named: engine.ErrNoUsage},
		{name: "tool_rejected", named: engine.ErrToolRejected},
		{name: "closed", named: engine.ErrClosed},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			named := c.named
			failed := fmt.Errorf("example: %w", named)
			c := client(t, enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
				return engine.Reply{}, failed
			}))

			_, err := c.Step(t.Context(), engine.Request{})
			if !errors.Is(err, named) {
				t.Errorf("Step(req) = %v; want an error that is %v", err, named)
			}
			if err == nil || err.Error() != failed.Error() {
				t.Errorf("Step(req) = %v; want the text %q", err, failed.Error())
			}
		})
	}
}

func TestAnotherErrorKeepsItsText(t *testing.T) {
	t.Parallel()
	failed := errors.New("example: the runtime exited with status 2")
	c := client(t, enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, failed
	}))

	_, err := c.Step(t.Context(), engine.Request{})
	if err == nil || err.Error() != failed.Error() {
		t.Errorf("Step(req) = %v; want the text %q", err, failed.Error())
	}
}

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

func TestUnavailableIsTheUnreachableEngine(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	enginev1.RegisterEngineServiceServer(srv, NewServer(enginetest.New(nil)))
	srv.Stop()
	if err := srv.Serve(lis); !errors.Is(err, grpc.ErrServerStopped) {
		t.Fatalf("Serve(lis) of a stopped server = %v; want %v", err, grpc.ErrServerStopped)
	}
	c := NewClient(connect(t, lis))

	_, err := c.Step(t.Context(), engine.Request{})
	if !errors.Is(err, engine.ErrUnreachable) {
		t.Errorf("Step(req) = %v; want %v", err, engine.ErrUnreachable)
	}
}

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
	if !reflect.DeepEqual(gotList, wantList) {
		t.Errorf("List() in the served engine = %+v; want %+v", gotList, wantList)
	}
	if gotPing != (tools.Result{Content: `pong:{"x":1}`}) {
		t.Errorf("Call(ping) in the served engine = %+v; want %+v", gotPing, tools.Result{Content: `pong:{"x":1}`})
	}
	if gotFail != (tools.Result{Content: "failed", IsError: true}) {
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

// toolCallServer starts every Run with the tool call call and serves it until the client ends it.
type toolCallServer struct {
	enginev1.UnimplementedEngineServiceServer
	call *enginev1.ToolCall
}

func (s toolCallServer) Run(stream grpc.BidiStreamingServer[enginev1.RunRequest, enginev1.RunResponse]) error {
	if _, err := stream.Recv(); err != nil {
		return err
	}
	if err := stream.Send(&enginev1.RunResponse{
		Event: &enginev1.RunResponse_ToolCall{ToolCall: s.call},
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
		call: &enginev1.ToolCall{Id: "tc-1", Name: "ping", Arguments: []byte(`{}`)},
	})))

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

func TestAProviderOfNoToolIsOfferedToTheServedEngine(t *testing.T) {
	t.Parallel()
	offered := make(chan bool, 1)
	c := client(t, enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		offered <- req.Tools != nil
		return engine.Reply{}, nil
	}))
	if _, err := c.Step(t.Context(), engine.Request{Tools: toolstest.New()}); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if !<-offered {
		t.Error("Step(req) offered the served engine no provider; want the provider of no tool")
	}
}

func TestAToolResultNoCallWaitsForEndsTheToolCalls(t *testing.T) {
	t.Parallel()
	called := make(chan error, 1)
	lis := serve(t, NewServer(enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "ping", json.RawMessage(`{}`))
		called <- err
		return engine.Reply{}, err
	})))
	stream, err := enginev1.NewEngineServiceClient(connect(t, lis)).Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, event := range []*enginev1.RunRequest{
		{Event: &enginev1.RunRequest_Start{Start: &enginev1.RunStart{OffersTools: true}}},
		{Event: &enginev1.RunRequest_ToolResult{ToolResult: &enginev1.ToolResult{Id: "9"}}},
	} {
		if err := stream.Send(event); err != nil {
			t.Fatalf("Send(%v): %v", event, err)
		}
	}
	if err := <-called; status.Code(err) != codes.InvalidArgument {
		t.Errorf("Call(ping) in the served engine = %v; want the code InvalidArgument", err)
	}
}

// Pipeline: Tool calls of one step that run at once get their own results.
// Pipeline: The caller's provider is given one tool call at a time.
func TestToolCallsThatRunAtOnceGetTheirOwnResults(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	var running atomic.Int32
	for _, name := range []string{"first", "second"} {
		provider.Add(tools.Tool{Name: name}, func(context.Context, json.RawMessage) (tools.Result, error) {
			defer running.Add(-1)
			if running.Add(1) > 1 {
				t.Error("the provider was given two calls at once; want one at a time")
			}
			return tools.Result{Content: "of " + name}, nil
		})
	}
	c := client(t, enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		results := make([]tools.Result, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, name := range []string{"first", "second"} {
			wg.Go(func() { results[i], errs[i] = req.Tools.Call(ctx, name, json.RawMessage(`{}`)) })
		}
		wg.Wait()
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, results[0].Content+","+results[1].Content)}, errors.Join(errs...)
	}))
	for range 20 {
		reply, err := c.Step(t.Context(), engine.Request{Tools: provider})
		if got := reply.Message.Text(); err != nil || got != "of first,of second" {
			t.Errorf("Step(req) = %q, %v; want %q, nil", got, err, "of first,of second")
		}
	}
}

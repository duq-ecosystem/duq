package remote_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// served is an engine.Engine of the test: its Step is the function step.
type served struct {
	step func(ctx context.Context, req engine.Request) (engine.Reply, error)
}

func (s served) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return s.step(ctx, req)
}

func (served) Close() error { return nil }

// client returns a remote.Client of a remote.Server that serves e, joined by bufconn.
func client(t *testing.T, e engine.Engine) *remote.Client {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	enginev1.RegisterEngineServiceServer(srv, remote.NewServer(e))
	done := make(chan error, 1)
	go func() { done <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("Serve: %v", err)
		}
	})
	return dial(t, lis)
}

// dial returns a remote.Client of the server behind lis.
func dial(t *testing.T, lis *bufconn.Listener) *remote.Client {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return remote.NewClient(conn)
}

func TestStepReturnsTheReplyOfTheServedEngine(t *testing.T) {
	t.Parallel()
	sent := engine.Request{
		System:  "system",
		Summary: "summary",
		Messages: []dialog.Message{
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}},
			{Role: dialog.Assistant, Parts: []dialog.Part{
				{Type: dialog.Reasoning, Content: "thinking"}, {Type: dialog.Text, Content: "hi"},
			}},
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "how are you"}}},
		},
		Session: "session-1",
	}
	want := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
			{Type: dialog.Reasoning, Content: "a thought"}, {Type: dialog.Text, Content: "fine"},
		}},
		Usage:   dialog.Usage{InputTokens: 10, OutputTokens: 2, CacheReadInputTokens: 7},
		Session: "session-2",
	}
	received := make(chan engine.Request, 1)
	c := client(t, served{step: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		req.Watch = nil
		received <- req
		return want, nil
	}})

	got, err := c.Step(t.Context(), sent)
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reply = %+v, want %+v", got, want)
	}
	if req := <-received; !reflect.DeepEqual(req, sent) {
		t.Errorf("served request = %+v, want %+v", req, sent)
	}
}

func TestWatchIsCalledInOrder(t *testing.T) {
	t.Parallel()
	thinking := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Reasoning, Content: "thinking"}}}
	writing := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
		{Type: dialog.Reasoning, Content: "thinking"}, {Type: dialog.Text, Content: "hel"},
	}}
	want := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}},
		Usage:   dialog.Usage{InputTokens: 3, OutputTokens: 1},
	}
	c := client(t, served{step: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		req.Watch(thinking)
		req.Watch(writing)
		return want, nil
	}})

	var watched []dialog.Message
	got, err := c.Step(t.Context(), engine.Request{
		Messages: []dialog.Message{{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hi"}}}},
		Watch:    func(m dialog.Message) { watched = append(watched, m) },
	})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if !reflect.DeepEqual(watched, []dialog.Message{thinking, writing}) {
		t.Errorf("watched = %+v, want %+v", watched, []dialog.Message{thinking, writing})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reply = %+v, want %+v", got, want)
	}
}

func TestStepWithoutWatchIgnoresWhatTheEngineReports(t *testing.T) {
	t.Parallel()
	want := engine.Reply{Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}}}
	c := client(t, served{step: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		req.Watch(want.Message)
		return want, nil
	}})

	got, err := c.Step(t.Context(), engine.Request{})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reply = %+v, want %+v", got, want)
	}
}

func TestNamedErrorKeepsItsNameAndText(t *testing.T) {
	t.Parallel()
	for _, named := range []error{
		engine.ErrSignedOut, engine.ErrNoText, engine.ErrCutOff, engine.ErrRefused, engine.ErrTimeout, engine.ErrNoUsage,
	} {
		t.Run(named.Error(), func(t *testing.T) {
			t.Parallel()
			failed := fmt.Errorf("claude: %w", named)
			c := client(t, served{step: func(context.Context, engine.Request) (engine.Reply, error) {
				return engine.Reply{}, failed
			}})

			_, err := c.Step(t.Context(), engine.Request{})
			if !errors.Is(err, named) {
				t.Errorf("Step: %v, want an error that is %v", err, named)
			}
			if err == nil || err.Error() != failed.Error() {
				t.Errorf("Step: %v, want the text %q", err, failed.Error())
			}
		})
	}
}

func TestAnotherErrorKeepsItsText(t *testing.T) {
	t.Parallel()
	failed := errors.New("claude: the runtime exited with status 2")
	c := client(t, served{step: func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, failed
	}})

	_, err := c.Step(t.Context(), engine.Request{})
	if err == nil || err.Error() != failed.Error() {
		t.Errorf("Step: %v, want the text %q", err, failed.Error())
	}
}

func TestCancelledStepIsCancelledInTheServedEngine(t *testing.T) {
	t.Parallel()
	entered := make(chan struct{})
	cancelled := make(chan struct{})
	c := client(t, served{step: func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		return engine.Reply{}, ctx.Err()
	}})
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		_, err := c.Step(ctx, engine.Request{})
		result <- err
	}()

	<-entered
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("Step: %v, want %v", err, context.Canceled)
	}
	<-cancelled
}

func TestUnavailableIsTheUnreachableEngine(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	enginev1.RegisterEngineServiceServer(srv, remote.NewServer(served{}))
	srv.Stop()
	if err := srv.Serve(lis); !errors.Is(err, grpc.ErrServerStopped) {
		t.Fatalf("Serve: %v, want %v", err, grpc.ErrServerStopped)
	}
	c := dial(t, lis)

	_, err := c.Step(t.Context(), engine.Request{})
	if !errors.Is(err, engine.ErrUnreachable) || err.Error() != "the engine is not reachable." {
		t.Errorf("Step: %v, want %v", err, engine.ErrUnreachable)
	}
}

func TestForwardsToolListingsAndCalls(t *testing.T) {
	t.Parallel()
	provider := toolstest.NewMemory()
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
	c := client(t, served{step: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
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
	}})

	got, err := c.Step(t.Context(), engine.Request{
		Messages: []dialog.Message{{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "ping"}}}},
		Tools:    provider,
	})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reply = %+v, want %+v", got, want)
	}
	wantList := []tools.Tool{pingTool, failTool}
	if !reflect.DeepEqual(gotList, wantList) {
		t.Errorf("listed tools = %+v, want %+v", gotList, wantList)
	}
	if gotPing != (tools.Result{Content: `pong:{"x":1}`}) {
		t.Errorf("ping result = %+v, want %+v", gotPing, tools.Result{Content: `pong:{"x":1}`})
	}
	if gotFail != (tools.Result{Content: "failed", IsError: true}) {
		t.Errorf("boom result = %+v, want %+v", gotFail, tools.Result{Content: "failed", IsError: true})
	}
	wantCalls := []toolstest.Call{
		{Name: "ping", Arguments: json.RawMessage(`{"x":1}`)},
		{Name: "boom", Arguments: json.RawMessage(`{}`)},
	}
	if calls := provider.Calls(); !reflect.DeepEqual(calls, wantCalls) {
		t.Errorf("provider calls = %+v, want %+v", calls, wantCalls)
	}
}

func TestToolPartsRoundTrip(t *testing.T) {
	t.Parallel()
	history := []dialog.Message{
		{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "check"}}},
		{Role: dialog.Assistant, Parts: []dialog.Part{
			{Type: dialog.Reasoning, Content: "calling ping"},
			{Type: dialog.ToolCall, ID: "c1", Name: "ping", Arguments: json.RawMessage(`{"x":1}`)},
			{Type: dialog.ToolResponse, ID: "c1", Name: "ping", Content: "boom", IsError: true},
			{Type: dialog.Text, Content: "failed"},
		}},
	}
	wantWatch := history[1]
	wantReply := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
			{Type: dialog.Reasoning, Content: "retrying"},
			{Type: dialog.ToolCall, ID: "c2", Name: "ping", Arguments: json.RawMessage(`{"x":2}`)},
			{Type: dialog.ToolResponse, ID: "c2", Name: "ping", Content: "ok"},
			{Type: dialog.Text, Content: "done"},
		}},
		Usage:   dialog.Usage{InputTokens: 9, OutputTokens: 4},
		Session: "s-1",
	}
	var gotMessages []dialog.Message
	c := client(t, served{step: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		gotMessages = req.Messages
		req.Watch(wantWatch)
		return wantReply, nil
	}})

	var gotWatch []dialog.Message
	gotReply, err := c.Step(t.Context(), engine.Request{
		Messages: history,
		Watch:    func(m dialog.Message) { gotWatch = append(gotWatch, m) },
	})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if !reflect.DeepEqual(gotMessages, history) {
		t.Errorf("request messages = %+v, want %+v", gotMessages, history)
	}
	if !reflect.DeepEqual(gotWatch, []dialog.Message{wantWatch}) {
		t.Errorf("watched = %+v, want %+v", gotWatch, []dialog.Message{wantWatch})
	}
	if !reflect.DeepEqual(gotReply, wantReply) {
		t.Errorf("reply = %+v, want %+v", gotReply, wantReply)
	}
}

func TestToolCallErrorFailsStepAndCancelsServedEngine(t *testing.T) {
	t.Parallel()
	boom := errors.New("journal append failed")
	provider := toolstest.NewMemory()
	provider.Add(tools.Tool{Name: "ping", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{}, boom
	})
	serverErr := make(chan error, 1)
	c := client(t, served{step: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "ping", json.RawMessage(`{}`))
		serverErr <- err
		return engine.Reply{}, err
	}})

	_, err := c.Step(t.Context(), engine.Request{Tools: provider})
	if !errors.Is(err, boom) {
		t.Errorf("Step: %v, want %v", err, boom)
	}
	if sErr := <-serverErr; !errors.Is(sErr, context.Canceled) {
		t.Errorf("served tool call: %v, want %v", sErr, context.Canceled)
	}
}

type toolCallServer struct {
	enginev1.UnimplementedEngineServiceServer
	call   *enginev1.ToolCall
	result chan *enginev1.ToolResult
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
	req, err := stream.Recv()
	if err != nil {
		return err
	}
	s.result <- req.GetToolResult()
	return stream.Send(&enginev1.RunResponse{
		Event: &enginev1.RunResponse_Reply{Reply: &enginev1.Reply{
			Message: &enginev1.Message{Role: "assistant", Parts: []*enginev1.Part{{Type: "text", Content: "ok"}}},
		}},
	})
}

func TestToolCallWithoutProviderReturnsErrorResult(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	result := make(chan *enginev1.ToolResult, 1)
	enginev1.RegisterEngineServiceServer(srv, toolCallServer{
		call:   &enginev1.ToolCall{Id: "tc-1", Name: "ping", Arguments: []byte(`{}`)},
		result: result,
	})
	done := make(chan error, 1)
	go func() { done <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("Serve: %v", err)
		}
	})
	c := dial(t, lis)

	reply, err := c.Step(t.Context(), engine.Request{})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if reply.Message.Text() != "ok" {
		t.Errorf("reply text = %q, want %q", reply.Message.Text(), "ok")
	}
	got := <-result
	if got.GetId() != "tc-1" || !got.GetIsError() || got.GetContent() == "" {
		t.Errorf("tool result = %+v, want id=tc-1, is_error=true, non-empty content", got)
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
	c := client(t, served{step: func(context.Context, engine.Request) (engine.Reply, error) {
		t.Error("served engine should not be called when List fails")
		return engine.Reply{}, nil
	}})

	_, err := c.Step(t.Context(), engine.Request{Tools: failingListProvider{err: boom}})
	if !errors.Is(err, boom) {
		t.Errorf("Step: %v, want %v", err, boom)
	}
}

func TestCancelledStepDuringToolCallCancelsBothSides(t *testing.T) {
	t.Parallel()
	inTool := make(chan struct{})
	toolErr := make(chan error, 1)
	provider := toolstest.NewMemory()
	provider.Add(tools.Tool{Name: "wait", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
		close(inTool)
		<-ctx.Done()
		toolErr <- ctx.Err()
		return tools.Result{}, ctx.Err()
	})
	serverErr := make(chan error, 1)
	c := client(t, served{step: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		_, err := req.Tools.Call(ctx, "wait", json.RawMessage(`{}`))
		serverErr <- err
		return engine.Reply{}, err
	}})

	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		_, err := c.Step(ctx, engine.Request{Tools: provider})
		result <- err
	}()

	<-inTool
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("Step: %v, want %v", err, context.Canceled)
	}
	if err := <-toolErr; !errors.Is(err, context.Canceled) {
		t.Errorf("provider call: %v, want %v", err, context.Canceled)
	}
	if err := <-serverErr; !errors.Is(err, context.Canceled) {
		t.Errorf("served tool call: %v, want %v", err, context.Canceled)
	}
}

func TestWatchAndToolCallsInterleavedWithoutRace(t *testing.T) {
	t.Parallel()
	provider := toolstest.NewMemory()
	provider.Add(tools.Tool{Name: "ping", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: string(args)}, nil
	})
	c := client(t, served{step: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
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
				return engine.Reply{}, fmt.Errorf("got %q, want %q", res.Content, want)
			}
		}
		wg.Wait()
		return engine.Reply{
			Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "ok"}}},
		}, nil
	}})

	var watched int
	reply, err := c.Step(t.Context(), engine.Request{
		Tools: provider,
		Watch: func(dialog.Message) { watched++ },
	})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if reply.Message.Text() != "ok" {
		t.Errorf("reply text = %q, want %q", reply.Message.Text(), "ok")
	}
	if watched != 5 {
		t.Errorf("watched count = %d, want 5", watched)
	}
}

func TestLegacyStepRPCStillWorks(t *testing.T) {
	t.Parallel()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	enginev1.RegisterEngineServiceServer(srv, remote.NewServer(served{
		step: func(_ context.Context, req engine.Request) (engine.Reply, error) {
			req.Watch(dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Reasoning, Content: "r"}}})
			return engine.Reply{
				Message: dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "legacy"}}},
			}, nil
		},
	}))
	done := make(chan error, 1)
	go func() { done <- srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-done; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("Serve: %v", err)
		}
	})
	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	stream, err := enginev1.NewEngineServiceClient(conn).Step(t.Context(), &enginev1.StepRequest{System: "sys"})
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	first, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv watched: %v", err)
	}
	if first.GetWatched() == nil {
		t.Fatalf("first event = %+v, want watched", first)
	}
	second, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv reply: %v", err)
	}
	if got := second.GetReply().GetMessage().GetParts()[0].GetContent(); got != "legacy" {
		t.Errorf("legacy reply text = %q, want %q", got, "legacy")
	}
}

package remote_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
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
		if err := <-done; err != nil {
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

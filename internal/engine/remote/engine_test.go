package remote_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
)

// served is an engine of the test: its step is the function it holds.
type served func(ctx context.Context, req engine.Request) (engine.Reply, error)

func (s served) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return s(ctx, req)
}

func (served) Close() error { return nil }

// connect returns a connection to a gRPC server that registers its services with register, joined in memory.
func connect(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	register(server)
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-stopped; err != nil {
			t.Error(err)
		}
	})
	return dial(t, listener)
}

// dial returns a client connection to listener.
func dial(t *testing.T, listener *bufconn.Listener) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///engine",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return conn
}

// client returns a client of eng served over gRPC.
func client(t *testing.T, eng engine.Engine) *remote.Client {
	t.Helper()
	return remote.NewClient(connect(t, func(s *grpc.Server) { enginev1.RegisterEngineServiceServer(s, remote.NewServer(eng)) }))
}

func text(role dialog.Role, content string) dialog.Message {
	return dialog.Message{Role: role, Parts: []dialog.Part{{Type: dialog.Text, Content: content}}}
}

func TestAStepThroughTheClientKeepsTheEnginesContract(t *testing.T) {
	t.Parallel()
	thinking := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Reasoning, Content: "hm"}}}
	writing := text(dialog.Assistant, "po")
	want := engine.Reply{
		Message: text(dialog.Assistant, "pong"),
		Usage:   dialog.Usage{InputTokens: 10, OutputTokens: 2, CacheReadInputTokens: 7},
		Session: "s2",
	}
	request := engine.Request{System: "sys", Summary: "sum", Messages: []dialog.Message{text(dialog.User, "ping")}, Session: "s1"}
	var given engine.Request
	c := client(t, served(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		given = req
		req.Watch(thinking)
		req.Watch(writing)
		return want, nil
	}))
	var watched []dialog.Message
	request.Watch = func(m dialog.Message) { watched = append(watched, m) }
	got, err := c.Step(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if got.Session != want.Session || got.Usage != want.Usage || !equal(got.Message, want.Message) {
		t.Errorf("the step returned %+v, want %+v", got, want)
	}
	if len(watched) != 2 || !equal(watched[0], thinking) || !equal(watched[1], writing) {
		t.Errorf("the watch received %+v, want %+v and %+v", watched, thinking, writing)
	}
	if given.System != request.System || given.Summary != request.Summary || given.Session != request.Session ||
		!slices.EqualFunc(given.Messages, request.Messages, equal) {
		t.Errorf("the served engine was given %+v, want %+v", given, request)
	}
}

func equal(a, b dialog.Message) bool {
	return a.Role == b.Role && slices.Equal(a.Parts, b.Parts)
}

func TestANamedFailureOfTheEngineKeepsItsName(t *testing.T) {
	t.Parallel()
	named := []error{engine.ErrSignedOut, engine.ErrNoText, engine.ErrCutOff, engine.ErrRefused, engine.ErrTimeout, engine.ErrNoUsage}
	for i, cause := range named {
		failure := fmt.Errorf("the runtime said so: %w", cause)
		c := client(t, served(func(context.Context, engine.Request) (engine.Reply, error) { return engine.Reply{}, failure }))
		_, err := c.Step(t.Context(), engine.Request{})
		if !errors.Is(err, cause) || err.Error() != failure.Error() {
			t.Errorf("the step failed with %v, want %v that is %v", err, failure, cause)
		}
		for j, other := range named {
			if j != i && errors.Is(err, other) {
				t.Errorf("the step's error %v is also %v", err, other)
			}
		}
	}
}

func TestAnotherFailureOfTheEngineKeepsItsTextAndNoName(t *testing.T) {
	t.Parallel()
	failure := errors.New("the runtime exited")
	c := client(t, served(func(context.Context, engine.Request) (engine.Reply, error) { return engine.Reply{}, failure }))
	_, err := c.Step(t.Context(), engine.Request{})
	if err == nil || err.Error() != failure.Error() {
		t.Fatalf("the step failed with %v, want the text %q", err, failure)
	}
	for _, named := range []error{engine.ErrSignedOut, engine.ErrNoText, engine.ErrCutOff, engine.ErrRefused, engine.ErrTimeout, engine.ErrNoUsage} {
		if errors.Is(err, named) {
			t.Errorf("the step's error %v is %v", err, named)
		}
	}
}

func TestACancelledCallCancelsTheServedCall(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	ended := make(chan error, 1)
	c := client(t, served(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		close(started)
		<-ctx.Done()
		ended <- ctx.Err()
		return engine.Reply{}, ctx.Err()
	}))
	ctx, cancel := context.WithCancel(t.Context())
	stepped := make(chan error, 1)
	go func() {
		_, err := c.Step(ctx, engine.Request{})
		stepped <- err
	}()
	<-started
	cancel()
	if err := <-stepped; err == nil {
		t.Error("the cancelled step returned no error")
	}
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("the served call ended with %v, want %v", err, context.Canceled)
	}
}

func TestAStepToAServiceThatIsDownFailsAtOnce(t *testing.T) {
	t.Parallel()
	listener := bufconn.Listen(1 << 20)
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := remote.NewClient(dial(t, listener)).Step(t.Context(), engine.Request{})
	if err == nil {
		t.Error("the step returned no error")
	}
}

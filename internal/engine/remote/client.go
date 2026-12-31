// Package remote carries the engine port over gRPC (EngineService of proto/duq/engine/v2): Client is an
// engine.Engine that calls a served engine, Server serves an engine.Engine.
package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Client is an engine.Engine whose steps are served by a Server at the other end of a connection.
type Client struct {
	conn      *grpc.ClientConn
	service   enginev2.EngineServiceClient
	health    grpc_health_v1.HealthClient
	level     models.Level
	downAfter time.Duration
}

var _ engine.Engine = (*Client)(nil)

// NewLevelClient returns a client for level on the engine served on conn, which its Close closes.
// If the service does not answer within downAfter, Step calls req.Waiting once and continues waiting.
func NewLevelClient(conn *grpc.ClientConn, level models.Level, downAfter time.Duration) *Client {
	return &Client{
		conn:      conn,
		service:   enginev2.NewEngineServiceClient(conn),
		health:    grpc_health_v1.NewHealthClient(conn),
		level:     level,
		downAfter: downAfter,
	}
}

// NewClient returns the client of the default-level engine served on conn, which its Close closes.
// If the service does not answer within downAfter, Step calls req.Waiting once and continues waiting.
func NewClient(conn *grpc.ClientConn, downAfter time.Duration) *Client {
	return NewLevelClient(conn, models.Default, downAfter)
}

// Step gives the served engine the context and returns its next message. It waits via gRPC health checks before
// opening the stream: if the service does not serve within downAfter, it calls req.Waiting once and waits until the
// service answers or ctx ends. A call that gRPC finds Unavailable once it began fails with engine.ErrUnreachable, and
// a step that fails once ctx has ended returns the error of ctx (engine.Stopped).
func (c *Client) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	reply, err := c.run(ctx, req)
	if err != nil {
		return engine.Reply{Usage: reply.Usage}, engine.Stopped(ctx, err)
	}
	return reply, nil
}

// waitReady checks the standard gRPC health service before opening the step stream.
func (c *Client) waitReady(ctx context.Context, waiting func()) error {
	waitCtx, cancel := context.WithTimeout(ctx, c.downAfter)
	_, err := c.health.Check(waitCtx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
	cancel()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if status.Code(err) == codes.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded) {
		if waiting != nil {
			waiting()
		}
		_, err = c.health.Check(ctx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
		if err != nil {
			return reached(err)
		}
		return nil
	}
	return reached(err)
}

// run runs the step on the served engine.
func (c *Client) run(ctx context.Context, req engine.Request) (engine.Reply, error) {
	if err := c.waitReady(ctx, req.Waiting); err != nil {
		return engine.Reply{}, err
	}
	var protoTools []*enginev2.Tool
	if req.Tools != nil {
		list, err := req.Tools.List(ctx)
		if err != nil {
			return engine.Reply{}, err
		}
		protoTools = toTools(list)
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	opened, err := c.service.Run(runCtx)
	if err != nil {
		return engine.Reply{}, reached(err)
	}
	stream := &clientStream{stream: opened}
	if err := stream.send(&enginev2.RunRequest{
		Event: &enginev2.RunRequest_Start{Start: &enginev2.RunStart{
			System:   req.System,
			Summary:  req.Summary,
			Messages: toMessages(req.Messages),
			Session:  req.Session,
			Tools:    protoTools,
			Level:    string(c.level),
		}},
	}); err != nil {
		return engine.Reply{}, err
	}
	forwarding, stop := context.WithCancel(runCtx)
	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		stream.forward(forwarding, req.Joining)
	}()
	// A send the stream holds up ends with the stream.
	defer func() { stop(); cancel(); <-forwarded }()
	reply, err := stream.receive(ctx, cancel, req)
	if err != nil {
		return engine.Reply{Usage: reply.Usage}, err
	}
	stop()
	<-forwarded
	if err := opened.CloseSend(); err != nil {
		return engine.Reply{}, reached(err)
	}
	return reply, nil
}

// clientStream is the client's side of the stream of one step. Sends of tool results and joining messages are
// serialized on mu.
type clientStream struct {
	stream grpc.BidiStreamingClient[enginev2.RunRequest, enginev2.RunResponse]
	mu     sync.Mutex
}

// forward sends the messages of joining until it is closed, ctx ends or the stream does; what ended the stream is the
// error of its next receive.
func (s *clientStream) forward(ctx context.Context, joining <-chan dialog.Message) {
	for {
		select {
		case m, open := <-joining:
			if !open || s.send(&enginev2.RunRequest{Event: &enginev2.RunRequest_Joining{Joining: toMessage(m)}}) != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// send sends r; the end of the stream is no error of the send, as the next receive returns what ended it.
func (s *clientStream) send(r *enginev2.RunRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.stream.Send(r)
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	return reached(err)
}

type toolRunner struct {
	stream    *clientStream
	provider  tools.Provider
	stopCalls context.CancelFunc
	cancelRun context.CancelFunc
	wg        sync.WaitGroup
	once      sync.Once
	err       error
	calls     int
}

func (r *toolRunner) start(ctx context.Context, tc *enginev2.ToolCall) {
	idx := r.calls
	r.calls++
	callCtx := tools.WithCallIndex(ctx, idx)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		if err := r.stream.runToolCall(callCtx, r.provider, tc); err != nil {
			r.once.Do(func() {
				r.err = err
				r.stopCalls()
				r.cancelRun()
			})
		}
	}()
}

func (r *toolRunner) wait() error {
	r.wg.Wait()
	return r.err
}

func (r *toolRunner) abort(fallback error) error {
	r.stopCalls()
	r.wg.Wait()
	if r.err != nil {
		return r.err
	}
	return fallback
}

func (r *toolRunner) stop() {
	r.stopCalls()
	r.wg.Wait()
}

// receive serves the events of the served engine until its reply or its failure, running incoming tool calls
// concurrently.
func (s *clientStream) receive(ctx context.Context, cancelRun context.CancelFunc, req engine.Request) (engine.Reply, error) {
	stepCtx, stopCalls := context.WithCancel(ctx)
	runner := &toolRunner{stream: s, provider: req.Tools, stopCalls: stopCalls, cancelRun: cancelRun}
	defer runner.stop()
	for {
		resp, err := s.stream.Recv()
		if err != nil {
			return engine.Reply{}, runner.abort(reached(err))
		}
		switch event := resp.GetEvent().(type) {
		case *enginev2.RunResponse_Watched:
			if req.Watch != nil {
				req.Watch(fromMessage(event.Watched))
			}
		case *enginev2.RunResponse_ToolCall:
			runner.start(stepCtx, event.ToolCall)
		case *enginev2.RunResponse_Failure:
			return engine.Reply{Usage: fromUsage(event.Failure.GetUsage())}, runner.abort(errors.New(event.Failure.GetText()))
		case *enginev2.RunResponse_Reply:
			if err := runner.wait(); err != nil {
				return engine.Reply{}, err
			}
			return fromReply(event.Reply), nil
		default:
			return engine.Reply{}, runner.abort(fmt.Errorf("remote: unexpected event %T", event))
		}
	}
}

// runToolCall runs the served engine's tool call on the provider and sends its result; a call when no tool was
// offered is an error.
func (s *clientStream) runToolCall(ctx context.Context, provider tools.Provider, tc *enginev2.ToolCall) error {
	if provider == nil {
		return fmt.Errorf("remote: the engine called the tool %q in a call that offered no tool", tc.GetName())
	}
	res, err := provider.Call(ctx, tc.GetName(), json.RawMessage(tc.GetArguments()))
	if err != nil {
		return err
	}
	return s.send(&enginev2.RunRequest{Event: &enginev2.RunRequest_ToolResult{
		ToolResult: &enginev2.ToolResult{
			Id:      tc.GetId(),
			Content: res.Content,
			IsError: res.IsError,
			Blobs:   toToolBlobs(res.Blobs),
		},
	}})
}

// reached returns engine.ErrUnreachable for an error whose gRPC status is Unavailable, and err otherwise.
func reached(err error) error {
	if status.Code(err) == codes.Unavailable {
		return engine.ErrUnreachable
	}
	return err
}

// Close closes the connection; the runtime is stopped by the process that serves it.
func (c *Client) Close() error { return c.conn.Close() }

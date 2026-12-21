// Package remote carries the engine port over gRPC (EngineService of proto/duq/engine/v1): Client is an
// engine.Engine that calls a served engine, Server serves an engine.Engine.
package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Client is an engine.Engine whose steps are served by a Server at the other end of a connection.
type Client struct {
	service enginev1.EngineServiceClient
}

var _ engine.Engine = (*Client)(nil)

// NewClient returns the client of the engine served on conn.
func NewClient(conn grpc.ClientConnInterface) *Client {
	return &Client{service: enginev1.NewEngineServiceClient(conn)}
}

// Step gives the served engine the context and returns its next message. A call that gRPC finds Unavailable fails
// with engine.ErrUnreachable.
func (c *Client) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	var protoTools []*enginev1.Tool
	if req.Tools != nil {
		list, err := req.Tools.List(ctx)
		if err != nil {
			return engine.Reply{}, err
		}
		protoTools = toTools(list)
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := c.service.Run(runCtx)
	if err != nil {
		return engine.Reply{}, reached(err)
	}
	if err := sendRequest(ctx, stream, &enginev1.RunRequest{
		Event: &enginev1.RunRequest_Start{Start: &enginev1.RunStart{
			System:      req.System,
			Summary:     req.Summary,
			Messages:    toMessages(req.Messages),
			Session:     req.Session,
			Tools:       protoTools,
			OffersTools: req.Tools != nil,
		}},
	}); err != nil {
		return engine.Reply{}, err
	}
	return receiveRun(ctx, stream, req)
}

func sendRequest(
	ctx context.Context,
	stream grpc.BidiStreamingClient[enginev1.RunRequest, enginev1.RunResponse],
	r *enginev1.RunRequest,
) error {
	err := stream.Send(r)
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return reached(err)
}

func receiveRun(
	ctx context.Context,
	stream grpc.BidiStreamingClient[enginev1.RunRequest, enginev1.RunResponse],
	req engine.Request,
) (engine.Reply, error) {
	for {
		resp, err := stream.Recv()
		if err != nil {
			if ctx.Err() != nil {
				return engine.Reply{}, ctx.Err()
			}
			return engine.Reply{}, reached(err)
		}
		switch event := resp.GetEvent().(type) {
		case *enginev1.RunResponse_Watched:
			if req.Watch != nil {
				req.Watch(fromMessage(event.Watched))
			}
		case *enginev1.RunResponse_ToolCall:
			if err := handleToolCall(ctx, stream, req.Tools, event.ToolCall); err != nil {
				return engine.Reply{}, err
			}
		case *enginev1.RunResponse_Failure:
			return engine.Reply{}, failureError{text: event.Failure.GetText(), named: named(event.Failure.GetKind())}
		case *enginev1.RunResponse_Reply:
			if err := stream.CloseSend(); err != nil {
				return engine.Reply{}, reached(err)
			}
			return fromReply(event.Reply), nil
		default:
			return engine.Reply{}, fmt.Errorf("remote: unexpected event %T", event)
		}
	}
}

func handleToolCall(
	ctx context.Context,
	stream grpc.BidiStreamingClient[enginev1.RunRequest, enginev1.RunResponse],
	provider tools.Provider,
	tc *enginev1.ToolCall,
) error {
	result, err := runToolCall(ctx, provider, tc)
	if err != nil {
		return err
	}
	return sendRequest(ctx, stream, &enginev1.RunRequest{
		Event: &enginev1.RunRequest_ToolResult{ToolResult: result},
	})
}

// runToolCall runs the served engine's tool call on the provider; a call when no tool was offered is an error.
func runToolCall(ctx context.Context, provider tools.Provider, tc *enginev1.ToolCall) (*enginev1.ToolResult, error) {
	if provider == nil {
		return nil, fmt.Errorf("remote: the engine called the tool %q in a call that offered no tool", tc.GetName())
	}
	res, err := provider.Call(ctx, tc.GetName(), json.RawMessage(tc.GetArguments()))
	if err != nil {
		return nil, err
	}
	return &enginev1.ToolResult{
		Id:      tc.GetId(),
		Content: res.Content,
		IsError: res.IsError,
	}, nil
}

// reached returns engine.ErrUnreachable for an error whose gRPC status is Unavailable, and err otherwise.
func reached(err error) error {
	if status.Code(err) == codes.Unavailable {
		return engine.ErrUnreachable
	}
	return err
}

// Close does nothing: the runtime is stopped by the process that serves it.
func (c *Client) Close() error { return nil }

// Server serves EngineService from an engine.Engine.
type Server struct {
	enginev1.UnimplementedEngineServiceServer

	engine engine.Engine
}

// NewServer returns the server of e.
func NewServer(e engine.Engine) *Server {
	return &Server{engine: e}
}

// Run runs one step of the served engine over a bidirectional stream, forwarding tool listings and tool calls. The
// messages the engine reports while it answers are sent by a goroutine of their own, so that Watch does not block: of
// those it has not sent yet, it sends the latest. A report that cannot be sent fails the call.
func (s *Server) Run(stream grpc.BidiStreamingServer[enginev1.RunRequest, enginev1.RunResponse]) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	start, ok := first.GetEvent().(*enginev1.RunRequest_Start)
	if !ok {
		return status.Errorf(codes.InvalidArgument, "remote: expected start event, got %T", first.GetEvent())
	}
	rs := &runStream{
		stream:  stream,
		pending: map[string]chan *enginev1.ToolResult{},
		ended:   make(chan struct{}),
	}
	watched := make(chan dialog.Message, 1)
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		for m := range watched {
			// send keeps its error, which fails the call; nothing more is sent after it.
			if err := rs.send(&enginev1.RunResponse{Event: &enginev1.RunResponse_Watched{Watched: toMessage(m)}}); err != nil {
				return
			}
		}
	}()
	req := engine.Request{
		System:   start.Start.GetSystem(),
		Summary:  start.Start.GetSummary(),
		Messages: fromMessages(start.Start.GetMessages()),
		Session:  start.Start.GetSession(),
		Watch: func(m dialog.Message) {
			// Watch is called in order, by one goroutine: the slot the latest message goes to is free once emptied.
			select {
			case <-watched:
			default:
			}
			watched <- m
		},
	}
	if start.Start.GetOffersTools() {
		req.Tools = &remoteTools{list: fromTools(start.Start.GetTools()), stream: rs}
		go rs.receive()
	}
	reply, err := s.engine.Step(stream.Context(), req)
	// Step calls Watch no more once it has returned.
	close(watched)
	<-sent
	if err != nil {
		return rs.send(&enginev1.RunResponse{Event: &enginev1.RunResponse_Failure{Failure: &enginev1.Failure{
			Kind: kindOf(err),
			Text: err.Error(),
		}}})
	}
	return rs.send(&enginev1.RunResponse{Event: &enginev1.RunResponse_Reply{Reply: toReply(reply)}})
}

type runStream struct {
	sendMu sync.Mutex
	stream grpc.BidiStreamingServer[enginev1.RunRequest, enginev1.RunResponse]
	// sendErr is the first error of a send; every send after it returns it.
	sendErr error

	mu      sync.Mutex
	nextID  int
	pending map[string]chan *enginev1.ToolResult
	ended   chan struct{}
	recvErr error
}

func (r *runStream) send(resp *enginev1.RunResponse) error {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()
	if r.sendErr != nil {
		return r.sendErr
	}
	r.sendErr = r.stream.Send(resp)
	return r.sendErr
}

func (r *runStream) register() (string, chan *enginev1.ToolResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	id := strconv.Itoa(r.nextID)
	ch := make(chan *enginev1.ToolResult, 1)
	r.pending[id] = ch
	return id, ch
}

func (r *runStream) forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.pending, id)
}

// deliver hands res to the tool call that waits for it; a result no call waits for is an error.
func (r *runStream) deliver(res *enginev1.ToolResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch, ok := r.pending[res.GetId()]
	if !ok {
		return status.Errorf(codes.InvalidArgument, "remote: a tool result %q no call waits for", res.GetId())
	}
	delete(r.pending, res.GetId())
	ch <- res
	return nil
}

func (r *runStream) endErr() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.stream.Context().Err(); err != nil {
		return err
	}
	if errors.Is(r.recvErr, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return r.recvErr
}

func (r *runStream) receive() {
	var err error
	defer func() {
		r.mu.Lock()
		r.recvErr = err
		r.mu.Unlock()
		close(r.ended)
	}()
	for {
		req, recvErr := r.stream.Recv()
		if recvErr != nil {
			err = recvErr
			return
		}
		res, ok := req.GetEvent().(*enginev1.RunRequest_ToolResult)
		if !ok {
			err = status.Errorf(codes.InvalidArgument, "remote: expected tool result, got %T", req.GetEvent())
			return
		}
		if err = r.deliver(res.ToolResult); err != nil {
			return
		}
	}
}

type remoteTools struct {
	list   []tools.Tool
	stream *runStream
}

func (t *remoteTools) List(context.Context) ([]tools.Tool, error) {
	return t.list, nil
}

func (t *remoteTools) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	id, ch := t.stream.register()
	defer t.stream.forget(id)
	if err := t.stream.send(&enginev1.RunResponse{
		Event: &enginev1.RunResponse_ToolCall{ToolCall: &enginev1.ToolCall{
			Id:        id,
			Name:      name,
			Arguments: arguments,
		}},
	}); err != nil {
		return tools.Result{}, err
	}
	select {
	case res := <-ch:
		return tools.Result{Content: res.GetContent(), IsError: res.GetIsError()}, nil
	case <-t.stream.ended:
		return tools.Result{}, t.stream.endErr()
	case <-ctx.Done():
		return tools.Result{}, ctx.Err()
	}
}

// failureError is the error of a call the served engine failed: its text, and the port's error it is.
type failureError struct {
	text  string
	named error
}

func (f failureError) Error() string { return f.text }

func (f failureError) Unwrap() error { return f.named }

// kinds is the port's error each kind of failure names, in the order kindOf tries them.
func kinds() []struct {
	kind  enginev1.FailureKind
	named error
} {
	return []struct {
		kind  enginev1.FailureKind
		named error
	}{
		{enginev1.FailureKind_FAILURE_KIND_SIGNED_OUT, engine.ErrSignedOut},
		{enginev1.FailureKind_FAILURE_KIND_NO_TEXT, engine.ErrNoText},
		{enginev1.FailureKind_FAILURE_KIND_CUT_OFF, engine.ErrCutOff},
		{enginev1.FailureKind_FAILURE_KIND_REFUSED, engine.ErrRefused},
		{enginev1.FailureKind_FAILURE_KIND_TIMEOUT, engine.ErrTimeout},
		{enginev1.FailureKind_FAILURE_KIND_NO_USAGE, engine.ErrNoUsage},
		{enginev1.FailureKind_FAILURE_KIND_TOOL_REJECTED, engine.ErrToolRejected},
		{enginev1.FailureKind_FAILURE_KIND_CLOSED, engine.ErrClosed},
	}
}

// kindOf returns the kind of the port's error that err is, or FAILURE_KIND_OTHER.
func kindOf(err error) enginev1.FailureKind {
	for _, k := range kinds() {
		if errors.Is(err, k.named) {
			return k.kind
		}
	}
	return enginev1.FailureKind_FAILURE_KIND_OTHER
}

// named returns the port's error of kind, or nil for a kind that names none.
func named(kind enginev1.FailureKind) error {
	for _, k := range kinds() {
		if k.kind == kind {
			return k.named
		}
	}
	return nil
}

func toMessages(ms []dialog.Message) []*enginev1.Message {
	out := make([]*enginev1.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, toMessage(m))
	}
	return out
}

func toMessage(m dialog.Message) *enginev1.Message {
	parts := make([]*enginev1.Part, 0, len(m.Parts))
	for _, p := range m.Parts {
		parts = append(parts, &enginev1.Part{
			Type:      string(p.Type),
			Content:   p.Content,
			Id:        p.ID,
			Name:      p.Name,
			Arguments: p.Arguments,
			IsError:   p.IsError,
		})
	}
	return &enginev1.Message{Role: string(m.Role), Parts: parts}
}

func fromMessages(ms []*enginev1.Message) []dialog.Message {
	out := make([]dialog.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, fromMessage(m))
	}
	return out
}

func fromMessage(m *enginev1.Message) dialog.Message {
	parts := make([]dialog.Part, 0, len(m.GetParts()))
	for _, p := range m.GetParts() {
		parts = append(parts, dialog.Part{
			Type:      dialog.PartType(p.GetType()),
			Content:   p.GetContent(),
			ID:        p.GetId(),
			Name:      p.GetName(),
			Arguments: json.RawMessage(p.GetArguments()),
			IsError:   p.GetIsError(),
		})
	}
	return dialog.Message{Role: dialog.Role(m.GetRole()), Parts: parts}
}

func toReply(reply engine.Reply) *enginev1.Reply {
	return &enginev1.Reply{
		Message: toMessage(reply.Message),
		Usage: &enginev1.Usage{
			InputTokens:          reply.Usage.InputTokens,
			OutputTokens:         reply.Usage.OutputTokens,
			CacheReadInputTokens: reply.Usage.CacheReadInputTokens,
		},
		Session: reply.Session,
	}
}

func fromReply(r *enginev1.Reply) engine.Reply {
	return engine.Reply{
		Message: fromMessage(r.GetMessage()),
		Usage:   fromUsage(r.GetUsage()),
		Session: r.GetSession(),
	}
}

func toTools(ts []tools.Tool) []*enginev1.Tool {
	out := make([]*enginev1.Tool, 0, len(ts))
	for _, t := range ts {
		out = append(out, &enginev1.Tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return out
}

func fromTools(ts []*enginev1.Tool) []tools.Tool {
	out := make([]tools.Tool, 0, len(ts))
	for _, t := range ts {
		out = append(out, tools.Tool{
			Name:        t.GetName(),
			Description: t.GetDescription(),
			InputSchema: json.RawMessage(t.GetInputSchema()),
		})
	}
	return out
}

func fromUsage(u *enginev1.Usage) dialog.Usage {
	return dialog.Usage{
		InputTokens:          u.GetInputTokens(),
		OutputTokens:         u.GetOutputTokens(),
		CacheReadInputTokens: u.GetCacheReadInputTokens(),
	}
}

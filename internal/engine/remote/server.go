package remote

import (
	"context"
	"encoding/json"
	"errors"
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

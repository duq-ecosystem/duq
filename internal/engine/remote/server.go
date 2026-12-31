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
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type poolWorker struct {
	engine     engine.Engine
	busy       bool
	lastSystem string
}

type levelPool struct {
	mu      sync.Mutex
	workers []*poolWorker
	notify  chan struct{}
}

func newLevelPool(engines []engine.Engine) *levelPool {
	workers := make([]*poolWorker, len(engines))
	for i, eng := range engines {
		workers[i] = &poolWorker{engine: eng}
	}
	return &levelPool{
		workers: workers,
		notify:  make(chan struct{}),
	}
}

func (p *levelPool) selectIdleLocked(system string) *poolWorker {
	var cold, fallback *poolWorker
	for _, w := range p.workers {
		if w.busy {
			continue
		}
		if w.lastSystem != "" && w.lastSystem == system {
			return w
		}
		if cold == nil && w.lastSystem == "" {
			cold = w
		}
		if fallback == nil {
			fallback = w
		}
	}
	if cold != nil {
		return cold
	}
	return fallback
}

func (p *levelPool) acquire(ctx context.Context, system string) (*poolWorker, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p.mu.Lock()
		if w := p.selectIdleLocked(system); w != nil {
			w.busy = true
			w.lastSystem = system
			p.mu.Unlock()
			return w, nil
		}
		waitCh := p.notify
		p.mu.Unlock()

		select {
		case <-waitCh:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (p *levelPool) release(w *poolWorker) {
	p.mu.Lock()
	w.busy = false
	close(p.notify)
	p.notify = make(chan struct{})
	p.mu.Unlock()
}

// Server serves EngineService from one or more engine.Engine pools keyed by model level.
type Server struct {
	enginev2.UnimplementedEngineServiceServer

	pools map[models.Level]*levelPool
	quota func(context.Context) ([]QuotaGroup, error)
}

// ServerOption configures optional EngineService handlers on Server.
type ServerOption func(*Server)

// WithQuota configures Server to answer EngineService.GetQuota using fn.
func WithQuota(fn func(context.Context) ([]QuotaGroup, error)) ServerOption {
	return func(s *Server) { s.quota = fn }
}

// NewLevelPoolsServer returns a server serving a pool of engines per model level; a level with no engines is omitted.
func NewLevelPoolsServer(pools map[models.Level][]engine.Engine, opts ...ServerOption) *Server {
	built := make(map[models.Level]*levelPool, len(pools))
	for level, engines := range pools {
		if len(engines) == 0 {
			continue
		}
		built[level] = newLevelPool(engines)
	}
	srv := &Server{pools: built}
	for _, opt := range opts {
		if opt != nil {
			opt(srv)
		}
	}
	return srv
}

// NewLevelsServer returns a server serving engines by model level.
func NewLevelsServer(engines map[models.Level]engine.Engine) *Server {
	pools := make(map[models.Level][]engine.Engine, len(engines))
	for level, eng := range engines {
		pools[level] = []engine.Engine{eng}
	}
	return NewLevelPoolsServer(pools)
}

// NewServer returns the server of e on the default level.
func NewServer(e engine.Engine) *Server {
	return NewLevelsServer(map[models.Level]engine.Engine{models.Default: e})
}

// Run runs one step of the served engine over a bidirectional stream, forwarding tool listings and tool calls. The
// messages the engine reports while it answers are sent by a goroutine of their own, so that Watch does not block: of
// those it has not sent yet, it sends the latest. A report that cannot be sent fails the call.
func (s *Server) Run(stream grpc.BidiStreamingServer[enginev2.RunRequest, enginev2.RunResponse]) error {
	start, pool, err := s.recvStart(stream)
	if err != nil {
		return err
	}
	rs := &runStream{
		stream:  stream,
		waiting: make(map[string]chan *enginev2.ToolResult),
		arrived: make(chan dialog.Message),
		ended:   make(chan struct{}),
	}
	joining := make(chan dialog.Message)
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		rs.join(joining)
	}()
	watched := make(chan dialog.Message, 1)
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		for m := range watched {
			// send keeps its error, which fails the call; nothing more is sent after it.
			if err := rs.send(&enginev2.RunResponse{Event: &enginev2.RunResponse_Watched{Watched: toMessage(m)}}); err != nil {
				return
			}
		}
	}()
	req := engine.Request{
		System:   start.GetSystem(),
		Summary:  start.GetSummary(),
		Messages: fromMessages(start.GetMessages()),
		Session:  start.GetSession(),
		Watch: func(m dialog.Message) {
			// Watch is called in order, by one goroutine: the slot the latest message goes to is free once emptied.
			select {
			case <-watched:
			default:
			}
			watched <- m
		},
		Joining: joining,
	}
	if listed := fromTools(start.GetTools()); len(listed) > 0 {
		req.Tools = remoteTools(listed, rs)
	}
	go rs.receive()
	reply, err := pool.step(stream.Context(), req)
	// Step calls Watch no more once it has returned.
	close(watched)
	<-sent
	last := &enginev2.RunResponse{Event: &enginev2.RunResponse_Reply{Reply: toReply(reply)}}
	if err != nil {
		last = &enginev2.RunResponse{Event: &enginev2.RunResponse_Failure{Failure: &enginev2.Failure{Text: err.Error(), Usage: toUsage(reply.Usage)}}}
	}
	err = rs.send(last)
	// The reader ends when the client half-closes, sends what the service does not take, or the stream's context ends.
	<-rs.ended
	<-joined
	if status.Code(rs.recvErr) == codes.InvalidArgument {
		return rs.recvErr
	}
	return err
}

// step gives an available worker of the pool the request, preferring one already warm for req.System, or returns the
// error of ctx when ctx ends first.
func (p *levelPool) step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	w, err := p.acquire(ctx, req.System)
	if err != nil {
		return engine.Reply{}, err
	}
	defer p.release(w)
	return w.engine.Step(ctx, req)
}

type runStream struct {
	sendMu sync.Mutex
	stream grpc.BidiStreamingServer[enginev2.RunRequest, enginev2.RunResponse]
	// sendErr is the first error of a send; every send after it returns it.
	sendErr error

	mu sync.Mutex
	// calls numbers the tool calls of the step; waiting maps each in-flight call's identifier to what takes its result.
	calls   int
	waiting map[string]chan *enginev2.ToolResult
	// arrived gives the messages that join the step to join, as the reader receives them, until ended is closed.
	arrived chan dialog.Message
	ended   chan struct{}
	recvErr error
}

func (r *runStream) send(resp *enginev2.RunResponse) error {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()
	if r.sendErr != nil {
		return r.sendErr
	}
	r.sendErr = r.stream.Send(resp)
	return r.sendErr
}

// register begins a tool call in flight and returns its identifier and what takes its result.
func (r *runStream) register() (string, chan *enginev2.ToolResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	id := strconv.Itoa(r.calls)
	ch := make(chan *enginev2.ToolResult, 1)
	r.waiting[id] = ch
	return id, ch
}

// forget ends the tool call id in flight: its result, if it comes later, is one no call waits for.
func (r *runStream) forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.waiting, id)
}

// deliver hands res to the tool call in flight that waits for it; a result no call waits for is an error.
func (r *runStream) deliver(res *enginev2.ToolResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := res.GetId()
	ch, ok := r.waiting[id]
	if !ok {
		return status.Errorf(codes.InvalidArgument, "remote: a tool result %q no call waits for", id)
	}
	delete(r.waiting, id)
	ch <- res
	return nil
}

// join gives joining, one at a time and in their order, the messages the reader receives, and closes it once the
// reader has ended. It keeps those the engine has not taken yet, so that the reader, which also brings the results of
// the tool calls, never waits for the engine.
func (r *runStream) join(joining chan<- dialog.Message) {
	defer close(joining)
	var kept []dialog.Message
	for {
		var out chan<- dialog.Message
		var next dialog.Message
		if len(kept) > 0 {
			out, next = joining, kept[0]
		}
		select {
		case m := <-r.arrived:
			kept = append(kept, m)
		case out <- next:
			kept = kept[1:]
		case <-r.ended:
			return
		}
	}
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
		switch event := req.GetEvent().(type) {
		case *enginev2.RunRequest_ToolResult:
			err = r.deliver(event.ToolResult)
		case *enginev2.RunRequest_Joining:
			r.arrived <- fromMessage(event.Joining)
		default:
			err = status.Errorf(codes.InvalidArgument, "remote: expected a tool result or a joining message, got %T", event)
		}
		if err != nil {
			return
		}
	}
}

// remoteTools returns the provider of the tools a served request lists: each is called on the caller's side, over the
// stream, under its name.
func remoteTools(list []tools.Tool, stream *runStream) tools.Provider {
	for i, t := range list {
		list[i].Call = func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
			return stream.call(ctx, t.Name, arguments)
		}
	}
	return tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return list, nil })
}

// call sends the call of the tool name to the caller's side and returns the result it sends back.
func (r *runStream) call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	id, ch := r.register()
	defer r.forget(id)
	if err := r.send(&enginev2.RunResponse{
		Event: &enginev2.RunResponse_ToolCall{ToolCall: &enginev2.ToolCall{
			Id:        id,
			Name:      name,
			Arguments: arguments,
		}},
	}); err != nil {
		return tools.Result{}, err
	}
	select {
	case res := <-ch:
		return tools.Result{
			Content: res.GetContent(),
			IsError: res.GetIsError(),
			Blobs:   fromToolBlobs(res.GetBlobs()),
		}, nil
	case <-r.ended:
		return tools.Result{}, r.endErr()
	case <-ctx.Done():
		return tools.Result{}, ctx.Err()
	}
}

// recvStart reads the initial RunStart event and returns it together with its target level pool.
func (s *Server) recvStart(stream grpc.BidiStreamingServer[enginev2.RunRequest, enginev2.RunResponse]) (*enginev2.RunStart, *levelPool, error) {
	first, err := stream.Recv()
	if err != nil {
		return nil, nil, err
	}
	start, ok := first.GetEvent().(*enginev2.RunRequest_Start)
	if !ok {
		return nil, nil, status.Errorf(codes.InvalidArgument, "remote: expected start event, got %T", first.GetEvent())
	}
	level := models.Level(start.Start.GetLevel())
	if level == "" {
		level = models.Default
	}
	pool, ok := s.pools[level]
	if !ok {
		return nil, nil, status.Errorf(codes.InvalidArgument, "remote: unknown engine level %q", level)
	}
	return start.Start, pool, nil
}

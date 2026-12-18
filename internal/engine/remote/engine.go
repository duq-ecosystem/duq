// Package remote carries the engine port over gRPC (duq.engine.v1): Client is an engine.Engine that calls
// EngineService, Server serves EngineService from any engine.Engine; Credentials and CredentialsServer do the same for
// engine.Credentials. The caller that dials chooses the transport credentials.
package remote

import (
	"context"
	"errors"
	"fmt"
	"io"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
)

// errNoEnd is the error of a call whose stream ended without a reply or a failure.
var errNoEnd = errors.New("the engine service ended the call without a reply")

// Client is the engine served by EngineService at the other end of a connection.
type Client struct {
	service enginev1.EngineServiceClient
}

// NewClient returns the engine served on conn. Closing conn is its owner's.
func NewClient(conn grpc.ClientConnInterface) *Client {
	return &Client{service: enginev1.NewEngineServiceClient(conn)}
}

// Step calls the served engine: req.Watch gets every message the call reports, in order, and the call's last event is
// its reply or its error.
func (c *Client) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := c.service.Step(ctx, request(req))
	if err != nil {
		return engine.Reply{}, err
	}
	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return engine.Reply{}, errNoEnd
		}
		if err != nil {
			return engine.Reply{}, err
		}
		switch event := resp.GetEvent().(type) {
		case *enginev1.StepResponse_Watched:
			if req.Watch != nil {
				req.Watch(message(event.Watched))
			}
		case *enginev1.StepResponse_Reply:
			return engine.Reply{
				Message: message(event.Reply.GetMessage()),
				Usage:   usage(event.Reply.GetUsage()),
				Session: event.Reply.GetSession(),
			}, nil
		case *enginev1.StepResponse_Failure:
			return engine.Reply{}, failed(event.Failure)
		default:
			return engine.Reply{}, fmt.Errorf("the engine service sent an unknown event %T", event)
		}
	}
}

// Close closes nothing: the runtime belongs to the server, the connection to its owner.
func (*Client) Close() error { return nil }

// Server serves EngineService from an engine.
type Server struct {
	enginev1.UnimplementedEngineServiceServer

	eng engine.Engine
}

// NewServer returns the service of eng.
func NewServer(eng engine.Engine) *Server {
	return &Server{eng: eng}
}

// Step runs one call of the engine and sends every message it reports, then its reply.
func (s *Server) Step(req *enginev1.StepRequest, stream grpc.ServerStreamingServer[enginev1.StepResponse]) error {
	var sendErr error
	reply, err := s.eng.Step(stream.Context(), engine.Request{
		System:   req.GetSystem(),
		Summary:  req.GetSummary(),
		Messages: messages(req.GetMessages()),
		Session:  req.GetSession(),
		Watch: func(m dialog.Message) {
			if sendErr == nil {
				sendErr = stream.Send(&enginev1.StepResponse{Event: &enginev1.StepResponse_Watched{Watched: wire(m)}})
			}
		},
	})
	if sendErr != nil {
		return sendErr
	}
	if err != nil {
		return stream.Send(&enginev1.StepResponse{Event: &enginev1.StepResponse_Failure{
			Failure: &enginev1.Failure{Kind: kindOf(err), Text: err.Error()},
		}})
	}
	return stream.Send(&enginev1.StepResponse{Event: &enginev1.StepResponse_Reply{Reply: &enginev1.Reply{
		Message: wire(reply.Message),
		Usage: &enginev1.Usage{
			InputTokens:          reply.Usage.InputTokens,
			OutputTokens:         reply.Usage.OutputTokens,
			CacheReadInputTokens: reply.Usage.CacheReadInputTokens,
		},
		Session: reply.Session,
	}}})
}

// kind is a kind of failure and the error of the engine port it carries.
type kind struct {
	kind  enginev1.FailureKind
	named error
}

// kinds returns the kinds of failure that carry an error of the engine port, in the order the port declares them.
func kinds() []kind {
	return []kind{
		{enginev1.FailureKind_FAILURE_KIND_SIGNED_OUT, engine.ErrSignedOut},
		{enginev1.FailureKind_FAILURE_KIND_NO_TEXT, engine.ErrNoText},
		{enginev1.FailureKind_FAILURE_KIND_CUT_OFF, engine.ErrCutOff},
		{enginev1.FailureKind_FAILURE_KIND_REFUSED, engine.ErrRefused},
		{enginev1.FailureKind_FAILURE_KIND_TIMEOUT, engine.ErrTimeout},
		{enginev1.FailureKind_FAILURE_KIND_NO_USAGE, engine.ErrNoUsage},
	}
}

// kindOf returns the kind of failure of err: the kind of the first error of the port it is, else FAILURE_KIND_OTHER.
func kindOf(err error) enginev1.FailureKind {
	for _, k := range kinds() {
		if errors.Is(err, k.named) {
			return k.kind
		}
	}
	return enginev1.FailureKind_FAILURE_KIND_OTHER
}

// failure is the error of a failed call: its text is the served engine's, and it is the port's error of its kind.
type failure struct {
	text  string
	named error
}

func (f *failure) Error() string { return f.text }

func (f *failure) Unwrap() error { return f.named }

// failed returns the error that f carries.
func failed(f *enginev1.Failure) error {
	if f.GetKind() == enginev1.FailureKind_FAILURE_KIND_OTHER {
		return errors.New(f.GetText())
	}
	for _, k := range kinds() {
		if k.kind == f.GetKind() {
			return &failure{text: f.GetText(), named: k.named}
		}
	}
	return fmt.Errorf("the engine service sent an unknown kind of failure %v: %s", f.GetKind(), f.GetText())
}

// request returns the message of a call.
func request(req engine.Request) *enginev1.StepRequest {
	out := &enginev1.StepRequest{System: req.System, Summary: req.Summary, Session: req.Session}
	for _, m := range req.Messages {
		out.Messages = append(out.Messages, wire(m))
	}
	return out
}

// wire returns the message of m.
func wire(m dialog.Message) *enginev1.Message {
	out := &enginev1.Message{Role: string(m.Role)}
	for _, p := range m.Parts {
		out.Parts = append(out.Parts, &enginev1.Part{Type: string(p.Type), Content: p.Content})
	}
	return out
}

// message returns the dialog message of m.
func message(m *enginev1.Message) dialog.Message {
	out := dialog.Message{Role: dialog.Role(m.GetRole())}
	for _, p := range m.GetParts() {
		out.Parts = append(out.Parts, dialog.Part{Type: dialog.PartType(p.GetType()), Content: p.GetContent()})
	}
	return out
}

// messages returns the dialog messages of ms.
func messages(ms []*enginev1.Message) []dialog.Message {
	out := make([]dialog.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, message(m))
	}
	return out
}

// usage returns the dialog usage of u.
func usage(u *enginev1.Usage) dialog.Usage {
	return dialog.Usage{
		InputTokens:          u.GetInputTokens(),
		OutputTokens:         u.GetOutputTokens(),
		CacheReadInputTokens: u.GetCacheReadInputTokens(),
	}
}

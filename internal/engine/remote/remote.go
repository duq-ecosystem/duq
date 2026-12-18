// Package remote carries the engine port over gRPC (EngineService of proto/duq/engine/v1): Client is an
// engine.Engine that calls a served engine, Server serves an engine.Engine.
package remote

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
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
	stream, err := c.service.Step(ctx, &enginev1.StepRequest{
		System:   req.System,
		Summary:  req.Summary,
		Messages: toMessages(req.Messages),
		Session:  req.Session,
	})
	if err != nil {
		return engine.Reply{}, reached(err)
	}
	for {
		resp, err := stream.Recv()
		switch {
		case err != nil && ctx.Err() != nil:
			return engine.Reply{}, ctx.Err()
		case err != nil:
			return engine.Reply{}, reached(err)
		}
		switch event := resp.GetEvent().(type) {
		case *enginev1.StepResponse_Watched:
			if req.Watch != nil {
				req.Watch(fromMessage(event.Watched))
			}
		case *enginev1.StepResponse_Failure:
			return engine.Reply{}, failure{text: event.Failure.GetText(), named: named(event.Failure.GetKind())}
		case *enginev1.StepResponse_Reply:
			return engine.Reply{
				Message: fromMessage(event.Reply.GetMessage()),
				Usage:   fromUsage(event.Reply.GetUsage()),
				Session: event.Reply.GetSession(),
			}, nil
		default:
			return engine.Reply{}, fmt.Errorf("remote: unexpected event %T", event)
		}
	}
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

// Step runs one step of the served engine and sends its events: each message the engine reports while it answers,
// then its reply. A report that cannot be sent fails the call.
func (s *Server) Step(req *enginev1.StepRequest, stream grpc.ServerStreamingServer[enginev1.StepResponse]) error {
	var sendErr error
	reply, err := s.engine.Step(stream.Context(), engine.Request{
		System:   req.GetSystem(),
		Summary:  req.GetSummary(),
		Messages: fromMessages(req.GetMessages()),
		Session:  req.GetSession(),
		Watch: func(m dialog.Message) {
			if sendErr == nil {
				sendErr = stream.Send(&enginev1.StepResponse{Event: &enginev1.StepResponse_Watched{Watched: toMessage(m)}})
			}
		},
	})
	if err != nil {
		return stream.Send(&enginev1.StepResponse{Event: &enginev1.StepResponse_Failure{Failure: &enginev1.Failure{
			Kind: kindOf(err),
			Text: err.Error(),
		}}})
	}
	if sendErr != nil {
		return sendErr
	}
	return stream.Send(&enginev1.StepResponse{Event: &enginev1.StepResponse_Reply{Reply: &enginev1.Reply{
		Message: toMessage(reply.Message),
		Usage: &enginev1.Usage{
			InputTokens:          reply.Usage.InputTokens,
			OutputTokens:         reply.Usage.OutputTokens,
			CacheReadInputTokens: reply.Usage.CacheReadInputTokens,
		},
		Session: reply.Session,
	}}})
}

// failure is the error of a call the served engine failed: its text, and the port's error it is.
type failure struct {
	text  string
	named error
}

func (f failure) Error() string { return f.text }

func (f failure) Unwrap() error { return f.named }

// kindOf returns the kind of the port's error that err is, or FAILURE_KIND_OTHER.
func kindOf(err error) enginev1.FailureKind {
	switch {
	case errors.Is(err, engine.ErrSignedOut):
		return enginev1.FailureKind_FAILURE_KIND_SIGNED_OUT
	case errors.Is(err, engine.ErrNoText):
		return enginev1.FailureKind_FAILURE_KIND_NO_TEXT
	case errors.Is(err, engine.ErrCutOff):
		return enginev1.FailureKind_FAILURE_KIND_CUT_OFF
	case errors.Is(err, engine.ErrRefused):
		return enginev1.FailureKind_FAILURE_KIND_REFUSED
	case errors.Is(err, engine.ErrTimeout):
		return enginev1.FailureKind_FAILURE_KIND_TIMEOUT
	case errors.Is(err, engine.ErrNoUsage):
		return enginev1.FailureKind_FAILURE_KIND_NO_USAGE
	default:
		return enginev1.FailureKind_FAILURE_KIND_OTHER
	}
}

// named returns the port's error of kind, or nil for FAILURE_KIND_OTHER.
func named(kind enginev1.FailureKind) error {
	switch kind {
	case enginev1.FailureKind_FAILURE_KIND_SIGNED_OUT:
		return engine.ErrSignedOut
	case enginev1.FailureKind_FAILURE_KIND_NO_TEXT:
		return engine.ErrNoText
	case enginev1.FailureKind_FAILURE_KIND_CUT_OFF:
		return engine.ErrCutOff
	case enginev1.FailureKind_FAILURE_KIND_REFUSED:
		return engine.ErrRefused
	case enginev1.FailureKind_FAILURE_KIND_TIMEOUT:
		return engine.ErrTimeout
	case enginev1.FailureKind_FAILURE_KIND_NO_USAGE:
		return engine.ErrNoUsage
	default:
		return nil
	}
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
		parts = append(parts, &enginev1.Part{Type: string(p.Type), Content: p.Content})
	}
	return &enginev1.Message{Role: string(m.Role), Parts: parts}
}

func fromMessages(ms []*enginev1.Message) []dialog.Message {
	var out []dialog.Message
	for _, m := range ms {
		out = append(out, fromMessage(m))
	}
	return out
}

func fromMessage(m *enginev1.Message) dialog.Message {
	var parts []dialog.Part
	for _, p := range m.GetParts() {
		parts = append(parts, dialog.Part{Type: dialog.PartType(p.GetType()), Content: p.GetContent()})
	}
	return dialog.Message{Role: dialog.Role(m.GetRole()), Parts: parts}
}

func fromUsage(u *enginev1.Usage) dialog.Usage {
	return dialog.Usage{
		InputTokens:          u.GetInputTokens(),
		OutputTokens:         u.GetOutputTokens(),
		CacheReadInputTokens: u.GetCacheReadInputTokens(),
	}
}

// Package remote carries the engine port over gRPC (EngineService of proto/duq/engine/v2): Client is an
// engine.Engine that calls a served engine, Server serves an engine.Engine.
package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/engine"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Client is an engine.Engine whose steps are served by a Server at the other end of a connection.
type Client struct {
	conn    *grpc.ClientConn
	service enginev2.EngineServiceClient
}

var _ engine.Engine = (*Client)(nil)

// NewClient returns the client of the engine served on conn, which its Close closes.
func NewClient(conn *grpc.ClientConn) *Client {
	return &Client{conn: conn, service: enginev2.NewEngineServiceClient(conn)}
}

// Step gives the served engine the context and returns its next message. A call that gRPC finds Unavailable fails
// with engine.ErrUnreachable.
func (c *Client) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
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
	stream, err := c.service.Run(runCtx)
	if err != nil {
		return engine.Reply{}, reached(err)
	}
	if err := sendRequest(ctx, stream, &enginev2.RunRequest{
		Event: &enginev2.RunRequest_Start{Start: &enginev2.RunStart{
			System:   req.System,
			Summary:  req.Summary,
			Messages: toMessages(req.Messages),
			Session:  req.Session,
			Tools:    protoTools,
		}},
	}); err != nil {
		return engine.Reply{}, err
	}
	return receiveRun(ctx, stream, req)
}

func sendRequest(
	ctx context.Context,
	stream grpc.BidiStreamingClient[enginev2.RunRequest, enginev2.RunResponse],
	r *enginev2.RunRequest,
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
	stream grpc.BidiStreamingClient[enginev2.RunRequest, enginev2.RunResponse],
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
		case *enginev2.RunResponse_Watched:
			if req.Watch != nil {
				req.Watch(fromMessage(event.Watched))
			}
		case *enginev2.RunResponse_ToolCall:
			if err := handleToolCall(ctx, stream, req.Tools, event.ToolCall); err != nil {
				return engine.Reply{}, err
			}
		case *enginev2.RunResponse_Failure:
			return engine.Reply{}, errors.New(event.Failure.GetText())
		case *enginev2.RunResponse_Reply:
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
	stream grpc.BidiStreamingClient[enginev2.RunRequest, enginev2.RunResponse],
	provider tools.Provider,
	tc *enginev2.ToolCall,
) error {
	result, err := runToolCall(ctx, provider, tc)
	if err != nil {
		return err
	}
	return sendRequest(ctx, stream, &enginev2.RunRequest{
		Event: &enginev2.RunRequest_ToolResult{ToolResult: result},
	})
}

// runToolCall runs the served engine's tool call on the provider; a call when no tool was offered is an error.
func runToolCall(ctx context.Context, provider tools.Provider, tc *enginev2.ToolCall) (*enginev2.ToolResult, error) {
	if provider == nil {
		return nil, fmt.Errorf("remote: the engine called the tool %q in a call that offered no tool", tc.GetName())
	}
	res, err := provider.Call(ctx, tc.GetName(), json.RawMessage(tc.GetArguments()))
	if err != nil {
		return nil, err
	}
	return &enginev2.ToolResult{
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

// Close closes the connection; the runtime is stopped by the process that serves it.
func (c *Client) Close() error { return c.conn.Close() }

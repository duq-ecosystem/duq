// Package packages runs the MCP servers published as packages in a program apart from the core, over gRPC
// (PackageService of proto/duq/packages/v1): Client is the connectors.Packages of the core, Server runs the packages.
package packages

import (
	"context"
	"errors"
	"io"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/connectors"
	packagesv1 "github.com/duq-ecosystem/duq/internal/gen/duq/packages/v1"
)

// Client is a connectors.Packages whose programs a Server runs at the other end of a connection.
type Client struct {
	conn    *grpc.ClientConn
	service packagesv1.PackageServiceClient
}

var _ connectors.Packages = (*Client)(nil)

// NewClient returns the client of the packages run at the other end of conn, which its Close closes.
func NewClient(conn *grpc.ClientConn) *Client {
	return &Client{conn: conn, service: packagesv1.NewPackageServiceClient(conn)}
}

// Close closes the connection, which ends every program run over it.
func (c *Client) Close() error { return c.conn.Close() }

// Run starts the program of the package. It waits until the connection is ready, by gRPC's wait-for-ready, as long as
// ctx lasts.
func (c *Client) Run(ctx context.Context, p connectors.Package, variables map[string]string) (io.ReadWriteCloser, error) {
	life, end := context.WithCancel(context.WithoutCancel(ctx))
	started := context.AfterFunc(ctx, end)
	stream, err := c.service.Run(life, grpc.WaitForReady(true))
	if err == nil {
		err = send(stream, &packagesv1.RunRequest{Event: &packagesv1.RunRequest_Package{Package: &packagesv1.Package{
			Type: p.Type, Identifier: p.Identifier, Version: p.Version, Arguments: p.Arguments, Variables: variables,
		}}})
	}
	if !started() {
		err = context.Cause(ctx)
	}
	if err != nil {
		end()
		return nil, said(err)
	}
	return &running{stream: stream, life: life, end: end}, nil
}

// running is a program that runs at the other end: a read is of its standard output, a write to its standard input.
type running struct {
	stream grpc.BidiStreamingClient[packagesv1.RunRequest, packagesv1.RunResponse]
	life   context.Context //nolint:containedctx // the life of the program, which Close ends.
	end    context.CancelFunc
	// unread is what was received and not read yet.
	unread []byte
}

// Read reads the program's output. After Close it is io.EOF.
func (r *running) Read(p []byte) (int, error) {
	for len(r.unread) == 0 {
		resp, err := r.stream.Recv()
		switch {
		case r.life.Err() != nil:
			return 0, io.EOF
		case err != nil:
			return 0, said(err)
		}
		if end := resp.GetEnd(); end != nil {
			return 0, connectors.PackageEndedError{Output: end.GetErrorOutput()}
		}
		r.unread = resp.GetOutput()
	}
	n := copy(p, r.unread)
	r.unread = r.unread[n:]
	return n, nil
}

// piece is the most bytes of the input and of the output one message carries, below gRPC's bound of a message.
const piece = 1 << 16

// Write writes to the program's input.
func (r *running) Write(p []byte) (int, error) {
	for sent := 0; sent < len(p); sent += piece {
		input := p[sent:min(sent+piece, len(p))]
		if err := send(r.stream, &packagesv1.RunRequest{Event: &packagesv1.RunRequest_Input{Input: input}}); err != nil {
			return sent, said(err)
		}
	}
	return len(p), nil
}

// Close ends the program.
func (r *running) Close() error {
	r.end()
	return nil
}

// send sends r; the end of the stream is no error of the send, as the next read returns what ended it.
func send(stream grpc.BidiStreamingClient[packagesv1.RunRequest, packagesv1.RunResponse], r *packagesv1.RunRequest) error {
	if err := stream.Send(r); !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// said returns the error of a gRPC status as its message alone, and any other error as it is.
func said(err error) error {
	if s, ok := status.FromError(err); ok {
		return errors.New(s.Message())
	}
	return err
}

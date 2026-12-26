package link

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/jhump/grpctunnel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

type fakeFileNode struct {
	nodev1.UnimplementedNodeServiceServer
	chunks  []*nodev1.FileChunk
	readErr error
	gotData []byte
	gotHash string
}

func (f *fakeFileNode) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	return &nodev1.AcceptedResponse{}, nil
}

func (f *fakeFileNode) ReadFile(_ *nodev1.ReadFileRequest, stream grpc.ServerStreamingServer[nodev1.FileChunk]) error {
	if f.readErr != nil {
		return f.readErr
	}
	for _, ch := range f.chunks {
		if err := stream.Send(ch); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeFileNode) WriteFile(stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse]) error {
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return status.Error(codes.InvalidArgument, "missing eof")
		}
		if err != nil {
			return err
		}
		f.gotData = append(f.gotData, req.GetData()...)
		if req.GetEof() {
			f.gotHash = req.GetSha256()
			return stream.SendAndClose(&nodev1.WriteFileResponse{
				BytesWritten: int64(len(f.gotData)),
				Sha256:       f.gotHash,
			})
		}
	}
}

func TestLinkTransferStreamsChunks(t *testing.T) {
	t.Parallel()

	c := newCore(t, nil)
	svc := &fakeFileNode{
		chunks: []*nodev1.FileChunk{
			{Data: []byte("hello "), TotalSize: 11, Mode: 0o644},
			{Data: []byte("world"), Eof: true, Sha256: "deadbeef"},
		},
	}

	ctx, cancel := context.WithCancel(metadata.NewOutgoingContext(t.Context(), metadata.Pairs(
		tunnel.NameHeader, "alpha",
		tunnel.KeyHeader, tunnel.KeyScheme+alphaKey,
	)))
	rev := grpctunnel.NewReverseTunnelServer(c.stub)
	nodev1.RegisterNodeServiceServer(rev, svc)
	done := make(chan error, 1)
	go func() {
		_, err := rev.Serve(ctx)
		done <- err
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) && status.Code(err) != codes.Canceled {
			t.Errorf("rev.Serve: %v", err)
		}
	})

	// Wait until tunnel is connected.
	for !c.link.Connected()["alpha"] {
		if t.Context().Err() != nil {
			t.Fatal("timeout waiting for alpha tunnel")
		}
	}

	alpha := nodestest.Name(t, "alpha")
	res, err := c.link.Transfer(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "r1")
	if err != nil {
		t.Fatalf("Transfer() error = %v", err)
	}
	if res.BytesWritten != 11 || res.SHA256 != "deadbeef" || string(svc.gotData) != "hello world" {
		t.Fatalf("Transfer() = %+v, gotData=%q", res, svc.gotData)
	}

	// Read error propagation.
	svc.readErr = status.Error(codes.NotFound, "missing")
	if _, err := c.link.Transfer(t.Context(), alpha, "/none", alpha, "/out", false, "r2"); err == nil {
		t.Fatal("Transfer(readErr) expected error")
	}

	// Canceled context fails fast.
	canceled, cancelNow := context.WithCancel(t.Context())
	cancelNow()
	if _, err := c.link.Transfer(canceled, alpha, "/a", alpha, "/b", false, "r3"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Transfer(canceled) error = %v, want context.Canceled", err)
	}
}

package node_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/node"
)

type fakeDirectTransfer struct {
	openSess node.DirectSession
	openErr  error
	pullRes  node.DirectProgress
	pullErr  error
	updates  []node.DirectProgress
}

func (f *fakeDirectTransfer) OpenDirectRead(context.Context, string, int64, string, int32) (node.DirectSession, error) {
	return f.openSess, f.openErr
}

func (f *fakeDirectTransfer) PullDirect(
	_ context.Context,
	_ []string,
	_, _, _ string,
	_ uint32,
	_ bool,
	_ int64,
	_ int32,
	onProgress func(node.DirectProgress) error,
) (node.DirectProgress, error) {
	for _, u := range f.updates {
		if err := onProgress(u); err != nil {
			return node.DirectProgress{}, err
		}
	}
	return f.pullRes, f.pullErr
}

func serveDirectTest(t *testing.T, dt node.DirectTransfer) nodev1.NodeServiceClient {
	t.Helper()
	srv := grpc.NewServer()
	nodev1.RegisterNodeServiceServer(srv, node.NewDirectServiceForTest(dt, slog.New(slog.DiscardHandler)))
	c := newIdleCore()
	go func() {
		if err := srv.Serve(c.listener.Load()); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(srv.Stop)
	return nodev1.NewNodeServiceClient(dialCoreConn(t, c))
}

func TestNodeDirectRPCs(t *testing.T) {
	t.Parallel()

	// Nil DirectTransfer returns Unimplemented.
	nilClient := serveDirectTest(t, nil)
	if _, err := nilClient.OpenDirectRead(t.Context(), &nodev1.OpenDirectReadRequest{Path: "/a", Token: "t"}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("OpenDirectRead(nil) code = %v, want Unimplemented", status.Code(err))
	}
	if stream, err := nilClient.PullDirect(t.Context(), &nodev1.PullDirectRequest{Addresses: []string{"1.2.3.4:1"}, TlsPin: "p", Token: "t", DestPath: "/b"}); err == nil {
		if _, rErr := stream.Recv(); status.Code(rErr) != codes.Unimplemented {
			t.Fatalf("PullDirect(nil) code = %v, want Unimplemented", status.Code(rErr))
		}
	}

	dt := &fakeDirectTransfer{
		openSess: node.DirectSession{Addresses: []string{"192.168.1.10:9999"}, TLSPin: "pin", TotalSize: 100, Mode: 0o644},
		updates:  []node.DirectProgress{{BytesWritten: 50, TotalSize: 100}},
		pullRes:  node.DirectProgress{BytesWritten: 100, TotalSize: 100, Done: true, SHA256: strings.Repeat("a", 64)},
	}
	cli := serveDirectTest(t, dt)

	// Invalid arguments.
	if _, err := cli.OpenDirectRead(t.Context(), &nodev1.OpenDirectReadRequest{Path: "", Token: "t"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("OpenDirectRead(invalid) code = %v, want InvalidArgument", status.Code(err))
	}
	if stream, err := cli.PullDirect(t.Context(), &nodev1.PullDirectRequest{}); err == nil {
		if _, rErr := stream.Recv(); status.Code(rErr) != codes.InvalidArgument {
			t.Fatalf("PullDirect(invalid) code = %v, want InvalidArgument", status.Code(rErr))
		}
	}

	// Happy path OpenDirectRead and streaming PullDirect.
	resp, err := cli.OpenDirectRead(t.Context(), &nodev1.OpenDirectReadRequest{RequestId: "r1", Path: "/in", Token: "tok"})
	if err != nil || resp.GetTotalSize() != 100 || resp.GetTlsPin() != "pin" {
		t.Fatalf("OpenDirectRead() = (%+v, %v)", resp, err)
	}
	stream, err := cli.PullDirect(t.Context(), &nodev1.PullDirectRequest{
		RequestId: "r1", Addresses: resp.GetAddresses(), TlsPin: "pin", Token: "tok", DestPath: "/out",
	})
	if err != nil {
		t.Fatal(err)
	}
	p1, err := stream.Recv()
	if err != nil || p1.GetBytesWritten() != 50 || p1.GetDone() {
		t.Fatalf("first progress = (%+v, %v)", p1, err)
	}
	p2, err := stream.Recv()
	if err != nil || p2.GetBytesWritten() != 100 || !p2.GetDone() || p2.GetSha256() != strings.Repeat("a", 64) {
		t.Fatalf("final progress = (%+v, %v)", p2, err)
	}

	// Error mapping for OpenDirectRead and PullDirect.
	for _, tc := range []struct {
		err  error
		want codes.Code
	}{
		{node.ErrDirectOutOfRange, codes.OutOfRange},
		{node.ErrDirectUnavailable, codes.Unavailable},
		{errors.New("other"), codes.FailedPrecondition},
	} {
		dt.openErr = tc.err
		if _, err := cli.OpenDirectRead(t.Context(), &nodev1.OpenDirectReadRequest{Path: "/in", Token: "tok"}); status.Code(err) != tc.want {
			t.Fatalf("OpenDirectRead(%v) code = %v, want %v", tc.err, status.Code(err), tc.want)
		}
	}
	for _, tc := range []struct {
		err  error
		want codes.Code
	}{
		{node.ErrDirectDigestMismatch, codes.DataLoss},
		{node.ErrDirectUnavailable, codes.Unavailable},
		{errors.New("other"), codes.FailedPrecondition},
	} {
		dt.pullErr = tc.err
		st, err := cli.PullDirect(t.Context(), &nodev1.PullDirectRequest{Addresses: []string{"1.2.3.4:1"}, TlsPin: "p", Token: "t", DestPath: "/out"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.Recv(); err != nil { // progress event
			t.Fatalf("PullDirect(%v) progress err = %v", tc.err, err)
		}
		if _, err := st.Recv(); status.Code(err) != tc.want {
			t.Fatalf("PullDirect(%v) code = %v, want %v", tc.err, status.Code(err), tc.want)
		}
	}
}

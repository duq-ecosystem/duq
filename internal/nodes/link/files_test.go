package link

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/jhump/grpctunnel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

type fakeFileNode struct {
	nodev1.UnimplementedNodeServiceServer
	mu              sync.Mutex
	payload         []byte
	hash            string
	dropFirstAfter  int // simulate mid-stream disconnect on first ReadFile after sending this many bytes
	failFirstDigest bool
	statUnimpl      bool
	readCalls       int
	writeCalls      int
	readErr         error
	partial         []byte
	committed       []byte
	gotHash         string
	lastReadOffset  int64
}

func (f *fakeFileNode) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	return &nodev1.AcceptedResponse{}, nil
}

func (f *fakeFileNode) StatPartial(_ context.Context, _ *nodev1.StatPartialRequest) (*nodev1.StatPartialResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statUnimpl {
		return nil, status.Error(codes.Unimplemented, "old node")
	}
	if len(f.partial) == 0 {
		return &nodev1.StatPartialResponse{}, nil
	}
	return &nodev1.StatPartialResponse{BytesWritten: int64(len(f.partial)), Exists: true}, nil
}

func (f *fakeFileNode) ReadFile(req *nodev1.ReadFileRequest, stream grpc.ServerStreamingServer[nodev1.FileChunk]) error {
	f.mu.Lock()
	f.readCalls++
	call := f.readCalls
	readErr := f.readErr
	payload := f.payload
	hash := f.hash
	dropAfter := f.dropFirstAfter
	f.lastReadOffset = req.GetOffset()
	f.mu.Unlock()

	if readErr != nil {
		return readErr
	}
	off := int(req.GetOffset())
	rem := payload[off:]
	if call == 1 && dropAfter > 0 && dropAfter < len(rem) {
		if err := stream.Send(&nodev1.FileChunk{Data: rem[:dropAfter], TotalSize: int64(len(payload)), Mode: 0o644}); err != nil {
			return err
		}
		return status.Error(codes.Unavailable, "simulated network drop")
	}
	if err := stream.Send(&nodev1.FileChunk{Data: rem, TotalSize: int64(len(payload)), Mode: 0o644, Eof: true, Sha256: hash}); err != nil {
		return err
	}
	return nil
}

func (f *fakeFileNode) WriteFile(stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse]) error {
	var buf []byte
	first := true
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			f.mu.Lock()
			f.partial = append([]byte(nil), buf...)
			f.mu.Unlock()
			return status.Error(codes.Unavailable, "stream dropped before eof")
		}
		if err != nil {
			f.mu.Lock()
			f.partial = append([]byte(nil), buf...)
			f.mu.Unlock()
			return err
		}
		if first {
			first = false
			if req.GetOffset() > 0 {
				f.mu.Lock()
				buf = append([]byte(nil), f.partial[:req.GetOffset()]...)
				f.mu.Unlock()
			}
		}
		buf = append(buf, req.GetData()...)
		if req.GetEof() {
			f.mu.Lock()
			f.writeCalls++
			if f.failFirstDigest && f.writeCalls == 1 {
				f.partial = nil
				f.mu.Unlock()
				return status.Error(codes.DataLoss, "sha256 mismatch")
			}
			f.committed = append([]byte(nil), buf...)
			f.partial = nil
			f.gotHash = req.GetSha256()
			f.mu.Unlock()
			return stream.SendAndClose(&nodev1.WriteFileResponse{
				BytesWritten: int64(len(buf)),
				Sha256:       req.GetSha256(),
			})
		}
	}
}

func TestLinkTransferStreamsAndResumesOnDisconnect(t *testing.T) {
	t.Parallel()

	c := newCore(t, nil)
	svc := &fakeFileNode{
		payload:        []byte("hello resumable streaming world"),
		hash:           "deadbeef",
		dropFirstAfter: 12,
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

	for !c.link.Connected()["alpha"] {
		if t.Context().Err() != nil {
			t.Fatal("timeout waiting for alpha tunnel")
		}
	}

	alpha := nodestest.Name(t, "alpha")
	res, err := c.link.transferWithBackoff(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "r1", 5*time.Millisecond, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("Transfer() error = %v", err)
	}
	if res.BytesWritten != int64(len(svc.payload)) || res.SHA256 != "deadbeef" || string(svc.committed) != string(svc.payload) {
		t.Fatalf("Transfer() = %+v, committed=%q", res, svc.committed)
	}
	if svc.readCalls != 2 || svc.lastReadOffset != 12 {
		t.Fatalf("expected 2 reads with resume offset 12, got calls=%d lastOffset=%d", svc.readCalls, svc.lastReadOffset)
	}

	// Non-retriable read error fails immediately without retrying.
	svc.mu.Lock()
	svc.readCalls = 0
	svc.readErr = status.Error(codes.NotFound, "missing")
	svc.mu.Unlock()
	if _, err := c.link.transferWithBackoff(t.Context(), alpha, "/none", alpha, "/out", false, "r2", 5*time.Millisecond, 20*time.Millisecond); err == nil {
		t.Fatal("Transfer(readErr) expected error")
	}
	if svc.readCalls != 1 {
		t.Fatalf("non-retriable error retried %d times, want 1", svc.readCalls)
	}

	// Digest mismatch triggers one clean restart from offset 0, and Unimplemented StatPartial falls back to 0.
	svc.mu.Lock()
	svc.readCalls = 0
	svc.writeCalls = 0
	svc.dropFirstAfter = 0
	svc.failFirstDigest = true
	svc.statUnimpl = true
	svc.readErr = nil
	svc.mu.Unlock()
	if res, err := c.link.transferWithBackoff(t.Context(), alpha, "/in.bin", alpha, "/out2.bin", true, "r-digest", 5*time.Millisecond, 20*time.Millisecond); err != nil || res.BytesWritten != int64(len(svc.payload)) {
		t.Fatalf("Transfer(digest retry) = (%+v, %v)", res, err)
	}

	// Canceled context fails fast.
	canceled, cancelNow := context.WithCancel(t.Context())
	cancelNow()
	if _, err := c.link.Transfer(canceled, alpha, "/a", alpha, "/b", false, "r3"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Transfer(canceled) error = %v, want context.Canceled", err)
	}

	// Verify exponential backoff cap and sleep cancellation.
	if got := retryDelay(1, 10*time.Millisecond, 50*time.Millisecond); got != 10*time.Millisecond {
		t.Fatalf("retryDelay(1) = %v, want 10ms", got)
	}
	if got := retryDelay(5, 10*time.Millisecond, 50*time.Millisecond); got != 50*time.Millisecond {
		t.Fatalf("retryDelay(5) = %v, want 50ms", got)
	}
	if err := sleepBackoff(canceled, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("sleepBackoff(canceled) = %v, want context.Canceled", err)
	}
}

// Pipeline: Link relay emits progress from StatPartial offset and streamed chunks
func TestPipelineLinkRelayEmitsProgressFromStatPartialOffsetAndStreamedChunks(t *testing.T) {
	t.Parallel()

	c := newCore(t, nil)
	payload := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	svc := &fakeFileNode{
		payload: payload,
		hash:    "cafebabe",
		partial: append([]byte(nil), payload[:10]...),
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

	for !c.link.Connected()["alpha"] {
		if t.Context().Err() != nil {
			t.Fatal("timeout waiting for alpha tunnel")
		}
	}

	var (
		mu     sync.Mutex
		events []nodes.TransferProgress
	)
	pctx := nodes.WithTransferProgress(t.Context(), func(p nodes.TransferProgress) {
		mu.Lock()
		events = append(events, p)
		mu.Unlock()
	})
	if same := nodes.WithTransferProgress(pctx, nil); same != pctx {
		t.Fatal("WithTransferProgress(nil) must return original context")
	}

	alpha := nodestest.Name(t, "alpha")
	res, err := c.link.Transfer(pctx, alpha, "/in.bin", alpha, "/out.bin", true, "r-prog")
	if err != nil {
		t.Fatalf("Transfer() error = %v", err)
	}
	if res.BytesWritten != int64(len(payload)) {
		t.Fatalf("BytesWritten = %d, want %d", res.BytesWritten, len(payload))
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 2 {
		t.Fatalf("events = %+v, want 2 events (initial offset + chunk)", events)
	}
	if events[0].BytesTransferred != 10 || events[0].TotalBytes != 0 || events[0].Via != "relay" {
		t.Fatalf("events[0] = %+v, want bytes=10 total=0 via=relay", events[0])
	}
	if events[1].BytesTransferred != int64(len(payload)) || events[1].TotalBytes != int64(len(payload)) || events[1].Via != "relay" {
		t.Fatalf("events[1] = %+v, want bytes=%d total=%d via=relay", events[1], len(payload), len(payload))
	}
}

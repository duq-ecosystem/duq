package link

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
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

// Pipeline: Core streams files and directories between paired nodes and server nest
func TestPipelineCoreStreamsFilesAndDirectoriesBetweenPairedNodesAndServerNest(t *testing.T) {
	t.Parallel()

	memNest := nesttest.New()
	c := newCore(t, nil, WithNestFiles(memNest))

	connectedNodes := make(chan string, 2)
	unsub := c.link.OnConnect(func(name string) {
		connectedNodes <- name
	})
	defer unsub()

	payload := []byte("universal-phone-and-server-nest-streaming-payload")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	svc := &fakeFileNode{
		payload: payload,
		hash:    hexSum,
	}
	sess := c.open(t, "alpha", alphaKey, svc)
	t.Cleanup(func() {
		sess.close()
		if err := <-sess.ended; err != nil && !errors.Is(err, context.Canceled) && status.Code(err) != codes.Canceled {
			t.Errorf("sess.ended: %v", err)
		}
	})

	select {
	case got := <-connectedNodes:
		if got != "alpha" {
			t.Fatalf("OnConnect() = %q, want alpha", got)
		}
	case <-t.Context().Done():
		t.Fatal("timeout waiting for OnConnect(alpha)")
	}

	alpha := nodestest.Name(t, "alpha")
	nestName := nodestest.Name(t, "nest")

	// Disconnected nest fails immediately with nodes.ErrNotConnected without sleeping.
	if _, err := c.link.Transfer(t.Context(), alpha, "/in.bin", nestName, "/srv/out.bin", true, "r-nest-off"); !errors.Is(err, nodes.ErrNotConnected) {
		t.Fatalf("Transfer(nest offline) = %v, want ErrNotConnected", err)
	}
	if _, err := c.link.ListDir(t.Context(), nestName, "/srv", true, 50, "r-dir-off"); !errors.Is(err, nodes.ErrNotConnected) {
		t.Fatalf("ListDir(nest offline) = %v, want ErrNotConnected", err)
	}

	// Connect nest with partial .duqpart prefix and stream node -> nest resuming from offset 10.
	memNest.Connect(nesttest.Peer{Version: "rev-nest"})
	memNest.PutPartial("/srv/out.bin", payload[:10])
	var progressSeen []nodes.TransferProgress
	progCtx := nodes.WithTransferProgress(t.Context(), func(p nodes.TransferProgress) {
		progressSeen = append(progressSeen, p)
	})
	resToNest, err := c.link.Transfer(progCtx, alpha, "/in.bin", nestName, "/srv/out.bin", true, "r-to-nest")
	if err != nil {
		t.Fatalf("Transfer(alpha -> nest) = %v", err)
	}
	if len(progressSeen) == 0 || progressSeen[0].BytesTransferred != 10 || progressSeen[0].Via != "relay" {
		t.Fatalf("Transfer(alpha -> nest) initial progress = %+v, want offset 10 via relay", progressSeen)
	}
	if resToNest.BytesWritten != int64(len(payload)) || resToNest.SHA256 != hexSum || resToNest.Via != "relay" {
		t.Fatalf("Transfer(alpha -> nest) = %+v", resToNest)
	}
	if svc.lastReadOffset != 10 {
		t.Fatalf("alpha lastReadOffset = %d, want 10", svc.lastReadOffset)
	}
	if data, _, ok := memNest.GetFile("/srv/out.bin"); !ok || string(data) != string(payload) {
		t.Fatalf("nest committed file = (%q, %t)", data, ok)
	}

	// Zero-offset transfers (no partial and 0-byte partial) start at offset 0 without spurious initial offset report.
	memNest.PutPartial("/srv/zero-part.bin", nil)
	for _, dstPath := range []string{"/srv/fresh.bin", "/srv/zero-part.bin"} {
		var zeroProg []nodes.TransferProgress
		zCtx := nodes.WithTransferProgress(t.Context(), func(p nodes.TransferProgress) {
			zeroProg = append(zeroProg, p)
		})
		if _, err := c.link.Transfer(zCtx, alpha, "/in.bin", nestName, dstPath, true, "r-zero-"+dstPath); err != nil {
			t.Fatalf("Transfer(%s) = %v", dstPath, err)
		}
		if svc.lastReadOffset != 0 || len(zeroProg) == 0 || zeroProg[0].BytesTransferred == 0 {
			t.Fatalf("Transfer(%s) lastReadOffset=%d prog=%+v", dstPath, svc.lastReadOffset, zeroProg)
		}
	}

	// ListDir on "nest" inspects files stored on the server host.
	memNest.PutFile("/srv/dir/from-nest.bin", payload, 0o640)
	listed, err := c.link.ListDir(t.Context(), nestName, "/srv/dir", true, 50, "r-list-nest")
	if err != nil || len(listed.Entries) != 1 || listed.Entries[0].Name != "from-nest.bin" {
		t.Fatalf("ListDir(nest) = (%+v, %v)", listed, err)
	}

	// Stream nest -> node with partial offset 14 on destination node.
	svc.mu.Lock()
	svc.partial = append([]byte(nil), payload[:14]...)
	svc.committed = nil
	svc.mu.Unlock()
	resFromNest, err := c.link.Transfer(t.Context(), nestName, "/srv/dir/from-nest.bin", alpha, "/phone/out.bin", true, "r-from-nest")
	if err != nil {
		t.Fatalf("Transfer(nest -> alpha) = %v", err)
	}
	if resFromNest.BytesWritten != int64(len(payload)) || resFromNest.SHA256 != hexSum || string(svc.committed) != string(payload) {
		t.Fatalf("Transfer(nest -> alpha) = %+v, committed=%q", resFromNest, svc.committed)
	}

	// Non-retriable missing file on nest fails immediately without retrying.
	if _, err := c.link.Transfer(t.Context(), nestName, "/srv/missing.bin", alpha, "/phone/miss.bin", true, "r-miss"); err == nil {
		t.Fatal("Transfer(missing on nest) expected error")
	}
}

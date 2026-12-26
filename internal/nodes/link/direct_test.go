package link

import (
	"context"
	"errors"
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

type fakeDirectNode struct {
	fakeFileNode
	directMu       sync.Mutex
	openResp       *nodev1.OpenDirectReadResponse
	openErr        error
	pullErr        error
	pullUpdates    []*nodev1.PullDirectProgress
	dropFirstPull  bool
	failFirstPull  error
	pullCalls      int
	openCalls      int
	lastPullOffset int64
}

func (f *fakeDirectNode) OpenDirectRead(_ context.Context, req *nodev1.OpenDirectReadRequest) (*nodev1.OpenDirectReadResponse, error) {
	f.directMu.Lock()
	defer f.directMu.Unlock()
	f.openCalls++
	if f.openErr != nil {
		return nil, f.openErr
	}
	if req.GetToken() == "" {
		return nil, status.Error(codes.InvalidArgument, "missing token")
	}
	return f.openResp, nil
}

func (f *fakeDirectNode) PullDirect(req *nodev1.PullDirectRequest, stream grpc.ServerStreamingServer[nodev1.PullDirectProgress]) error {
	f.directMu.Lock()
	f.pullCalls++
	call := f.pullCalls
	f.lastPullOffset = req.GetOffset()
	dropFirst := f.dropFirstPull
	failFirst := f.failFirstPull
	pullErr := f.pullErr
	updates := append([]*nodev1.PullDirectProgress(nil), f.pullUpdates...)
	payloadLen := int64(len(f.payload))
	hash := f.hash
	f.directMu.Unlock()

	if call == 1 && failFirst != nil {
		return failFirst
	}
	if call == 1 && dropFirst {
		if err := stream.Send(&nodev1.PullDirectProgress{BytesWritten: 10, TotalSize: payloadLen}); err != nil {
			return err
		}
		f.mu.Lock()
		f.partial = append([]byte(nil), f.payload[:10]...)
		f.mu.Unlock()
		return status.Error(codes.Unavailable, "lan dropped mid-stream")
	}
	if pullErr != nil {
		return pullErr
	}
	for _, u := range updates {
		if err := stream.Send(u); err != nil {
			return err
		}
	}
	return stream.Send(&nodev1.PullDirectProgress{
		BytesWritten: payloadLen,
		TotalSize:    payloadLen,
		Done:         true,
		Sha256:       hash,
	})
}

func serveFakeDirectNode(t *testing.T, svc *fakeDirectNode) (core, nodes.Name) {
	t.Helper()
	c := newCore(t, nil)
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
	return c, nodestest.Name(t, "alpha")
}

// Pipeline: Core transfers via direct LAN when reachable and reports via=lan
func TestPipelineCoreTransfersViaDirectLANWhenReachable(t *testing.T) {
	t.Parallel()

	svc := &fakeDirectNode{
		fakeFileNode: fakeFileNode{payload: []byte("fast lan payload"), hash: "cafebabe"},
		openResp:     &nodev1.OpenDirectReadResponse{Addresses: []string{"192.168.1.10:5000"}, TlsPin: "pin", TotalSize: 16, Mode: 0o644},
		pullUpdates:  []*nodev1.PullDirectProgress{{BytesWritten: 8, TotalSize: 16}},
	}
	c, alpha := serveFakeDirectNode(t, svc)

	res, err := c.link.Transfer(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "lan-1")
	if err != nil {
		t.Fatalf("Transfer() error = %v", err)
	}
	if res.Via != "lan" || res.BytesWritten != 16 || res.SHA256 != "cafebabe" {
		t.Fatalf("Transfer() = %+v, want via=lan bytes=16 sha=cafebabe", res)
	}
	if svc.readCalls != 0 {
		t.Fatalf("relay ReadFile called %d times, want 0", svc.readCalls)
	}

	// Mid-stream LAN drop after advancing bytes resumes via new StatPartial offset.
	svc.directMu.Lock()
	svc.pullCalls = 0
	svc.dropFirstPull = true
	svc.directMu.Unlock()
	svc.mu.Lock()
	svc.partial = nil
	svc.mu.Unlock()
	res, err = c.link.transferWithBackoff(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "lan-resume", 5*time.Millisecond, 10*time.Millisecond)
	if err != nil || res.Via != "lan" || svc.pullCalls != 2 || svc.lastPullOffset != 10 {
		t.Fatalf("resume Transfer() = (%+v, %v), pullCalls=%d lastOffset=%d", res, err, svc.pullCalls, svc.lastPullOffset)
	}

	// Digest mismatch on direct pull triggers one clean restart from offset 0.
	svc.directMu.Lock()
	svc.dropFirstPull = false
	svc.pullCalls = 0
	svc.failFirstPull = status.Error(codes.DataLoss, "sha256 mismatch")
	svc.directMu.Unlock()
	svc.mu.Lock()
	svc.partial = nil
	svc.mu.Unlock()
	res, err = c.link.transferWithBackoff(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "lan-digest", 5*time.Millisecond, 10*time.Millisecond)
	if err != nil || res.Via != "lan" || svc.pullCalls != 2 || svc.lastPullOffset != 0 {
		t.Fatalf("digest retry Transfer() = (%+v, %v), pullCalls=%d lastOffset=%d", res, err, svc.pullCalls, svc.lastPullOffset)
	}
}

// Pipeline: Core falls back transparently to VPS relay when LAN is unavailable and reports via=relay
func TestPipelineCoreFallsBackToVPSRelayWhenLANUnavailable(t *testing.T) {
	t.Parallel()

	svc := &fakeDirectNode{
		fakeFileNode: fakeFileNode{payload: []byte("relay fallback bytes"), hash: "beefcafe"},
		openResp:     &nodev1.OpenDirectReadResponse{Addresses: []string{"192.168.1.10:5000"}, TlsPin: "pin", TotalSize: 20, Mode: 0o644},
		pullErr:      status.Error(codes.Unavailable, "dial timed out"),
	}
	c, alpha := serveFakeDirectNode(t, svc)

	// PullDirect Unavailable at zero progress falls back to relay.
	res, err := c.link.Transfer(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "fb-1")
	if err != nil || res.Via != "relay" || res.BytesWritten != 20 || res.SHA256 != "beefcafe" || svc.readCalls != 1 {
		t.Fatalf("fallback(pull unavailable) = (%+v, %v), readCalls=%d", res, err, svc.readCalls)
	}

	// OpenDirectRead Unimplemented falls back to relay.
	svc.directMu.Lock()
	svc.openErr = status.Error(codes.Unimplemented, "old src")
	svc.directMu.Unlock()
	svc.mu.Lock()
	svc.readCalls = 0
	svc.mu.Unlock()
	res, err = c.link.Transfer(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "fb-2")
	if err != nil || res.Via != "relay" || svc.readCalls != 1 {
		t.Fatalf("fallback(open unimpl) = (%+v, %v), readCalls=%d", res, err, svc.readCalls)
	}

	// PullDirect Unimplemented falls back to relay.
	svc.directMu.Lock()
	svc.openErr = nil
	svc.pullErr = status.Error(codes.Unimplemented, "old dst")
	svc.directMu.Unlock()
	svc.mu.Lock()
	svc.readCalls = 0
	svc.mu.Unlock()
	res, err = c.link.Transfer(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "fb-3")
	if err != nil || res.Via != "relay" || svc.readCalls != 1 {
		t.Fatalf("fallback(pull unimpl) = (%+v, %v), readCalls=%d", res, err, svc.readCalls)
	}

	// Non-retriable OpenDirectRead error (e.g. missing file) fails immediately without relay.
	svc.directMu.Lock()
	svc.openErr = status.Error(codes.FailedPrecondition, "missing file")
	svc.directMu.Unlock()
	svc.mu.Lock()
	svc.readCalls = 0
	svc.mu.Unlock()
	if _, err := c.link.Transfer(t.Context(), alpha, "/none", alpha, "/out.bin", true, "fb-4"); err == nil || svc.readCalls != 0 {
		t.Fatalf("expected immediate error without relay, err=%v readCalls=%d", err, svc.readCalls)
	}

	// Empty addresses/pin from OpenDirectRead fall back to relay.
	svc.directMu.Lock()
	svc.openErr = nil
	svc.openResp = &nodev1.OpenDirectReadResponse{}
	svc.pullErr = nil
	svc.directMu.Unlock()
	svc.mu.Lock()
	svc.readCalls = 0
	svc.mu.Unlock()
	if res, err := c.link.Transfer(t.Context(), alpha, "/in.bin", alpha, "/out.bin", true, "fb-5"); err != nil || res.Via != "relay" || svc.readCalls != 1 {
		t.Fatalf("fallback(empty openResp) = (%+v, %v), readCalls=%d", res, err, svc.readCalls)
	}
}

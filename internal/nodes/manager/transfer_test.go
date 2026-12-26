package manager_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
)

type fakeTransfer struct {
	mu               sync.Mutex
	src, dst         nodes.Name
	srcPath, dstPath string
	overwrite        bool
	res              nodes.TransferResult
	err              error
	fn               func(ctx context.Context) (nodes.TransferResult, error)
}

func (f *fakeTransfer) Transfer(ctx context.Context, src nodes.Name, srcPath string, dst nodes.Name, dstPath string, overwrite bool, _ string) (nodes.TransferResult, error) {
	f.mu.Lock()
	f.src, f.srcPath, f.dst, f.dstPath, f.overwrite = src, srcPath, dst, dstPath, overwrite
	res, err, fn := f.res, f.err, f.fn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return res, err
}

// Pipeline: Manager exposes node_transfer tool without approval
func TestPipelineManagerExposesNodeTransferToolWithoutApproval(t *testing.T) {
	t.Parallel()

	notified := make(chan string, 1)
	ft := &fakeTransfer{
		res: nodes.TransferResult{BytesWritten: 4_294_967_296, SHA256: "abc123"},
	}
	mgr := manager.New(manager.Dependencies{
		Files:   ft,
		WorkCtx: t.Context(),
		Notify: func(_ context.Context, text string) {
			notified <- text
		},
	})
	t.Cleanup(mgr.Close)
	toolList, err := mgr.Tools()
	if err != nil {
		t.Fatalf("Tools() error = %v", err)
	}
	var found bool
	for _, tl := range toolList {
		if tl.Name != "node_transfer" {
			continue
		}
		found = true
		if tl.Consequences {
			t.Fatal("node_transfer must have Consequences=false")
		}
		if tl.Card != nil {
			t.Fatal("node_transfer must not define an approval Card")
		}
		raw := json.RawMessage(`{"source_node":"laptop","source_path":"/a.iso","dest_node":"nas","dest_path":"/b.iso","overwrite":true}`)
		res, err := tl.Call(t.Context(), raw)
		if err != nil || res.IsError {
			t.Fatalf("Call() = %+v, %v", res, err)
		}
		if !strings.Contains(res.Content, "started transfer tr-") || !strings.Contains(res.Content, "running in background") {
			t.Fatalf("Call() content = %q", res.Content)
		}
	}
	if !found {
		t.Fatal("node_transfer tool not found")
	}
	select {
	case msg := <-notified:
		if !strings.Contains(msg, "4294967296") || !strings.Contains(msg, "abc123") {
			t.Fatalf("Notify() = %q", msg)
		}
	case <-t.Context().Done():
		t.Fatal("timeout waiting for transfer completion notice")
	}
	ft.mu.Lock()
	if ft.src.String() != "laptop" || ft.dst.String() != "nas" || ft.srcPath != "/a.iso" || ft.dstPath != "/b.iso" || !ft.overwrite {
		t.Fatalf("Transfer args = %+v", ft)
	}
	ft.mu.Unlock()

	// Error paths: missing Files dependency, invalid node names, empty paths.
	noFiles := manager.New(manager.Dependencies{})
	t.Cleanup(noFiles.Close)
	if _, err := noFiles.Transfer(t.Context(), "laptop", "/a", "nas", "/b", false, "r1"); err == nil {
		t.Fatal("Transfer(no files) expected error")
	}
	if _, err := mgr.Transfer(t.Context(), "BAD!", "/a", "nas", "/b", false, "r2"); err == nil {
		t.Fatal("Transfer(bad src) expected error")
	}
	if _, err := mgr.Transfer(t.Context(), "laptop", "/a", "BAD!", "/b", false, "r3"); err == nil {
		t.Fatal("Transfer(bad dst) expected error")
	}
	if _, err := mgr.Transfer(t.Context(), "laptop", "", "nas", "/b", false, "r4"); err == nil {
		t.Fatal("Transfer(empty path) expected error")
	}

	// Call validation and error result paths on node_transfer tool.
	for _, tl := range toolList {
		if tl.Name != "node_transfer" {
			continue
		}
		if res, err := tl.Call(t.Context(), json.RawMessage(`{"source_node":123}`)); err != nil || !res.IsError {
			t.Fatalf("Call(wrong schema) = %+v, %v", res, err)
		}
		if res, err := tl.Call(t.Context(), json.RawMessage(`{"source_node":"laptop","source_path":"","dest_node":"nas","dest_path":"/b"}`)); err != nil || !res.IsError {
			t.Fatalf("Call(empty path) = %+v, %v", res, err)
		}
	}
}

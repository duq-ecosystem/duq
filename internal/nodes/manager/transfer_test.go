package manager_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
)

type fakeTransfer struct {
	src, dst         nodes.Name
	srcPath, dstPath string
	overwrite        bool
	res              nodes.TransferResult
	err              error
}

func (f *fakeTransfer) Transfer(_ context.Context, src nodes.Name, srcPath string, dst nodes.Name, dstPath string, overwrite bool, _ string) (nodes.TransferResult, error) {
	f.src, f.srcPath, f.dst, f.dstPath, f.overwrite = src, srcPath, dst, dstPath, overwrite
	return f.res, f.err
}

// Pipeline: Manager exposes node_transfer tool without approval
func TestPipelineManagerExposesNodeTransferToolWithoutApproval(t *testing.T) {
	t.Parallel()

	ft := &fakeTransfer{
		res: nodes.TransferResult{BytesWritten: 4_294_967_296, SHA256: "abc123"},
	}
	mgr := manager.New(manager.Dependencies{Files: ft})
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
		if !strings.Contains(res.Content, "4294967296") || !strings.Contains(res.Content, "abc123") {
			t.Fatalf("Call() content = %q", res.Content)
		}
	}
	if !found {
		t.Fatal("node_transfer tool not found")
	}
	if ft.src.String() != "laptop" || ft.dst.String() != "nas" || ft.srcPath != "/a.iso" || ft.dstPath != "/b.iso" || !ft.overwrite {
		t.Fatalf("Transfer args = %+v", ft)
	}

	// Error paths: missing Files dependency, invalid node names, empty paths, transfer failure.
	noFiles := manager.New(manager.Dependencies{})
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
		ft.err = context.DeadlineExceeded
		if res, err := tl.Call(t.Context(), json.RawMessage(`{"source_node":"laptop","source_path":"/a","dest_node":"nas","dest_path":"/b"}`)); err != nil || !res.IsError {
			t.Fatalf("Call(err) = %+v, %v", res, err)
		}
	}
}

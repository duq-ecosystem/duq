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

// Pipeline: Manager exposes owner-approved node_transfer tool
func TestPipelineManagerExposesOwnerApprovedNodeTransferTool(t *testing.T) {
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
		if !tl.Consequences {
			t.Fatal("node_transfer must have Consequences=true")
		}
		raw := json.RawMessage(`{"source_node":"laptop","source_path":"/a.iso","dest_node":"nas","dest_path":"/b.iso","overwrite":true}`)
		desc, _, refusal, err := tl.Card(t.Context(), raw)
		if err != nil || refusal != "" || !strings.Contains(desc, "/a.iso") || !strings.Contains(desc, "nas") {
			t.Fatalf("Card() = %q, %q, %v", desc, refusal, err)
		}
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
}

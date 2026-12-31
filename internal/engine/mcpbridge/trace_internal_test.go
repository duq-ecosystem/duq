package mcpbridge

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestReqMetaNilGuards(t *testing.T) {
	t.Parallel()
	if got := reqMeta(nil); got != nil {
		t.Fatalf("reqMeta(nil) = %v, want nil", got)
	}
	if got := reqMeta(&mcp.CallToolRequest{}); got != nil {
		t.Fatalf("reqMeta(empty) = %v, want nil", got)
	}
}

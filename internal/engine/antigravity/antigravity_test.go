package antigravity

import (
	"encoding/json"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
)

func TestTheAntigravityAdapterStartsTheRuntimeAgainForOtherTools(t *testing.T) {
	t.Parallel()
	offered := func(description string) mcpConfig {
		return mcpConfig{url: "http://127.0.0.1:5000/mcp", digest: toolsDigest([]tools.Tool{
			{Name: "a", Description: description, InputSchema: json.RawMessage(`{"type":"object"}`)},
			{Name: "b", Description: "Does b", InputSchema: json.RawMessage(`{"type":"object"}`)},
		})}
	}
	first := offered("Does a")
	rt := &runtime{system: "System text.", mcpURL: first.url, toolsDigest: first.digest}

	if !rt.serves("System text.", offered("Does a")) {
		t.Fatal("the runtime is not kept for the same system text, address and tools")
	}
	if rt.serves("System text.", offered("Does a otherwise")) {
		t.Fatal("the runtime is kept for a tool of another description")
	}
}

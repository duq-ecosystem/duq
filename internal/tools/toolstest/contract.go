package toolstest

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Contract runs the contract of tools.Provider on providers that newProvider returns.
func Contract(t *testing.T, newProvider func(t *testing.T) tools.Provider) {
	t.Helper()
	t.Run("list returns tools with unique non-empty names", func(t *testing.T) {
		t.Parallel()
		list, err := newProvider(t).List(t.Context())
		if err != nil {
			t.Fatalf("List returned error %v", err)
		}
		seen := make(map[string]struct{}, len(list))
		for _, tool := range list {
			if tool.Name == "" {
				t.Fatalf("List returned a tool with an empty name: %+v", tool)
			}
			if _, dup := seen[tool.Name]; dup {
				t.Fatalf("List returned duplicate tool name %q", tool.Name)
			}
			seen[tool.Name] = struct{}{}
		}
	})
	t.Run("calling an unknown tool fails or returns an error result", func(t *testing.T) {
		t.Parallel()
		p := newProvider(t)
		list, err := p.List(t.Context())
		if err != nil {
			t.Fatalf("List returned error %v", err)
		}
		const missing = "duq_unknown_tool"
		if slices.ContainsFunc(list, func(tool tools.Tool) bool { return tool.Name == missing }) {
			t.Fatalf("provider unexpectedly offers %q", missing)
		}
		res, err := p.Call(t.Context(), missing, json.RawMessage(`{}`))
		if err == nil && !res.IsError {
			t.Fatalf("Call(%q) returned %+v, nil; want an error or IsError=true", missing, res)
		}
	})
}

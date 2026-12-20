package toolstest

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Run runs the contract of tools.Provider, and of tools.Preparer when a provider is one, on providers that
// newProvider returns.
func Run(t *testing.T, newProvider func(t *testing.T) tools.Provider) {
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
	t.Run("preparing an unknown tool is a refusal", func(t *testing.T) {
		t.Parallel()
		preparingUnknown(t, newProvider(t))
	})
}

// preparingUnknown checks that p, when it is a tools.Preparer, refuses the preparation of a tool it does not offer.
func preparingUnknown(t *testing.T, p tools.Provider) {
	t.Helper()
	preparer, ok := p.(tools.Preparer)
	if !ok {
		return
	}
	const missing = "duq_unknown_tool"
	prepared, err := preparer.Prepare(t.Context(), missing, json.RawMessage(`{}`))
	var refused tools.RefusalError
	if !errors.As(err, &refused) {
		t.Fatalf("Prepare(%q) returned %+v, %v; want a refusal", missing, prepared, err)
	}
}

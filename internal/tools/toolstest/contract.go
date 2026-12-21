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
	scenarios := []struct {
		name string
		run  func(t *testing.T, p tools.Provider, list []tools.Tool)
	}{
		{"list returns tools with unique non-empty names", func(t *testing.T, _ tools.Provider, list []tools.Tool) {
			names := make([]string, 0, len(list))
			for _, tool := range list {
				names = append(names, tool.Name)
			}
			slices.Sort(names)
			if slices.Contains(names, "") || len(slices.Compact(names)) != len(list) {
				t.Fatalf("List returned the tools %+v, want unique non-empty names", list)
			}
		}},
		{"calling a tool not offered is the unknown tool's result", func(t *testing.T, p tools.Provider, list []tools.Tool) {
			const missing = "duq_unknown_tool"
			if slices.ContainsFunc(list, func(tool tools.Tool) bool { return tool.Name == missing }) {
				t.Fatalf("provider unexpectedly offers %q", missing)
			}
			res, err := p.Call(t.Context(), missing, json.RawMessage(`{}`))
			if err != nil || res != tools.UnknownTool(missing) {
				t.Fatalf("Call(%q) returned %+v, %v; want %+v", missing, res, err, tools.UnknownTool(missing))
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			p := newProvider(t)
			list, err := p.List(t.Context())
			if err != nil {
				t.Fatalf("List returned error %v", err)
			}
			scenario.run(t, p, list)
		})
	}
}

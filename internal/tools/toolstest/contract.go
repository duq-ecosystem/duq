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
		{name: "list_returns_tools_with_unique_non-empty_names", run: func(t *testing.T, _ tools.Provider, list []tools.Tool) {
			names := make([]string, 0, len(list))
			for _, tool := range list {
				names = append(names, tool.Name)
			}
			slices.Sort(names)
			if slices.Contains(names, "") || len(slices.Compact(names)) != len(list) {
				t.Errorf("List() = %+v; want tools with unique non-empty names", list)
			}
		}},
		{name: "every_listed_tool_carries_its_call", run: func(t *testing.T, _ tools.Provider, list []tools.Tool) {
			for _, tool := range list {
				if tool.Call == nil {
					t.Errorf("List() offers %q without its Call; want every tool with one", tool.Name)
				}
			}
		}},
		{name: "calling_a_tool_not_offered_is_the_unknown_tools_result", run: func(t *testing.T, p tools.Provider, list []tools.Tool) {
			const missing = "duq_unknown_tool"
			if slices.ContainsFunc(list, func(tool tools.Tool) bool { return tool.Name == missing }) {
				t.Fatalf("List() offers %q; want a provider that does not offer it", missing)
			}
			res, err := p.Call(t.Context(), missing, json.RawMessage(`{}`))
			if err != nil || !res.Equal(tools.UnknownTool(missing)) {
				t.Errorf("Call(%q) = %+v, %v; want %+v, nil", missing, res, err, tools.UnknownTool(missing))
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			p := newProvider(t)
			list, err := p.List(t.Context())
			if err != nil {
				t.Fatalf("List() = _, %v; want nil", err)
			}
			scenario.run(t, p, list)
		})
	}
}

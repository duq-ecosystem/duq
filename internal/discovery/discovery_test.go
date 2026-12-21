package discovery_test

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

var limits = discovery.Limits{Search: 5, Listing: 4096}

// names returns the names of the tools p lists.
func names(t *testing.T, p tools.Provider) []string {
	t.Helper()
	list, err := p.List(t.Context())
	if err != nil {
		t.Fatalf("List returned error %v", err)
	}
	out := make([]string, 0, len(list))
	for _, tool := range list {
		out = append(out, tool.Name)
	}
	return out
}

func TestDiscoveryKeepsTheContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		mem := toolstest.New()
		mem.Add(tools.Tool{Name: "core"}, nil)
		mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, nil)
		return discovery.New(mem, limits)
	})
}

func TestTheModelIsListedTheToolsOfTheCoreAndTheThreeToolsOfTheDiscovery(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "core"}, nil)
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, nil)
	mem.Add(tools.Tool{Name: "b_y", Deferred: true, Group: "b"}, nil)

	got := names(t, discovery.New(mem, limits))
	if want := []string{"core", "tool_search", "tool_describe", "tool_call"}; !slices.Equal(got, want) {
		t.Fatalf("List = %v, want %v", got, want)
	}
}

func TestWithoutADeferredToolNothingIsAdded(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "core"}, nil)

	got := names(t, discovery.New(mem, limits))
	if want := []string{"core"}; !slices.Equal(got, want) {
		t.Fatalf("List = %v, want %v", got, want)
	}
}

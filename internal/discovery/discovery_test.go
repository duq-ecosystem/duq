package discovery_test

import (
	"slices"
	"strings"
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

// searchDescription returns the description of tool_search a discovery with the listing limit gives over the
// deferred tools a_x, a_y and b_z.
func searchDescription(t *testing.T, listing int) string {
	t.Helper()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, nil)
	mem.Add(tools.Tool{Name: "a_y", Deferred: true, Group: "a"}, nil)
	mem.Add(tools.Tool{Name: "b_z", Deferred: true, Group: "b"}, nil)
	list, err := discovery.New(mem, discovery.Limits{Search: 5, Listing: listing}).List(t.Context())
	if err != nil {
		t.Fatalf("List returned error %v", err)
	}
	i := slices.IndexFunc(list, func(tool tools.Tool) bool { return tool.Name == "tool_search" })
	if i < 0 {
		t.Fatalf("List = %+v, want tool_search", list)
	}
	return list[i].Description
}

func TestTheDescriptionListsTheServersWithTheirTools(t *testing.T) {
	t.Parallel()
	if got := searchDescription(t, 4096); !strings.HasSuffix(got, "\na: a_x, a_y\nb: b_z") {
		t.Fatalf("the description of tool_search is %q, want it to end with the lines a: a_x, a_y and b: b_z", got)
	}
}

func TestALongListBecomesTheNumbersOfTools(t *testing.T) {
	t.Parallel()
	if got := searchDescription(t, 10); !strings.HasSuffix(got, "\na: 2 tools\nb: 1 tools") {
		t.Fatalf("the description of tool_search is %q, want it to end with the lines a: 2 tools and b: 1 tools", got)
	}
}

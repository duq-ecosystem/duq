package discovery_test

import (
	"encoding/json"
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

// call calls the tool name of p with the arguments and fails the test on an error.
func call(t *testing.T, p tools.Provider, name, arguments string) tools.Result {
	t.Helper()
	res, err := p.Call(t.Context(), name, json.RawMessage(arguments))
	if err != nil {
		t.Fatalf("Call(%s, %s) returned error %v", name, arguments, err)
	}
	return res
}

func TestAWordInTheNameCountsMoreThanOneInTheDescription(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_note", Description: "Writes a page", Deferred: true, Group: "a",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`)}, nil)
	mem.Add(tools.Tool{Name: "a_page", Description: "Reads it", Deferred: true, Group: "a",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`)}, nil)
	mem.Add(tools.Tool{Name: "b_time", Description: "Tells the time", Deferred: true, Group: "b"}, nil)

	res := call(t, discovery.New(mem, limits), "tool_search", `{"query":"Page"}`)
	want := `{"tools":[{"name":"a_page","description":"Reads it","required":["id"]},` +
		`{"name":"a_note","description":"Writes a page","required":["text"]}],"more":0}`
	if res.IsError || res.Content != want {
		t.Fatalf("tool_search returned %+v, want %s", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("the provider was called %+v, want no call", calls)
	}
}

func TestAWordMatchesTheNameOfAnArgument(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Description: "Does it", Deferred: true, Group: "a",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}}}`)}, nil)
	mem.Add(tools.Tool{Name: "a_y", Deferred: true, Group: "a"}, nil)

	res := call(t, discovery.New(mem, limits), "tool_search", `{"query":"title"}`)
	if want := `{"tools":[{"name":"a_x","description":"Does it","required":null}],"more":0}`; res.IsError || res.Content != want {
		t.Fatalf("tool_search returned %+v, want %s", res, want)
	}
}

func TestASearchReturnsNoMoreThanTheLimit(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	for _, name := range []string{"a_page_1", "a_page_2", "a_page_3"} {
		mem.Add(tools.Tool{Name: name, Deferred: true, Group: "a"}, nil)
	}

	res := call(t, discovery.New(mem, discovery.Limits{Search: 2, Listing: 4096}), "tool_search", `{"query":"page"}`)
	want := `{"tools":[{"name":"a_page_1","description":"","required":null},` +
		`{"name":"a_page_2","description":"","required":null}],"more":1}`
	if res.IsError || res.Content != want {
		t.Fatalf("tool_search returned %+v, want %s", res, want)
	}
}

func TestASearchThatFindsNothingAndAQueryWithoutAWordSaySo(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Description: "Does it", Deferred: true, Group: "a"}, nil)
	p := discovery.New(mem, limits)

	if res := call(t, p, "tool_search", `{"query":"zzz"}`); res.IsError || res.Content != `{"tools":[],"more":0}` {
		t.Fatalf("tool_search zzz returned %+v, want {\"tools\":[],\"more\":0}", res)
	}
	want := tools.Result{Content: "tool_search takes query: words of what the tool does.", IsError: true}
	if res := call(t, p, "tool_search", `{"query":"?!"}`); res != want {
		t.Fatalf("tool_search ?! returned %+v, want %+v", res, want)
	}
}

func TestASearchCutsALongDescription(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Description: strings.Repeat("é", 600), Deferred: true, Group: "a"}, nil)

	res := call(t, discovery.New(mem, limits), "tool_search", `{"query":"x"}`)
	if want := `"description":"` + strings.Repeat("é", 500) + `"`; !strings.Contains(res.Content, want) {
		t.Fatalf("tool_search returned %+v, want the description cut at 500 characters", res)
	}
}

func TestADescriptionIsTheKeptDefinition(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	description := strings.Repeat("d", 600)
	schema := `{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`
	mem.Add(tools.Tool{Name: "a_x", Description: description, InputSchema: json.RawMessage(schema), Deferred: true, Group: "a"}, nil)

	res := call(t, discovery.New(mem, limits), "tool_describe", `{"name":"a_x"}`)
	want := `{"name":"a_x","description":"` + description + `","input_schema":` + schema + `}`
	if res.IsError || res.Content != want {
		t.Fatalf("tool_describe returned %+v, want %s", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Fatalf("the provider was called %+v, want no call", calls)
	}
}

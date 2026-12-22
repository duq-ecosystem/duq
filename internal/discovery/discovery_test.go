package discovery_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

var limits = discovery.Limits{Search: 5, Listing: 4096}

// discover returns the provider of the discovery within limits over the tools of inner.
func discover(t *testing.T, inner tools.Provider, limits discovery.Limits) tools.Provider {
	t.Helper()
	d, err := discovery.New(limits)
	if err != nil {
		t.Fatalf("New() = _, %v; want nil", err)
	}
	return d.Of(inner)
}

// names returns the names of the tools p lists.
func names(t *testing.T, p tools.Provider) []string {
	t.Helper()
	list, err := p.List(t.Context())
	if err != nil {
		t.Fatalf("List() = _, %v; want nil", err)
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
		return discover(t, mem, limits)
	})
}

func TestTheModelIsListedTheToolsOfTheCoreAndTheThreeToolsOfTheDiscovery(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "core"}, nil)
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, nil)
	mem.Add(tools.Tool{Name: "b_y", Deferred: true, Group: "b"}, nil)

	got := names(t, discover(t, mem, limits))
	if want := []string{"core", "tool_search", "tool_describe", "tool_call"}; !slices.Equal(got, want) {
		t.Errorf("List() = %v; want %v", got, want)
	}
}

func TestWithoutADeferredToolNothingIsAdded(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "core"}, nil)

	got := names(t, discover(t, mem, limits))
	if want := []string{"core"}; !slices.Equal(got, want) {
		t.Errorf("List() = %v; want %v", got, want)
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
	list, err := discover(t, mem, discovery.Limits{Search: 5, Listing: listing}).List(t.Context())
	if err != nil {
		t.Fatalf("List() = _, %v; want nil", err)
	}
	i := slices.IndexFunc(list, func(tool tools.Tool) bool { return tool.Name == "tool_search" })
	if i < 0 {
		t.Fatalf("List() = %+v; want tool_search among them", list)
	}
	return list[i].Description
}

func TestTheDescriptionListsTheServersWithTheirTools(t *testing.T) {
	t.Parallel()
	if got := searchDescription(t, 4096); !strings.HasSuffix(got, "\na: a_x, a_y\nb: b_z") {
		t.Errorf("List() gave tool_search the description %q; want it to end with the lines a: a_x, a_y and b: b_z", got)
	}
}

func TestALongListBecomesTheNumbersOfTools(t *testing.T) {
	t.Parallel()
	if got := searchDescription(t, 10); !strings.HasSuffix(got, "\na: 2 tools\nb: 1 tools") {
		t.Errorf("List() gave tool_search the description %q; want it to end with the lines a: 2 tools and b: 1 tools", got)
	}
}

// Pipeline: The managing tools and the tools of the discovery are listed with their schemas as before.
func TestTheToolsOfTheDiscoveryAreListedWithTheirSchemas(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, nil)
	want := map[string]string{
		"tool_search": `{"type":"object","properties":{"query":{"type":"string","description":"English words of what the tool does"}},` +
			`"required":["query"]}`,
		"tool_describe": `{"type":"object","properties":{"name":{"type":"string","description":"The tool's name"}},"required":["name"]}`,
		"tool_call": `{"type":"object","properties":{"name":{"type":"string","description":"The tool's name"},` +
			`"arguments":{"type":"object","description":"The tool's arguments"}},"required":["name"]}`,
	}

	list, err := discover(t, mem, limits).List(t.Context())

	if err != nil || len(list) != len(want) {
		t.Fatalf("List() = %d tools, %v; want %d, nil", len(list), err, len(want))
	}
	for _, tool := range list {
		var got, expected any
		if json.Unmarshal(tool.InputSchema, &got) != nil || json.Unmarshal([]byte(want[tool.Name]), &expected) != nil || !reflect.DeepEqual(got, expected) {
			t.Errorf("the schema of %s = %s; want %s", tool.Name, tool.InputSchema, want[tool.Name])
		}
	}
}

// call calls the tool name of p with the arguments and fails the test on an error.
func call(t *testing.T, p tools.Provider, name, arguments string) tools.Result {
	t.Helper()
	res, err := p.Call(t.Context(), name, json.RawMessage(arguments))
	if err != nil {
		t.Fatalf("Call(%s, %s) = _, %v; want nil", name, arguments, err)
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

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"Page"}`)
	want := `{"tools":[{"name":"a_page","description":"Reads it","required":["id"]},` +
		`{"name":"a_note","description":"Writes a page","required":["text"]}],"more":0}`
	if res != (tools.Result{Content: want}) {
		t.Errorf("Call(tool_search, Page) = %+v; want %s", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_search, Page) called the provider %+v; want no call", calls)
	}
}

func TestAWordMatchesTheNameOfAnArgument(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Description: "Does it", Deferred: true, Group: "a",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}}}`)}, nil)
	mem.Add(tools.Tool{Name: "a_y", Deferred: true, Group: "a"}, nil)

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"title"}`)
	if want := `{"tools":[{"name":"a_x","description":"Does it","required":null}],"more":0}`; res != (tools.Result{Content: want}) {
		t.Errorf("Call(tool_search, title) = %+v; want %s", res, want)
	}
}

func TestASearchReturnsNoMoreThanTheLimit(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	for _, name := range []string{"a_page_1", "a_page_2", "a_page_3"} {
		mem.Add(tools.Tool{Name: name, Deferred: true, Group: "a"}, nil)
	}

	res := call(t, discover(t, mem, discovery.Limits{Search: 2, Listing: 4096}), "tool_search", `{"query":"page"}`)
	want := `{"tools":[{"name":"a_page_1","description":"","required":null},` +
		`{"name":"a_page_2","description":"","required":null}],"more":1}`
	if res != (tools.Result{Content: want}) {
		t.Errorf("Call(tool_search, page) = %+v; want %s", res, want)
	}
}

func TestASearchThatFindsNothingAndAQueryWithoutAWordSaySo(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Description: "Does it", Deferred: true, Group: "a"}, nil)
	p := discover(t, mem, limits)

	nothing := tools.Result{Content: `{"tools":[],"more":0}`}
	if res := call(t, p, "tool_search", `{"query":"zzz"}`); res != nothing {
		t.Errorf("Call(tool_search, zzz) = %+v; want %+v", res, nothing)
	}
	want := tools.Result{Content: "tool_search takes query: words of what the tool does.", IsError: true}
	if res := call(t, p, "tool_search", `{"query":"?!"}`); res != want {
		t.Errorf("Call(tool_search, ?!) = %+v; want %+v", res, want)
	}
}

func TestASearchCutsALongDescription(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Description: strings.Repeat("é", 600), Deferred: true, Group: "a"}, nil)

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"x"}`)
	if want := `"description":"` + strings.Repeat("é", 500) + `"`; !strings.Contains(res.Content, want) {
		t.Errorf("Call(tool_search, x) = %+v; want %s in it, the description cut at 500 characters", res, want)
	}
}

func TestADescriptionIsTheKeptDefinition(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	description := strings.Repeat("d", 600)
	schema := `{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`
	mem.Add(tools.Tool{Name: "a_x", Description: description, InputSchema: json.RawMessage(schema), Deferred: true, Group: "a"}, nil)

	res := call(t, discover(t, mem, limits), "tool_describe", `{"name":"a_x"}`)
	want := `{"name":"a_x","description":"` + description + `","input_schema":` + schema + `}`
	if res != (tools.Result{Content: want}) {
		t.Errorf("Call(tool_describe, a_x) = %+v; want %s", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_describe, a_x) called the provider %+v; want no call", calls)
	}
}

func TestACallReachesTheToolWithItsArguments(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, func(_ context.Context, arguments json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "ran with " + string(arguments)}, nil
	})
	p := discover(t, mem, limits)

	if res, want := call(t, p, "tool_call", `{"name":"a_x","arguments":{"q":1}}`), (tools.Result{Content: `ran with {"q":1}`}); res != want {
		t.Errorf("Call(tool_call, a_x with {q: 1}) = %+v; want the tool's own result %+v", res, want)
	}
	if res, want := call(t, p, "tool_call", `{"name":"a_x"}`), (tools.Result{Content: `ran with {}`}); res != want {
		t.Errorf("Call(tool_call, a_x) = %+v; want the tool's own result %+v", res, want)
	}
	want := []toolstest.Call{
		{Name: "a_x", Arguments: json.RawMessage(`{"q":1}`)},
		{Name: "a_x", Arguments: json.RawMessage(`{}`)},
	}
	if calls := mem.Calls(); !reflect.DeepEqual(calls, want) {
		t.Errorf("the two Calls of tool_call called the provider %+v; want %+v", calls, want)
	}
}

// recorded is the recorder of a turn's pending approvals.
type recorded []approval.Pending

func (r *recorded) Record(_ context.Context, p approval.Pending) error {
	*r = append(*r, p)
	return nil
}

func TestACallOfAToolWithConsequencesBecomesItsPendingApproval(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Description: "Does x", Consequences: true, Deferred: true, Group: "a"}, nil)
	var pending recorded
	p := discover(t, approval.NewGate(mem).ForTurn(&pending, func() string { return "1-1" }), limits)

	call(t, p, "tool_call", `{"name":"a_x","arguments":{"q":1}}`)

	want := recorded{{ID: "1-1", Tool: "a_x", Description: "Does x", Arguments: json.RawMessage(`{"q":1}`)}}
	if !reflect.DeepEqual(pending, want) || len(mem.Calls()) != 0 {
		t.Errorf("Call(tool_call, a_x) recorded %+v and called %+v; want %+v and no call", pending, mem.Calls(), want)
	}
}

func TestPipelineArgumentsAreCheckedThroughTheWholeSchema(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a", InputSchema: json.RawMessage(`{"type":"object","properties":` +
		`{"page":{"type":"object","properties":{"size":{"type":"integer","minimum":1}},"required":["size"]}},"required":["page"]}`)}, nil)

	res := call(t, discover(t, mem, limits), "tool_call", `{"name":"a_x","arguments":{"page":{"size":0}}}`)
	if !res.IsError || !strings.HasPrefix(res.Content, "a_x: ") {
		t.Errorf("Call(tool_call, a_x with size 0) = %+v; want an error that begins with a_x: ", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_call, a_x with size 0) called the provider %+v; want no call", calls)
	}
}

// requiresQ is the schema of a tool that requires the string q.
const requiresQ = `{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`

func TestPipelineAFoundToolCalledByItsOwnNameWithArgumentsThatDoNotFitCallsNothing(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a", InputSchema: json.RawMessage(requiresQ)}, nil)

	res := call(t, discover(t, mem, limits), "a_x", `{"q":1}`)

	if !res.IsError || !strings.HasPrefix(res.Content, "a_x: ") {
		t.Errorf("Call(a_x, {q: 1}) = %+v; want an error that begins with a_x: ", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(a_x, {q: 1}) called the provider %+v; want no call", calls)
	}
}

func TestPipelineAFoundToolCalledByItsOwnNameWithArgumentsThatFitRuns(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a", InputSchema: json.RawMessage(requiresQ)},
		func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "found"}, nil
		})

	res := call(t, discover(t, mem, limits), "a_x", `{"q":"w"}`)

	if res != (tools.Result{Content: "found"}) {
		t.Errorf("Call(a_x, {q: w}) = %+v; want the tool's own result", res)
	}
	if calls, want := mem.Calls(), []toolstest.Call{{Name: "a_x", Arguments: json.RawMessage(`{"q":"w"}`)}}; !reflect.DeepEqual(calls, want) {
		t.Errorf("Call(a_x, {q: w}) called the provider %+v; want %+v", calls, want)
	}
}

func TestANameThatIsNotFoundCallsNothing(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "core"}, nil)
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, nil)
	p := discover(t, mem, limits)

	if res, want := call(t, p, "tool_call", `{"name":"core","arguments":{}}`),
		(tools.Result{Content: "No tool core. Find tools with tool_search.", IsError: true}); res != want {
		t.Errorf("Call(tool_call, core) = %+v; want %+v", res, want)
	}
	if res, want := call(t, p, "tool_describe", `{"name":"zzz"}`),
		(tools.Result{Content: "No tool zzz. Find tools with tool_search.", IsError: true}); res != want {
		t.Errorf("Call(tool_describe, zzz) = %+v; want %+v", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_call, core) and Call(tool_describe, zzz) called the provider %+v; want no call", calls)
	}
}

func TestPipelineACallOfAToolWithAnUnreadableSchemaIsRefused(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"$ref":"#/$defs/missing"}}}`)}, nil)

	res := call(t, discover(t, mem, limits), "tool_call", `{"name":"a_x","arguments":{"q":1}}`)

	if !res.IsError || !strings.HasPrefix(res.Content, "the schema of a_x cannot be read: ") {
		t.Errorf("Call(tool_call, a_x) = %+v; want an error that names the tool and the cause", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_call, a_x) called the provider %+v; want no call", calls)
	}
}

func TestPipelineASearchPassesAToolWithAnUnreadableSchema(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_bad", Deferred: true, Group: "a", InputSchema: json.RawMessage(`{"type":"object","properties":[]}`)}, nil)

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"bad"}`)

	if want := `{"tools":[{"name":"a_bad","description":"","required":null}],"more":0}`; res != (tools.Result{Content: want}) {
		t.Errorf("Call(tool_search, bad) = %+v; want %s", res, want)
	}
}

func TestArgumentsThatAreNotJSONAreNamedAndCallNothing(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "a_x", Deferred: true, Group: "a"}, nil)

	res := call(t, discover(t, mem, limits), "tool_call", `{"name":"a_x","arguments":`)

	if !res.IsError || !strings.HasPrefix(res.Content, "The arguments of tool_call are not JSON: ") {
		t.Errorf("Call(tool_call, unfinished JSON) = %+v; want an error that says its arguments are not JSON", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_call, unfinished JSON) called the provider %+v; want no call", calls)
	}
}

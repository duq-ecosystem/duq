package discovery_test

import (
	"context"
	"encoding/json"
	"errors"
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

// discover returns the provider of the discovery within limits over the source inner.
func discover(t *testing.T, inner tools.Source, limits discovery.Limits) tools.Provider {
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

// Pipeline: The discovery keeps the contract of a tools provider.
func TestDiscoveryKeepsTheContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		mem := toolstest.New()
		mem.Add(tools.Tool{Name: "core"}, nil)
		mem.AddGroupTool("a", tools.Tool{Name: "a_x"}, nil)
		return discover(t, mem, limits)
	})
}

// Pipeline: The model is listed the tools of the core and the three tools of the discovery.
func TestTheModelIsListedTheToolsOfTheCoreAndTheThreeToolsOfTheDiscovery(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "core"}, nil)
	reads := 0
	mem.AddGroup(tools.Group{Name: "a", Read: func(context.Context) ([]tools.Tool, string, error) { reads++; return nil, "", nil }})
	mem.AddGroup(tools.Group{Name: "b", Read: func(context.Context) ([]tools.Tool, string, error) { reads++; return nil, "", nil }})

	got := names(t, discover(t, mem, limits))
	if want := []string{"core", "tool_search", "tool_describe", "tool_call"}; !slices.Equal(got, want) || reads != 0 {
		t.Errorf("List() = %v, reads=%d; want %v, 0", got, reads, want)
	}
}

// Pipeline: Without a deferred tool nothing is added.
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
// held tools a_x, a_y and b_z.
func searchDescription(t *testing.T, listing int) string {
	t.Helper()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x"}, nil)
	mem.AddGroupTool("a", tools.Tool{Name: "a_y"}, nil)
	mem.AddGroupTool("b", tools.Tool{Name: "b_z"}, nil)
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

// Pipeline: The description lists the servers with their tools.
func TestTheDescriptionListsTheServersWithTheirTools(t *testing.T) {
	t.Parallel()
	if got := searchDescription(t, 4096); !strings.HasSuffix(got, "\na: a_x, a_y\nb: b_z") {
		t.Errorf("List() gave tool_search the description %q; want it to end with the lines a: a_x, a_y and b: b_z", got)
	}
}

// Pipeline: An unread server is named without asking it.
func TestAnUnreadServerIsNamedWithoutAskingIt(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	reads := 0
	mem.AddGroup(tools.Group{Name: "a", Read: func(context.Context) ([]tools.Tool, string, error) { reads++; return nil, "", nil }})
	mem.AddGroupTool("b", tools.Tool{Name: "b_z"}, nil)

	list, err := discover(t, mem, limits).List(t.Context())
	if err != nil || reads != 0 {
		t.Fatalf("List() = _, %v, reads=%d; want nil, 0", err, reads)
	}
	if got := list[0].Description; !strings.HasSuffix(got, "\na: not read yet, a search reads it\nb: b_z") {
		t.Errorf("tool_search description = %q; want unread notice for a and b_z for b", got)
	}
	// Over the listing limit, unread groups keep their notice while held groups show counts.
	shortList, err := discover(t, mem, discovery.Limits{Search: 5, Listing: 10}).List(t.Context())
	if err != nil {
		t.Fatalf("List(short) = _, %v; want nil", err)
	}
	if got := shortList[0].Description; !strings.HasSuffix(got, "\na: not read yet, a search reads it\nb: 1 tool") {
		t.Errorf("tool_search short description = %q; want unread notice for a and 1 tool for b", got)
	}
}

// Pipeline: A long list becomes the numbers of tools.
func TestALongListBecomesTheNumbersOfTools(t *testing.T) {
	t.Parallel()
	if got := searchDescription(t, 10); !strings.HasSuffix(got, "\na: 2 tools\nb: 1 tool") {
		t.Errorf("List() gave tool_search the description %q; want it to end with the lines a: 2 tools and b: 1 tool", got)
	}
}

// Pipeline: The managing tools and the tools of the discovery are listed with their schemas as before.
func TestTheToolsOfTheDiscoveryAreListedWithTheirSchemas(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x"}, nil)
	want := map[string]string{
		"tool_search": `{"type":"object","properties":{"query":{"type":"string","description":"English words of what the tool does"},` +
			`"server":{"type":"string","description":"Optional server name to search only that server"}},"required":["query"]}`,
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

// Pipeline: A word in the name counts more than one in the description.
func TestAWordInTheNameCountsMoreThanOneInTheDescription(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_note", Description: "Writes a page",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`)}, nil)
	mem.AddGroupTool("a", tools.Tool{Name: "a_page", Description: "Reads it",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`)}, nil)
	mem.AddGroupTool("b", tools.Tool{Name: "b_time", Description: "Tells the time"}, nil)

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"Page"}`)
	want := `{"tools":[{"name":"a_page","description":"Reads it","required":["id"]},` +
		`{"name":"a_note","description":"Writes a page","required":["text"]}],"more":0}`
	if !res.Equal(tools.Result{Content: want}) {
		t.Errorf("Call(tool_search, Page) = %+v; want %s", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_search, Page) called the provider %+v; want no call", calls)
	}
}

// Pipeline: A word matches the name of an argument.
func TestAWordMatchesTheNameOfAnArgument(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x", Description: "Does it",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}}}`)}, nil)
	mem.AddGroupTool("a", tools.Tool{Name: "a_y"}, nil)

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"title"}`)
	if want := `{"tools":[{"name":"a_x","description":"Does it","required":null}],"more":0}`; !res.Equal(tools.Result{Content: want}) {
		t.Errorf("Call(tool_search, title) = %+v; want %s", res, want)
	}
}

// Pipeline: A search returns no more than the limit.
func TestASearchReturnsNoMoreThanTheLimit(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	for _, name := range []string{"a_page_1", "a_page_2", "a_page_3"} {
		mem.AddGroupTool("a", tools.Tool{Name: name}, nil)
	}

	res := call(t, discover(t, mem, discovery.Limits{Search: 2, Listing: 4096}), "tool_search", `{"query":"page"}`)
	want := `{"tools":[{"name":"a_page_1","description":"","required":null},` +
		`{"name":"a_page_2","description":"","required":null}],"more":1}`
	if !res.Equal(tools.Result{Content: want}) {
		t.Errorf("Call(tool_search, page) = %+v; want %s", res, want)
	}
}

// Pipeline: A search that finds nothing and a query without a word say so.
func TestASearchThatFindsNothingAndAQueryWithoutAWordSaySo(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x", Description: "Does it"}, nil)
	p := discover(t, mem, limits)

	nothing := tools.Result{Content: `{"tools":[],"more":0}`}
	if res := call(t, p, "tool_search", `{"query":"zzz"}`); !res.Equal(nothing) {
		t.Errorf("Call(tool_search, zzz) = %+v; want %+v", res, nothing)
	}
	want := tools.Result{Content: "tool_search takes query: words of what the tool does.", IsError: true}
	if res := call(t, p, "tool_search", `{"query":"?!"}`); !res.Equal(want) {
		t.Errorf("Call(tool_search, ?!) = %+v; want %+v", res, want)
	}
}

// Pipeline: A search cuts a long description.
func TestASearchCutsALongDescription(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x", Description: strings.Repeat("é", 600)}, nil)

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"x"}`)
	if want := `"description":"` + strings.Repeat("é", 500) + `"`; !strings.Contains(res.Content, want) {
		t.Errorf("Call(tool_search, x) = %+v; want %s in it, the description cut at 500 characters", res, want)
	}
}

// Pipeline: A search targeting one server reads only that server.
func TestASearchTargetingOneServerReadsOnlyThatServerAndUnknownServerNamesGroups(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	var readA, readB int
	mem.AddGroup(tools.Group{Name: "a", Read: func(context.Context) ([]tools.Tool, string, error) {
		readA++
		return []tools.Tool{{Name: "a_find", Description: "Find"}}, "", nil
	}})
	mem.AddGroup(tools.Group{Name: "b", Read: func(context.Context) ([]tools.Tool, string, error) {
		readB++
		return []tools.Tool{{Name: "b_find", Description: "Find"}}, "", nil
	}})
	p := discover(t, mem, limits)

	res := call(t, p, "tool_search", `{"query":"find","server":"a"}`)
	if res.IsError || !strings.Contains(res.Content, "a_find") || strings.Contains(res.Content, "b_find") || readA != 1 || readB != 0 {
		t.Errorf("Call(tool_search, server=a) = %+v, readA=%d, readB=%d; want a_find only and readB=0", res, readA, readB)
	}

	unknown := call(t, p, "tool_search", `{"query":"find","server":"zzz"}`)
	if !unknown.IsError || !strings.Contains(unknown.Content, "a, b") {
		t.Errorf("Call(tool_search, server=zzz) = %+v; want error naming groups a, b", unknown)
	}
}

// Pipeline: A search reports servers that failed to answer.
func TestASearchWithoutServerReadsAllGroupsSideBySideAndReportsFailures(t *testing.T) {
	t.Parallel()
	aStarted, bStarted := make(chan struct{}), make(chan struct{})
	mem := toolstest.New()
	mem.AddGroup(tools.Group{Name: "a", Read: func(context.Context) ([]tools.Tool, string, error) {
		close(aStarted)
		<-bStarted
		return nil, "A did not answer: timeout", nil
	}})
	mem.AddGroup(tools.Group{Name: "b", Read: func(context.Context) ([]tools.Tool, string, error) {
		close(bStarted)
		<-aStarted
		return []tools.Tool{{Name: "b_find", Description: "Find"}}, "", nil
	}})

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"find"}`)
	want := `{"tools":[{"name":"b_find","description":"Find","required":null}],"more":0,"failed":[{"server":"a","error":"A did not answer: timeout"}]}`
	if !res.Equal(tools.Result{Content: want}) {
		t.Errorf("Call(tool_search) = %+v; want %s", res, want)
	}
}

func TestASearchReturnsErrorResultWhenNoGroupCouldBeRead(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroup(tools.Group{Name: "a", Read: func(context.Context) ([]tools.Tool, string, error) {
		return nil, "A did not answer: timeout", nil
	}})

	res := call(t, discover(t, mem, limits), "tool_search", `{"query":"find"}`)
	if !res.IsError || !strings.Contains(res.Content, `"failed":[{"server":"a","error":"A did not answer: timeout"}]`) {
		t.Errorf("Call(tool_search) = %+v; want IsError=true with failed array", res)
	}
}

// Pipeline: A description is the kept definition.
func TestADescriptionIsTheKeptDefinition(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	description := strings.Repeat("d", 600)
	schema := `{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`
	mem.AddGroupTool("a", tools.Tool{Name: "a_x", Description: description, InputSchema: json.RawMessage(schema)}, nil)

	res := call(t, discover(t, mem, limits), "tool_describe", `{"name":"a_x"}`)
	want := `{"name":"a_x","description":"` + description + `","input_schema":` + schema + `}`
	if !res.Equal(tools.Result{Content: want}) {
		t.Errorf("Call(tool_describe, a_x) = %+v; want %s", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_describe, a_x) called the provider %+v; want no call", calls)
	}
}

func TestToolDescribeAndToolCallReadOnlyTargetGroupWhenUnread(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	var readA, readB, ranA int
	mem.AddGroup(tools.Group{Name: "a", Read: func(context.Context) ([]tools.Tool, string, error) {
		readA++
		return []tools.Tool{{Name: "a_x", Description: "Does x", Call: func(_ context.Context, args json.RawMessage) (tools.Result, error) {
			ranA++
			return tools.Result{Content: "ok " + string(args)}, nil
		}}}, "", nil
	}})
	mem.AddGroup(tools.Group{Name: "b", Read: func(context.Context) ([]tools.Tool, string, error) {
		readB++
		return nil, "", errors.New("should not read b")
	}})
	mem.AddGroup(tools.Group{Name: "down", Read: func(context.Context) ([]tools.Tool, string, error) {
		return nil, "Down did not answer: boom", nil
	}})
	p := discover(t, mem, limits)

	desc := call(t, p, "tool_describe", `{"name":"a_x"}`)
	if desc.IsError || !strings.Contains(desc.Content, `"name":"a_x"`) || readA != 1 || readB != 0 {
		t.Errorf("tool_describe(a_x) = %+v, readA=%d, readB=%d", desc, readA, readB)
	}
	got := call(t, p, "tool_call", `{"name":"a_x","arguments":{"q":1}}`)
	if got.IsError || got.Content != `ok {"q":1}` || ranA != 1 || readB != 0 {
		t.Errorf("tool_call(a_x) = %+v, ranA=%d, readB=%d", got, ranA, readB)
	}
	ref := call(t, p, "tool_call", `{"name":"down_x"}`)
	if !ref.IsError || ref.Content != "Down did not answer: boom" {
		t.Errorf("tool_call(down_x) = %+v; want refusal error result", ref)
	}
}

// Pipeline: A call reaches the tool with its arguments.
func TestACallReachesTheToolWithItsArguments(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x"}, func(_ context.Context, arguments json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "ran with " + string(arguments)}, nil
	})
	p := discover(t, mem, limits)

	if res, want := call(t, p, "tool_call", `{"name":"a_x","arguments":{"q":1}}`), (tools.Result{Content: `ran with {"q":1}`}); !res.Equal(want) {
		t.Errorf("Call(tool_call, a_x with {q: 1}) = %+v; want the tool's own result %+v", res, want)
	}
	if res, want := call(t, p, "tool_call", `{"name":"a_x"}`), (tools.Result{Content: `ran with {}`}); !res.Equal(want) {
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

// Pipeline: A call of a tool with consequences becomes its pending approval.
// Pipeline: A tool found by a search passes the gate as the tool it names.
func TestACallOfAToolWithConsequencesBecomesItsPendingApproval(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x", Description: "Does x", Consequences: true}, nil)
	var pending []approval.Pending
	p := discover(t, approval.NewGate(mem).ForTurn(func(p approval.Pending) { pending = append(pending, p) }), limits)

	call(t, p, "tool_call", `{"name":"a_x","arguments":{"q":1}}`)

	want := []approval.Pending{{Tool: "a_x", Description: "Does x", Arguments: json.RawMessage(`{"q":1}`)}}
	if !reflect.DeepEqual(pending, want) || len(mem.Calls()) != 0 {
		t.Errorf("Call(tool_call, a_x) recorded %+v and called %+v; want %+v and no call", pending, mem.Calls(), want)
	}
}

type countedSource struct {
	inner tools.Source
	lists int
}

func (c *countedSource) List(ctx context.Context) ([]tools.Tool, error) {
	c.lists++
	return c.inner.List(ctx)
}

func (c *countedSource) Groups(ctx context.Context) ([]tools.Group, error) {
	return c.inner.Groups(ctx)
}

// Pipeline: A tool found once is called without being found again.
func TestACallThroughTheDiscoveryAndTheGateListsTheProviderOnce(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x"}, nil)
	counted := &countedSource{inner: mem}
	p := discover(t, approval.NewGate(counted).ForTurn(func(approval.Pending) {}), limits)

	res := call(t, p, "tool_call", `{"name":"a_x","arguments":{"q":1}}`)

	if calls := mem.Calls(); res.IsError || len(calls) != 1 || counted.lists != 1 {
		t.Errorf("Call(tool_call, a_x) = %+v, called %+v after %d lists of the source; want the tool called once after one list",
			res, calls, counted.lists)
	}
}

// Pipeline: Arguments that do not fit the schema call nothing.
func TestPipelineArgumentsAreCheckedThroughTheWholeSchema(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x", InputSchema: json.RawMessage(`{"type":"object","properties":` +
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

// Pipeline: A deferred tool called by its own name is not offered.
func TestPipelineADeferredToolCalledByItsOwnNameIsNotOfferedAndCallsNothing(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x", InputSchema: json.RawMessage(requiresQ)}, nil)

	res := call(t, discover(t, mem, limits), "a_x", `{"q":"w"}`)

	if !res.Equal(tools.UnknownTool("a_x")) {
		t.Errorf("Call(a_x, {q: w}) = %+v; want %+v", res, tools.UnknownTool("a_x"))
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(a_x, {q: w}) called the provider %+v; want no call", calls)
	}
}

// Pipeline: A name that is not found calls nothing.
func TestANameThatIsNotFoundCallsNothing(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "core"}, nil)
	mem.AddGroupTool("a", tools.Tool{Name: "a_x"}, nil)
	p := discover(t, mem, limits)

	if res, want := call(t, p, "tool_call", `{"name":"core","arguments":{}}`),
		(tools.Result{Content: "No tool core. Find tools with tool_search.", IsError: true}); !res.Equal(want) {
		t.Errorf("Call(tool_call, core) = %+v; want %+v", res, want)
	}
	if res, want := call(t, p, "tool_describe", `{"name":"zzz"}`),
		(tools.Result{Content: "No tool zzz. Find tools with tool_search.", IsError: true}); !res.Equal(want) {
		t.Errorf("Call(tool_describe, zzz) = %+v; want %+v", res, want)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_call, core) and Call(tool_describe, zzz) called the provider %+v; want no call", calls)
	}
}

func TestPipelineACallOfAToolWithAnUnreadableSchemaIsRefused(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"$ref":"#/$defs/missing"}}}`)}, nil)

	res, err := discover(t, mem, limits).Call(t.Context(), "tool_call", json.RawMessage(`{"name":"a_x","arguments":{"q":1}}`))

	if err == nil || !strings.HasPrefix(err.Error(), "the schema of a_x cannot be read: ") || !res.Equal(tools.Result{}) {
		t.Errorf("Call(tool_call, a_x) = %+v, %v; want no result and an error that names the tool and the cause", res, err)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_call, a_x) called the provider %+v; want no call", calls)
	}
}

func TestPipelineASearchOverAToolWithAnUnreadableSchemaFailsWithItsName(t *testing.T) {
	t.Parallel()
	for _, schema := range []string{`{"type":"object","properties":[]}`, `true`} {
		mem := toolstest.New()
		mem.AddGroupTool("a", tools.Tool{Name: "a_bad", InputSchema: json.RawMessage(schema)}, nil)

		res, err := discover(t, mem, limits).Call(t.Context(), "tool_search", json.RawMessage(`{"query":"bad"}`))

		if err == nil || !strings.HasPrefix(err.Error(), "the schema of a_bad cannot be read: ") || !res.Equal(tools.Result{}) {
			t.Errorf("Call(tool_search, bad, %s) = %+v, %v; want no result and an error that names the tool and the cause", schema, res, err)
		}
	}
}

// Pipeline: Arguments that are not JSON are named and call nothing.
func TestArgumentsThatAreNotJSONAreNamedAndCallNothing(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroupTool("a", tools.Tool{Name: "a_x"}, nil)

	res := call(t, discover(t, mem, limits), "tool_call", `{"name":"a_x","arguments":`)

	if !res.IsError || !strings.HasPrefix(res.Content, "The arguments of tool_call are not JSON: ") {
		t.Errorf("Call(tool_call, unfinished JSON) = %+v; want an error that says its arguments are not JSON", res)
	}
	if calls := mem.Calls(); len(calls) != 0 {
		t.Errorf("Call(tool_call, unfinished JSON) called the provider %+v; want no call", calls)
	}
}

type failingSource struct {
	listErr, groupsErr error
}

func (f failingSource) List(context.Context) ([]tools.Tool, error) { return nil, f.listErr }

func (f failingSource) Groups(context.Context) ([]tools.Group, error) { return nil, f.groupsErr }

func TestListReturnsInnerAndGroupsErrors(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	if _, err := discover(t, failingSource{listErr: boom}, limits).List(t.Context()); !errors.Is(err, boom) {
		t.Errorf("List() listErr = %v; want %v", err, boom)
	}
	if _, err := discover(t, failingSource{groupsErr: boom}, limits).List(t.Context()); !errors.Is(err, boom) {
		t.Errorf("List() groupsErr = %v; want %v", err, boom)
	}
	mem := toolstest.New()
	mem.AddGroup(tools.Group{Name: "a", Read: func(context.Context) ([]tools.Tool, string, error) {
		return nil, "", boom
	}})
	p := discover(t, mem, limits)
	if _, err := p.Call(t.Context(), "tool_search", json.RawMessage(`{"query":"x"}`)); !errors.Is(err, boom) {
		t.Errorf("tool_search err = %v; want %v", err, boom)
	}
	if _, err := p.Call(t.Context(), "tool_call", json.RawMessage(`{"name":"a_x"}`)); !errors.Is(err, boom) {
		t.Errorf("tool_call err = %v; want %v", err, boom)
	}
}

// Pipeline: Search and describe surface non-empty group instructions without mutating groups without them
func TestPipelineSearchAndDescribeSurfaceNonEmptyGroupInstructionsWithoutMutatingGroupsWithoutThem(t *testing.T) {
	t.Parallel()
	mem := toolstest.New()
	mem.AddGroup(tools.Group{
		Name:         "hub",
		Instructions: func() string { return "Coordinator protocol" },
		Read: func(context.Context) ([]tools.Tool, string, error) {
			return []tools.Tool{{Name: "hub_card", Description: "Manage card"}}, "", nil
		},
	})
	mem.AddGroup(tools.Group{
		Name: "plain",
		Held: []tools.Tool{{Name: "plain_note", Description: "Manage note"}},
	})
	mem.AddGroup(tools.Group{
		Name:         "blank",
		Instructions: func() string { return "   " },
		Held:         []tools.Tool{{Name: "blank_item", Description: "Manage blank"}},
	})
	mem.AddGroup(tools.Group{
		Name:         "down",
		Instructions: func() string { return "Down instructions" },
		Read: func(context.Context) ([]tools.Tool, string, error) {
			return nil, "down did not answer", nil
		},
	})
	p := discover(t, mem, limits)

	searchRes := call(t, p, "tool_search", `{"query":"manage"}`)
	if searchRes.IsError || !strings.Contains(searchRes.Content, `"instructions":{"hub":"Coordinator protocol"}`) || strings.Contains(searchRes.Content, `"plain":""`) {
		t.Errorf("tool_search = %+v; want hub instructions only", searchRes)
	}

	hubDesc := call(t, p, "tool_describe", `{"name":"hub_card"}`)
	if hubDesc.IsError || !strings.Contains(hubDesc.Content, `"instructions":"Coordinator protocol"`) {
		t.Errorf("tool_describe(hub_card) = %+v; want instructions field", hubDesc)
	}

	plainDesc := call(t, p, "tool_describe", `{"name":"plain_note"}`)
	if plainDesc.IsError || strings.Contains(plainDesc.Content, `"instructions"`) {
		t.Errorf("tool_describe(plain_note) = %+v; want instructions omitted", plainDesc)
	}
}

// Pipeline: Group notes appear on unread, full, and collapsed server lines
func TestPipelineGroupNotesAppearOnUnreadFullAndCollapsedServerLines(t *testing.T) {
	t.Parallel()
	const acctNote = "accounts: a@example.com (default), b@example.com"
	mem := toolstest.New()
	reads := 0
	mem.AddGroup(tools.Group{
		Name: "gmail",
		Note: "  " + acctNote + "  ",
		Read: func(context.Context) ([]tools.Tool, string, error) {
			reads++
			return nil, "", nil
		},
	})
	mem.AddGroup(tools.Group{
		Name: "cal",
		Note: acctNote,
		Held: []tools.Tool{{Name: "cal_a"}, {Name: "cal_b"}},
	})
	mem.AddGroup(tools.Group{
		Name: "one",
		Note: acctNote,
		Held: []tools.Tool{{Name: "one_a"}},
	})
	mem.AddGroup(tools.Group{
		Name: "plain",
		Note: "   ",
		Held: []tools.Tool{{Name: "plain_a"}},
	})

	fullList, err := discover(t, mem, discovery.Limits{Search: 5, Listing: 4096}).List(t.Context())
	if err != nil || reads != 0 {
		t.Fatalf("List(full) = _, %v, reads=%d; want nil, 0", err, reads)
	}
	wantFull := "\ngmail: not read yet, a search reads it [" + acctNote + "]" +
		"\ncal: cal_a, cal_b [" + acctNote + "]" +
		"\none: one_a [" + acctNote + "]" +
		"\nplain: plain_a"
	if got := fullList[0].Description; !strings.HasSuffix(got, wantFull) {
		t.Errorf("tool_search full description = %q; want suffix %q", got, wantFull)
	}

	shortList, err := discover(t, mem, discovery.Limits{Search: 5, Listing: 10}).List(t.Context())
	if err != nil || reads != 0 {
		t.Fatalf("List(short) = _, %v, reads=%d; want nil, 0", err, reads)
	}
	wantShort := "\ngmail: not read yet, a search reads it [" + acctNote + "]" +
		"\ncal: 2 tools [" + acctNote + "]" +
		"\none: 1 tool [" + acctNote + "]" +
		"\nplain: 1 tool"
	if got := shortList[0].Description; !strings.HasSuffix(got, wantShort) {
		t.Errorf("tool_search short description = %q; want suffix %q", got, wantShort)
	}
}

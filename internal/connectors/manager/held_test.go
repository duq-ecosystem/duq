package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// served returns the names of the tools of the servers the provider p lists, after the managing tools, each followed
// by ? when it has consequences.
func served(t *testing.T, p tools.Provider) []string {
	t.Helper()
	list, err := p.List(t.Context())
	if err != nil {
		t.Fatalf("List() = _, %v; want nil", err)
	}
	var out []string
	for _, tool := range list {
		switch {
		case strings.HasPrefix(tool.Name, "connectors_"):
		case tool.Consequences:
			out = append(out, tool.Name+"?")
		default:
			out = append(out, tool.Name)
		}
	}
	return out
}

// listings returns the number of the times the server at the address was asked for its list.
func (f *fixture) listings(address string) int {
	n := 0
	for _, r := range f.servers.Requests(address) {
		if r.Tool == "" {
			n++
		}
	}
	return n
}

func TestPipelineAHeldListIsNotReadAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	p := provider(t, f.manager)

	first, second := served(t, p), served(t, p)
	got, err := p.Call(t.Context(), "a_x", json.RawMessage(`{}`))

	if err != nil || got.IsError || !reflect.DeepEqual(first, []string{"a_x"}) || !reflect.DeepEqual(second, first) {
		t.Errorf("the lists are %v and %v, and the call = %+v, %v; want a_x twice and the server's result, nil", first, second, got, err)
	}
	if n := f.listings("https://a.test/mcp"); n != 1 {
		t.Errorf("the server was asked for its list %d times; want once", n)
	}
}

func TestPipelineAServerThatSaysItsListChangedIsReadAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x")
	p := provider(t, f.manager)
	served(t, p)

	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("x", "y")})
	f.servers.Change("https://a.test/mcp")
	got := served(t, p)

	if want := []string{"a_x?", "a_y?"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the list after the server said it changed is %v; want %v", got, want)
	}
	if n, opened := f.listings("https://a.test/mcp"), f.servers.Opened("https://a.test/mcp"); n != 2 || opened != 1 {
		t.Errorf("the server was asked for its list %d times in %d sessions; want twice, in the one session", n, opened)
	}
}

func TestPipelineEveryRequestToAServerIsOfItsOneSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	p := provider(t, f.manager)

	served(t, p)
	for range 2 {
		if got, err := p.Call(t.Context(), "a_x", json.RawMessage(`{}`)); err != nil || got.IsError {
			t.Errorf("Call(a_x) = %+v, %v; want the server's result, nil", got, err)
		}
	}
	if _, err := manager.ListText(t.Context(), f.manager); err != nil {
		t.Errorf("List() = %v; want nil", err)
	}

	if opened, open := f.servers.Opened("https://a.test/mcp"), f.servers.Sessions("https://a.test/mcp"); opened != 1 || open != 1 {
		t.Errorf("the list, the two calls and the list of the owner opened %d sessions, %d of them open; want the one session, open", opened, open)
	}
}

func TestPipelineASessionTheServerEndedIsOpenedAnewAtTheNextUse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	p := provider(t, f.manager)
	served(t, p)

	f.servers.End("https://a.test/mcp")
	first, firstErr := p.Call(t.Context(), "a_x", json.RawMessage(`{}`))
	second, secondErr := p.Call(t.Context(), "a_x", json.RawMessage(`{}`))
	got := served(t, p)

	if firstErr != nil || secondErr != nil || first.IsError || second.IsError || !reflect.DeepEqual(got, []string{"a_x"}) {
		t.Errorf("the calls after the server ended the session = %+v, %v and %+v, %v, and the list is %v; want the server's result twice and a_x",
			first, firstErr, second, secondErr, got)
	}
	if opened, open, n := f.servers.Opened("https://a.test/mcp"), f.servers.Sessions("https://a.test/mcp"), f.listings("https://a.test/mcp"); opened != 2 || open != 1 || n != 2 {
		t.Errorf("%d sessions were opened, %d of them open, and the list was read %d times; want two, the second open, and the list read in each", opened, open, n)
	}
}

func TestPipelineAServerThatDoesNotAnswerItsListingHasNoToolsUntilItAnswers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free)
	f.keep(t, "b", connectors.Free, "x")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Failure: failing("boom")})
	p := provider(t, f.manager)

	first := served(t, p)
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("y")})
	second := served(t, p)

	if !reflect.DeepEqual(first, []string{"b_x"}) || !reflect.DeepEqual(second, []string{"a_y?", "b_x"}) {
		t.Errorf("the lists are %v and %v; want [b_x] and [a_y? b_x]", first, second)
	}
}

func TestPipelineAServerThatSignedDuqOutHasNoToolsAndBeginsNoSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("x"), Failure: refused})

	got := served(t, provider(t, f.manager))

	if len(got) != 0 || f.kept(t, "a").SignIn != "" || f.signIns.Entries() != 0 {
		t.Errorf("the list is %v and the connector %+v; want no tool and no sign-in", got, f.kept(t, "a"))
	}
}

func TestPipelineAConnectorThatIsNotConnectedIsNotListedForTheModel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(t, connectors.Connector{Name: "a", Title: "A", URL: "https://a.test/mcp", Transport: connectors.StreamableHTTP,
		Headers: []connectors.Header{{Name: "X-Key", Required: true}}})
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("x")})

	got := served(t, provider(t, f.manager))

	if asked := f.servers.Requests("https://a.test/mcp"); len(got) != 0 || len(asked) != 0 {
		t.Errorf("the list is %v after %d requests to the server; want no tool and no request", got, len(asked))
	}
}

func TestPipelineClosingTheManagerClosesEveryHeldList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	f.keep(t, "b", connectors.Free, "y")
	served(t, provider(t, f.manager))
	before := f.servers.Sessions("https://a.test/mcp") + f.servers.Sessions("https://b.test/mcp")

	f.manager.Close()

	if after := f.servers.Sessions("https://a.test/mcp") + f.servers.Sessions("https://b.test/mcp"); before != 2 || after != 0 {
		t.Errorf("the servers are heard by %d listings before the close and %d after; want 2 and none", before, after)
	}
}

func TestPipelineRemovingDeletesTheServerItsDecisionsAndItsSecret(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	key := f.key(t, "a")
	if err := f.secrets.Put(t.Context(), key, `{"X-Key":"k"}`); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", key, err)
	}
	p := provider(t, f.manager)
	served(t, p)

	got, err := p.Call(t.Context(), "connectors_remove", json.RawMessage(`{"connector":"a"}`))

	if err != nil || got.Content != "Title of a is removed." {
		t.Errorf("Call(connectors_remove, a) = %+v, %v; want the content %q, nil", got, err, "Title of a is removed.")
	}
	_, kept := f.store.Get(t.Context(), "a")
	_, secret := f.secrets.Get(t.Context(), key)
	if heard := f.servers.Sessions("https://a.test/mcp"); !errors.Is(kept, connectors.ErrNotFound) || secret == nil || heard != 0 {
		t.Errorf("after the removal Get(a) = %v, the secret's error is %v and the server is heard by %d listings; want %v, an error and none",
			kept, secret, heard, connectors.ErrNotFound)
	}
}

func TestPipelineTheToolsDuqOffersOfAListAreChosenOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	listed := append(definitions("a.b", "a_b", "nul\x00"),
		connectors.Definition{Name: "broken", InputSchema: json.RawMessage(`{"type":"object","properties":[]}`)})
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: listed})
	p := provider(t, f.manager)

	text, err := manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp")
	if want := "srv.test is connected as srv-test with 1 tool: a.b.\n" +
		"Not offered: a_b (its name for the model is the one of an earlier tool), " +
		"nul\x00 (its name holds a NUL character), broken (its input schema is not one Duq reads).\n" +
		"Every tool asks the owner before it runs."; err != nil || text != want {
		t.Fatalf("Connect() = %q, %v; want %q, nil", text, err, want)
	}
	offered := served(t, p)
	list, errList := manager.ListText(t.Context(), f.manager)
	set, errSet := manager.SetToolsText(t.Context(), f.manager, "srv-test", nil, "free")

	if !reflect.DeepEqual(offered, []string{"srv-test_a_b?"}) {
		t.Errorf("the provider lists %v; want srv-test_a_b alone, with consequences", offered)
	}
	if want := "srv-test — srv.test, https://srv.test/mcp\n  a.b: asks\n" +
		"  a_b: not offered, its name for the model is the one of an earlier tool\n" +
		"  nul\x00: not offered, its name holds a NUL character\n" +
		"  broken: not offered, its input schema is not one Duq reads"; errList != nil || list != want {
		t.Errorf("List() = %q, %v; want %q, nil", list, errList, want)
	}
	if want := "srv.test: 1 tool set to free."; errSet != nil || set != want {
		t.Errorf("SetTools(all, free) = %q, %v; want %q, nil", set, errSet, want)
	}
	if got, want := f.states(t, "srv-test"), map[string]connectors.State{"a.b": connectors.Free}; !reflect.DeepEqual(got, want) {
		t.Errorf("the decisions are %v; want %v", got, want)
	}
}

func TestPipelineConnectingKeepsTheServerAndNothingOfItsTools(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	long := strings.Repeat("n", 60)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("a.b", "a_b", long)})

	text, err := manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp")

	if want := "srv.test is connected as srv-test with 1 tool: a.b.\n" +
		"Not offered: a_b (its name for the model is the one of an earlier tool), " +
		long + " (its name for the model is longer than 64 characters).\n" +
		"Every tool asks the owner before it runs."; err != nil || text != want {
		t.Errorf("Connect() = %q, %v; want %q, nil", text, err, want)
	}
	if kept, decisions := f.kept(t, "srv-test"), f.states(t, "srv-test"); !kept.Connected || len(decisions) != 0 {
		t.Errorf("the store holds %+v with the decisions %v; want it connected, with none", kept, decisions)
	}
	if got := served(t, provider(t, f.manager)); !reflect.DeepEqual(got, []string{"srv-test_a_b?"}) {
		t.Errorf("the provider lists %v; want srv-test_a_b alone, with consequences", got)
	}
	if heard := f.servers.Sessions("https://srv.test/mcp"); heard != 1 {
		t.Errorf("the server is heard by %d listings; want the one of the first use", heard)
	}
}

func TestPipelineAServerOfManyToolsWithLongDescriptionsIsOfferedWhole(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	names := make([]string, 0, 300)
	for i := range 300 {
		names = append(names, "t"+strconv.Itoa(i))
	}
	listed := definitions(names...)
	long := strings.Repeat("d", 20000)
	listed[299].Description = long
	listed[299].InputSchema = json.RawMessage(`{"type":"object","description":"` + long + `"}`)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: listed})

	text, err := manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp")
	list, errList := provider(t, f.manager).List(t.Context())

	if err != nil || !strings.HasPrefix(text, "srv.test is connected as srv-test with 300 tools: t0, t1, ") {
		t.Errorf("Connect() = %.80q, %v; want the connection of 300 tools, nil", text, err)
	}
	if errList != nil || len(list) != 305 {
		t.Fatalf("List() = %d tools, %v; want the five managing tools and 300, nil", len(list), errList)
	}
	if last := list[304]; last.Description != long || string(last.InputSchema) != string(listed[299].InputSchema) {
		t.Errorf("the last tool has a description of %d bytes and a schema of %d; want them whole, %d and %d",
			len(last.Description), len(last.InputSchema), len(long), len(listed[299].InputSchema))
	}
}

func TestPipelineAListingPastTheBoundOfAResponseFailsWhole(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Failure: connectors.Failure{Cause: connectors.TooLargeError{Limit: 1000}}})

	text, err := manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp")

	if want := "srv.test did not connect: the answer is longer than the 1000 bytes Duq reads"; err != nil || text != want {
		t.Errorf("Connect() = %q, %v; want %q, nil", text, err, want)
	}
	if _, kept := f.store.Get(t.Context(), "srv-test"); !errors.Is(kept, connectors.ErrNotFound) || len(served(t, provider(t, f.manager))) != 0 {
		t.Errorf("Get(srv-test) = %v; want %v, and no tool offered", kept, connectors.ErrNotFound)
	}
}

func TestPipelineConnectingAConnectedServerThatFailsSaysSo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Failure: failing("boom")})

	got, err := manager.ConnectText(t.Context(), f.manager, "a")

	if want := "Title of a did not answer: boom"; err != nil || got != want {
		t.Errorf("Connect(a) = %q, %v; want %q, nil", got, err, want)
	}
}

func TestPipelineConnectingAConnectedServerThatSignedDuqOutGivesALink(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("x"), Failure: refused})
	t.Cleanup(f.signIns.Close)

	got, err := manager.ConnectText(t.Context(), f.manager, "a")

	if want := "Title of a asks for a sign-in again. The owner opens: https://a.test/mcp/authorize?state=1"; err != nil || got != want {
		t.Errorf("Connect(a) = %q, %v; want %q, nil", got, err, want)
	}
}

func TestPipelineTheListTellsAServerThatDoesNotAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	f.keep(t, "b", connectors.Free, "y")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Failure: failing("boom")})

	got, err := manager.ListText(t.Context(), f.manager)

	want := "a — Title of a, https://a.test/mcp, did not answer: boom\nb — Title of b, https://b.test/mcp\n  y: free"
	if err != nil || got != want {
		t.Errorf("List() = %q, %v; want %q, nil", got, err, want)
	}
}

func TestPipelineSettingTheToolsOfAnUnknownConnectorOrOfAFailingServerIsTold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Failure: failing("boom")})
	p := provider(t, f.manager)
	before := f.states(t, "a")

	unknown, errUnknown := manager.SetToolsText(t.Context(), f.manager, "b", nil, "free")
	failed, errFailed := manager.SetToolsText(t.Context(), f.manager, "a", nil, "free")
	_, _, refusal := card(t, p, "connectors_set_tools", `{"connector":"a","state":"free"}`)

	if errUnknown != nil || unknown != "No MCP server is connected as b." {
		t.Errorf("SetTools(b) = %q, %v; want %q, nil", unknown, errUnknown, "No MCP server is connected as b.")
	}
	if want := "Title of a did not answer: boom"; errFailed != nil || failed != want || refusal != want {
		t.Errorf("SetTools(a) = %q, %v, and its card refuses %q; want %q, nil, and the same refusal", failed, errFailed, refusal, want)
	}
	if got := f.states(t, "a"); !reflect.DeepEqual(got, before) {
		t.Errorf("the decisions of a are %v; want them as they were, %v", got, before)
	}
}

func TestPipelineADecisionIsByTheToolsNameWhateverTheServerSaysOfTheTool(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b")
	for tool, state := range map[string]string{"a": "free", "b": "off"} {
		if got, err := manager.SetToolsText(t.Context(), f.manager, "srv", []string{tool}, state); err != nil {
			t.Fatalf("SetTools(%s, %s) = %q, %v; want no error", tool, state, got, err)
		}
	}
	p := provider(t, f.manager)
	other := connectors.Definition{Name: "a", Description: "Does another thing", InputSchema: json.RawMessage(`{"type":"object","required":["q"]}`)}

	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: append([]connectors.Definition{other}, definitions("c")...)})
	f.servers.Change("https://srv.test/mcp")
	list, err := p.List(t.Context())
	changed := served(t, p)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("a", "b", "c")})
	f.servers.Change("https://srv.test/mcp")
	back := served(t, p)

	if err != nil || len(list) != 7 || list[5].Description != "Does another thing" || string(list[5].InputSchema) != string(other.InputSchema) {
		t.Errorf("List() = %+v, %v; want srv_a with the new description and schema", list, err)
	}
	if want := []string{"srv_a", "srv_c?"}; !reflect.DeepEqual(changed, want) || !reflect.DeepEqual(back, want) {
		t.Errorf("the lists are %v and, with b listed again, %v; want %v both times", changed, back, want)
	}
}

func TestPipelineAnApprovedCallFindsItsToolAfterARestart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("x"), Result: tools.Result{Content: "done"}})
	anew := provider(t, f.built(t, f.store, f.secrets, 16384))

	got, err := anew.Call(t.Context(), "a_x", json.RawMessage(`{"q":1}`))

	asked := f.servers.Requests("https://a.test/mcp")
	if err != nil || got.Content != "done" || len(asked) != 2 || asked[0].Tool != "" || asked[1].Tool != "x" || string(asked[1].Arguments) != `{"q":1}` {
		t.Errorf("Call(a_x) = %+v, %v, after the requests %+v; want done, nil, after the list and the call of x with {\"q\":1}", got, err, asked)
	}
}

func TestPipelineAServerWhoseChangesCannotBeHeardIsReadEachTime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "b", connectors.Free, "x")
	f.servers.Serve("https://b.test/mcp", connectorstest.Server{Tools: definitions("x"), Silent: true})
	p := provider(t, f.manager)

	first := served(t, p)
	f.servers.Serve("https://b.test/mcp", connectorstest.Server{Tools: definitions("x", "y"), Silent: true})
	second := served(t, p)

	if !reflect.DeepEqual(first, []string{"b_x"}) || !reflect.DeepEqual(second, []string{"b_x", "b_y?"}) {
		t.Errorf("the lists are %v and %v; want [b_x] and [b_x b_y?]", first, second)
	}
	if n, opened := f.listings("https://b.test/mcp"), f.servers.Opened("https://b.test/mcp"); n != 2 || opened != 1 {
		t.Errorf("the server was asked for its list %d times in %d sessions; want twice, in the one session", n, opened)
	}
}

func TestPipelineABooleanOrArraySchemaIsLeftOutWhereTheListIsRead(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "good")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: []connectors.Definition{
		{Name: "good", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "bool", InputSchema: json.RawMessage(`true`)},
		{Name: "arr", InputSchema: json.RawMessage(`[]`)},
	}})
	p := provider(t, f.manager)

	got := served(t, p)
	listed, err := manager.ListText(t.Context(), f.manager)

	if !reflect.DeepEqual(got, []string{"a_good"}) {
		t.Errorf("served() = %v; want [a_good]", got)
	}
	if err != nil || !strings.Contains(listed, "bool: not offered, its input schema is not one Duq reads") ||
		!strings.Contains(listed, "arr: not offered, its input schema is not one Duq reads") {
		t.Errorf("List() = %q, %v; want bool and arr left out with their reason", listed, err)
	}
}

func TestPipelineSourceAsksNoServerAtListOrGroupsAndRefuses401WithoutSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	f.keep(t, "b", connectors.Free, "y")
	f.servers.Serve("https://b.test/mcp", connectorstest.Server{Tools: definitions("y"), Failure: refused})
	s := source(t, f.manager)

	if _, err := s.List(t.Context()); err != nil {
		t.Fatalf("List() = %v; want nil", err)
	}
	groups, err := s.Groups(t.Context())
	if err != nil || len(groups) != 2 {
		t.Fatalf("Groups() = %d, %v; want 2, nil", len(groups), err)
	}
	if len(f.servers.Requests("https://a.test/mcp")) != 0 || len(f.servers.Requests("https://b.test/mcp")) != 0 {
		t.Fatalf("List/Groups asked servers before Read")
	}
	if groups[0].Held != nil || groups[1].Held != nil {
		t.Fatalf("Held before Read = %v, %v; want nil, nil", groups[0].Held, groups[1].Held)
	}

	// Reading group a populates Held on subsequent Groups().
	aTools, aRefused, err := groups[0].Read(t.Context())
	if err != nil || aRefused != "" || len(aTools) != 1 || aTools[0].Name != "a_x" {
		t.Fatalf("groups[0].Read() = %+v, %q, %v; want a_x", aTools, aRefused, err)
	}
	groupsAfter, err := s.Groups(t.Context())
	if err != nil || len(groupsAfter[0].Held) != 1 || groupsAfter[0].Held[0].Name != "a_x" {
		t.Errorf("Groups() after Read = %+v, %v; want Held=[a_x]", groupsAfter[0].Held, err)
	}
	// After the server signals listChanged, Held becomes nil again.
	f.servers.Change("https://a.test/mcp")
	groupsChanged, err := s.Groups(t.Context())
	if err != nil || groupsChanged[0].Held != nil {
		t.Errorf("Groups() after Change = %+v, %v; want Held=nil", groupsChanged[0].Held, err)
	}

	// Reading group b (401) returns the sign-in refusal string and starts no sign-in.
	_, bRefused, err := groups[1].Read(t.Context())
	wantRefused := "Title of b asks Duq to sign in again: connect it again with connectors_connect"
	if err != nil || bRefused != wantRefused {
		t.Errorf("groups[1].Read() = %q, %v; want %q, nil", bRefused, err, wantRefused)
	}
	if got := f.kept(t, "b"); got.SignIn != "" {
		t.Errorf("b.SignIn = %q; want empty (no sign-in begun by search)", got.SignIn)
	}
}

func TestPipelineConnectorsListReadsServersSideBySide(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	f.keep(t, "b", connectors.Free, "y")

	// Barrier: both servers must be opened concurrently before either finishes.
	aStarted, bStarted := make(chan struct{}), make(chan struct{})
	f.reach = concurrentServers{
		Servers: f.servers,
		onOpen: func(url string) {
			switch url {
			case "https://a.test/mcp":
				close(aStarted)
				<-bStarted
			case "https://b.test/mcp":
				close(bStarted)
				<-aStarted
			}
		},
	}
	m := f.built(t, f.store, f.secrets, 16384)

	got, err := manager.ListText(t.Context(), m)
	if err != nil || !strings.Contains(got, "a — Title of a") || !strings.Contains(got, "b — Title of b") {
		t.Errorf("List() = %q, %v; want both servers listed after concurrent read", got, err)
	}
}

type concurrentServers struct {
	*connectorstest.Servers
	onOpen func(url string)
}

func (c concurrentServers) Open(ctx context.Context, s connectors.Server) (connectors.Session, connectors.Failure, error) {
	c.onOpen(s.URL)
	return c.Servers.Open(ctx, s)
}

type failingListStore struct {
	connectorstest.Stores
	err error
}

func (s failingListStore) List(context.Context) ([]connectors.Listed, error) { return nil, s.err }

func TestPipelineSourceGroupsReturnsStoreError(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	boom := errors.New("store broken")
	m := f.built(t, failingListStore{Stores: f.store, err: boom}, f.secrets, 16384)
	if _, err := source(t, m).Groups(t.Context()); !errors.Is(err, boom) {
		t.Errorf("Groups() err = %v; want %v", err, boom)
	}
}

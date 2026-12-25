package manager_test

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// npm returns the npm package @example/notes 1.2.0 that speaks MCP over its standard streams and declares the
// variables.
func npm(variables ...connectors.Header) connectors.Published {
	return connectors.Published{
		Type: connectors.NPM, Identifier: "@example/notes", Version: "1.2.0", Transport: connectors.Stdio, Variables: variables,
	}
}

// published returns the registry entry io.example/<name>, titled Notes, without a remote, of the packages.
func published(name string, packages ...connectors.Published) connectors.Entry {
	return connectors.Entry{Name: "io.example/" + name, Title: "Notes", Description: "About notes", Packages: packages}
}

// serve has the package server of the fixture, which has no address, list the tools of the names.
func (f *fixture) serve(names ...string) {
	f.servers.Serve("", connectorstest.Server{Tools: definitions(names...), Result: tools.Result{Content: "done"}})
}

// connect approves the connection of io.example/notes and returns its text.
func (f *fixture) connect(t *testing.T) string {
	t.Helper()
	p := provider(t, f.manager)
	_, frozen, refusal := card(t, p, "connectors_connect", `{"server":"io.example/notes"}`)
	if refusal != "" {
		t.Fatalf("the card of io.example/notes was refused: %s", refusal)
	}
	got, err := p.Call(t.Context(), "connectors_connect", frozen)
	if err != nil {
		t.Fatalf("connecting io.example/notes: %v", err)
	}
	return got.Content
}

func TestPipelineTheSearchNamesThePackage(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm(connectors.Header{Name: "NOTES_KEY", Required: true})))

	got, err := manager.SearchText(t.Context(), f.manager, "notes")

	want := shippedLines + "\nio.example/notes — Notes: About notes (runs beside Duq: npm @example/notes 1.2.0) (needs a key) (not checked by Duq)"
	if err != nil || got != want {
		t.Errorf("Search(notes) = %q, %v; want %q, nil", got, err, want)
	}
}

func TestPipelineTheCardOfAPackageServerNamesWhatWillRun(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm(connectors.Header{Name: "NOTES_KEY", Required: true})))
	p := provider(t, f.manager)

	text, frozen, _ := card(t, p, "connectors_connect", `{"server":"io.example/notes"}`)
	f.registry.Entries[0].Packages[0].Version = "1.3.0"
	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "Connect Notes — runs beside Duq: npm @example/notes 1.2.0\nAsks for: NOTES_KEY\nnot checked by Duq"; text != want {
		t.Errorf("the card = %q; want %q", text, want)
	}
	if want := "Notes needs a key: NOTES_KEY. The owner sends: /key notes <key>"; err != nil || got.Content != want {
		t.Errorf("the approved connection = %+v, %v; want %q", got, err, want)
	}
	if c := f.kept(t, "notes"); c.Package == nil || c.Package.Version != "1.2.0" || c.URL != "" || c.Transport != connectors.Stdio {
		t.Errorf("the kept connector = %+v; want the package 1.2.0 of the card, over stdio, and no address", c)
	}
}

func TestPipelineTheFirstPackageDuqCanRunIsChosen(t *testing.T) {
	t.Parallel()
	bundle, python := npm(), npm()
	bundle.Type, python.Type, python.Identifier = "mcpb", connectors.PyPI, "notes-mcp"
	python.Arguments = []connectors.Argument{
		{Value: "serve", Required: true}, {Name: "--mode", Value: "fast"}, {Name: "--root"}, {Value: "{folder}"},
	}
	f := newFixture(t, published("notes", bundle, npm(), python))
	f.serve("find")

	if told := f.connect(t); !strings.HasPrefix(told, "Notes is connected as notes with 1 tool: find.") {
		t.Errorf("the connection = %q; want it connected with find", told)
	}

	want := &connectors.Package{
		Type: connectors.PyPI, Identifier: "notes-mcp", Version: "1.2.0", Arguments: []string{"serve", "--mode", "fast"},
	}
	if got := f.kept(t, "notes").Package; !reflect.DeepEqual(got, want) {
		t.Errorf("the kept package = %+v; want %+v", got, want)
	}
	if asked := f.servers.Requests(""); len(asked) == 0 || !reflect.DeepEqual(asked[0].Server.Package, want) {
		t.Errorf("the servers were asked %+v; want the package %+v run", asked, want)
	}
}

func TestPipelineAPackageDuqCannotRunIsNotOffered(t *testing.T) {
	t.Parallel()
	bundle, image, remote, folder := npm(), npm(), npm(), npm()
	bundle.Type, image.Type, remote.Transport = "mcpb", "oci", connectors.StreamableHTTP
	folder.Arguments = []connectors.Argument{{Required: true}}
	f := newFixture(t, published("a", bundle), published("b", image), published("c", remote), published("d", folder))

	if got, err := manager.SearchText(t.Context(), f.manager, "io.example"); err != nil || got != shippedLines {
		t.Errorf("Search(io.example) = %q, %v; want the shipped servers alone", got, err)
	}
}

func TestPipelineAServerWithAnAddressIsConnectedByItsAddress(t *testing.T) {
	t.Parallel()
	e := published("notes", npm())
	e.Remotes = []connectors.Remote{{Transport: connectors.StreamableHTTP, URL: "https://notes.test/mcp"}}
	f := newFixture(t, e)
	f.servers.Serve("https://notes.test/mcp", connectorstest.Server{Tools: definitions("find")})

	f.connect(t)

	if c := f.kept(t, "notes"); c.URL != "https://notes.test/mcp" || c.Package != nil {
		t.Errorf("the kept connector = %+v; want the address and no package", c)
	}
}

func TestPipelineANewVersionOfAKeptPackageIsTheSameServer(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm()))
	f.serve("find")
	f.connect(t)
	f.registry.Entries[0].Packages[0].Version = "1.3.0"

	told := f.connect(t)

	if want := "Notes is already connected."; told != want {
		t.Errorf("the second connection = %q; want %q", told, want)
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 1 || list[0].Connector.Package.Version != "1.2.0" {
		t.Errorf("List() = %+v, %v; want the one connector of 1.2.0", list, err)
	}
}

func TestPipelineTheListNamesThePackageOfAPackageServer(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm()))
	f.serve()
	f.connect(t)

	got, err := manager.ListText(t.Context(), f.manager)

	if want := "notes — Notes, runs beside Duq: npm @example/notes 1.2.0"; err != nil || got != want {
		t.Errorf("List() = %q, %v; want %q", got, err, want)
	}
}

// The cards of a tool and of the removal of a package server name its package where those of another name its address.
func TestTheCardsOfAPackageServerNameItsPackage(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm()))
	f.serve("find")
	f.connect(t)
	p := provider(t, f.manager)

	if text, _, _ := card(t, p, "notes_find", `{}`); text != "Notes (@example/notes): find\nDoes find" {
		t.Errorf("the card of its tool = %q", text)
	}
	if text, _, _ := card(t, p, "connectors_remove", `{"connector":"notes"}`); text != "Remove Notes — runs beside Duq: npm @example/notes 1.2.0" {
		t.Errorf("the card of its removal = %q", text)
	}
}

// Pipeline: A process that ended is started again.
func TestPipelineAPackageWhoseProcessEndedIsStartedAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm()))
	f.serve("find")
	f.connect(t)
	p := provider(t, f.manager)
	if got, err := p.Call(t.Context(), "notes_find", json.RawMessage(`{}`)); err != nil || got.Content != "done" {
		t.Fatalf("Call(find) = %+v, %v; want done", got, err)
	}
	before := f.servers.Opened("")
	f.servers.End("")

	got, err := p.Call(t.Context(), "notes_find", json.RawMessage(`{}`))

	if err != nil || got.Content != "done" || f.servers.Opened("") != before+1 {
		t.Errorf("Call(find) after the end = %+v, %v in %d sessions; want done in one more than %d", got, err, f.servers.Opened(""), before)
	}
	if _, err := manager.RemoveText(t.Context(), f.manager, "notes"); err != nil || f.servers.Sessions("") != 0 {
		t.Errorf("Remove(notes) = %v and leaves %d sessions; want none", err, f.servers.Sessions(""))
	}
}

func TestPipelineAPackageThatDoesNotStartIsTold(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm()))
	f.servers.Serve("", connectorstest.Server{Failure: connectors.Failure{Cause: connectors.PackageEndedError{Output: "no such package"}}})

	if told := f.connect(t); told != "Notes did not connect: the package ended: no such package" {
		t.Errorf("the connection = %q", told)
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() = %+v, %v; want no connector", list, err)
	}
}

// Pipeline: The variables of a process.
// Pipeline: A package waits for every value it requires.
func TestPipelineAPackageIsGivenItsVariables(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm(
		connectors.Header{Name: "A", Description: "The first.", Required: true}, connectors.Header{Name: "B", Value: "1"},
		connectors.Header{Name: "C"}, connectors.Header{Name: "D", Description: "The second.", Required: true},
	)))
	f.serve("find")

	first := f.connect(t)
	second, err := giveKey(t, f.manager, "notes", "a")
	if err != nil {
		t.Fatal(err)
	}
	early := f.servers.Opened("")
	third, err := giveKey(t, f.manager, "notes", "d")
	if err != nil {
		t.Fatal(err)
	}

	if first != "Notes needs a key: The first. The owner sends: /key notes <key>" ||
		!strings.HasPrefix(second, "Notes needs a key: The second.") || early != 0 ||
		!strings.HasPrefix(third, "Notes is connected as notes") {
		t.Errorf("the connection was told %q, %q with %d starts, %q; want the two keys asked for in turn before a start", first, second, early, third)
	}
	want := map[string]string{"A": "a", "B": "1", "D": "d"}
	if asked := f.servers.Requests(""); len(asked) == 0 || !maps.Equal(asked[0].Server.Headers, want) {
		t.Errorf("the package was run with %+v; want the variables %v", asked, want)
	}
	if c := f.kept(t, "notes"); slices.ContainsFunc(c.Headers, func(h connectors.Header) bool { return h.Value == "a" || h.Value == "d" }) {
		t.Errorf("the kept connector %+v holds a value the owner gave", c)
	}
}

// Pipeline: A checked package carries no mark, and another version of it does.
func TestPipelineACheckedPackageIsOfOneVersion(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm()), published("notes-other", connectors.Published{
		Type: connectors.NPM, Identifier: "@example/other", Version: "1.2.0", Transport: connectors.Stdio,
	}))
	m := manager.New(manager.Dependencies{
		Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry,
		Catalog: func(context.Context) ([]connectors.Connector, error) {
			return []connectors.Connector{{
				Name: "checked", Title: "Notes", Description: "About notes", Transport: connectors.Stdio,
				Headers: []connectors.Header{{Name: "NOTES_KEY", Required: true}},
				Package: &connectors.Package{Type: connectors.NPM, Identifier: "@example/notes", Version: "1.2.0"},
			}}, nil
		},
		Keys: f.secrets, SignIns: f.signIns, Return: f.ret, Notify: func(context.Context, string) {},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
	p := provider(t, m)

	place := "runs beside Duq: npm @example/notes 1.2.0"
	listed := "checked — Notes: About notes (" + place + ") (needs a key)"
	other := "\nio.example/notes-other — Notes: About notes (runs beside Duq: npm @example/other 1.2.0) (not checked by Duq)"
	got, err := manager.SearchText(t.Context(), m, "notes")
	if want := listed + "\nio.example/notes — Notes: About notes (" + place + ") (not checked by Duq)" + other; err != nil || got != want {
		t.Errorf("Search(notes) = %q, %v; want %q, nil", got, err, want)
	}
	if text, _, _ := card(t, p, "connectors_connect", `{"server":"checked"}`); text != "Connect Notes — "+place+"\nAsks for: NOTES_KEY" {
		t.Errorf("the card of the checked package = %q; want no mark", text)
	}

	f.registry.Entries[0].Packages[0].Version = "1.3.0"
	if text, _, _ := card(t, p, "connectors_connect", `{"server":"io.example/notes"}`); !strings.HasSuffix(text, "\nnot checked by Duq") {
		t.Errorf("the card of another version = %q; want the mark", text)
	}
}

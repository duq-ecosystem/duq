package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
)

const (
	linked = "https://srv.test/mcp"
	link   = linked + "#token=t1"
)

func TestPipelineAConnectionLinkConnectsItsServerAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})

	journaled, replied, err := called(t, named(t, f.manager, "connect"), []string{link})

	if err != nil || len(replied) != 1 || !strings.HasPrefix(replied[0], "srv.test is connected as srv-test with 1 tool: find.") {
		t.Fatalf("/connect with a link replied %q, %v; want the text of the connection, nil", replied, err)
	}
	if want := []string{linked}; !slices.Equal(journaled, want) {
		t.Errorf("the journal is given %q; want %q", journaled, want)
	}
	for _, r := range f.servers.Requests(linked) {
		if got := r.Server.Headers["Authorization"]; got != "Bearer t1" {
			t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer t1")
		}
	}
}

func TestPipelineAConnectionLinkRenewsTheTokenOfAConnectedServer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})
	if _, err := manager.ConnectText(t.Context(), f.manager, link); err != nil {
		t.Fatal(err)
	}

	got, err := manager.ConnectText(t.Context(), f.manager, linked+"#token=t2")

	if want := "srv.test is already connected."; err != nil || got != want {
		t.Errorf("Connect() with a new token = %q, %v; want %q, nil", got, err, want)
	}
	sent := f.servers.Requests(linked)
	if got := sent[len(sent)-1].Server.Headers["Authorization"]; got != "Bearer t2" {
		t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer t2")
	}
}

// redact gives the text of a message to the command connect of m and returns the text the journal is given.
func redact(t *testing.T, m *manager.Manager, text string) string {
	t.Helper()
	redactor, ok := named(t, m, "connect").(command.Redactor)
	if !ok {
		t.Fatal("the command connect is no command.Redactor; want one")
	}
	out, err := redactor.Redact(t.Context(), text)
	if err != nil {
		t.Fatalf("Redact(%q) = %v; want nil", text, err)
	}
	return out
}

// connectByTool returns the card of connectors_connect for the server and the text of its approved call.
func connectByTool(t *testing.T, m *manager.Manager, server string) (card, text string) {
	t.Helper()
	list, err := provider(t, m).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(tool tools.Tool) bool { return tool.Name == "connectors_connect" })
	card, frozen, refusal, err := list[i].Card(t.Context(), json.RawMessage(`{"server":"`+server+`"}`))
	if err != nil || refusal != "" {
		t.Fatalf("the card of %s = %q, %v; want no refusal, nil", server, refusal, err)
	}
	res, err := list[i].Call(t.Context(), frozen)
	if err != nil {
		t.Fatal(err)
	}
	return card, res.Content
}

func TestPipelineAConnectionLinkInAMessageIsHiddenAndTheMessageStays(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})

	got := redact(t, f.manager, "connect ("+link+"), please")

	if want := "connect (" + linked + " (connection link, its token is hidden)), please"; got != want {
		t.Errorf("the message reads %q; want %q", got, want)
	}
	if asked := f.servers.Requests(linked); len(asked) != 0 {
		t.Errorf("the server was asked %+v before the approval; want nothing", asked)
	}
	if _, text := connectByTool(t, f.manager, linked); !strings.HasPrefix(text, "srv.test is connected as srv-test with 1 tool: find.") {
		t.Errorf("the approved call answers %q; want the text of the connection", text)
	}
	sent := f.servers.Requests(linked)
	if len(sent) == 0 || sent[len(sent)-1].Server.Headers["Authorization"] != "Bearer t1" {
		t.Errorf("the server was sent %+v; want the Authorization %q", sent, "Bearer t1")
	}
}

func TestPipelineAMessageWithoutAConnectionLinkIsLeftAsItIs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, text := range []string{"", linked, "see " + linked + "#top", linked + "#token=", "http://srv.test/mcp#token=t1"} {
		if got := redact(t, f.manager, text); got != text {
			t.Errorf("the message %q reads %q; want it as it is", text, got)
		}
	}
	if list, err := f.manager.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() = %+v, %v; want none, nil", list, err)
	}
}

// ownServer returns the manager of f whose catalogue has the server own, without an address, connected once: it waits
// for its link.
func ownServer(t *testing.T, f *fixture) *manager.Manager {
	t.Helper()
	m := manager.New(manager.Dependencies{
		Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns, Return: f.ret,
		Notify: func(context.Context, string) {},
		Catalog: func(context.Context) ([]connectors.Connector, error) {
			return []connectors.Connector{{
				Name: "own", Title: "Own", Description: "Your notes",
				Headers: []connectors.Header{{Name: "Authorization", Description: "Copy it in the app.", Value: "Bearer {token}", Required: true}},
			}}, nil
		},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
	if got, want := run(t, m, "connect", "own"), ownAsks; got != want {
		t.Fatalf("/connect own replied %q; want %q", got, want)
	}
	return m
}

// ownAsks is what is answered while the server own waits for its link.
const ownAsks = "Own needs its connection link: Copy it in the app. The owner sends it to Duq."

func TestPipelineAServerWithoutAnAddressWaitsForItsLinkAndIsConnectedByIt(t *testing.T) {
	t.Parallel()
	for name, give := range map[string]func(*testing.T, *manager.Manager){
		"in_the_client": func(t *testing.T, m *manager.Manager) {
			t.Helper()
			if out, err := m.Key(t.Context(), "own", link); err != nil || out.State != "connected" {
				t.Fatalf("Key() = %+v, %v; want it connected, nil", out, err)
			}
		},
		"by_the_command_key": func(t *testing.T, m *manager.Manager) {
			t.Helper()
			run(t, m, "key", "own "+link)
		},
		"by_the_command_connect": func(t *testing.T, m *manager.Manager) {
			t.Helper()
			run(t, m, "connect", link)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})
			m := ownServer(t, f)

			give(t, m)

			c := f.kept(t, "own")
			if !c.Connected || c.URL != linked || c.Transport != connectors.StreamableHTTP {
				t.Errorf("own is %+v; want it connected at %s", c, linked)
			}
			for _, r := range f.servers.Requests(linked) {
				if got := r.Server.Headers["Authorization"]; got != "Bearer t1" {
					t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer t1")
				}
			}
		})
	}
}

func TestPipelineALinkInAMessageIsGivenToTheServerThatWaitsForOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})
	m := ownServer(t, f)

	redact(t, m, link)
	card, text := connectByTool(t, m, linked)

	if !strings.HasPrefix(card, "Connect Own — "+linked) || !strings.HasPrefix(text, "Own is connected as own with 1 tool: find.") {
		t.Errorf("the card is %q and the call answers %q; want both of Own at %s", card, text, linked)
	}
	if strings.Contains(card, "not checked by Duq") || strings.Contains(card, "Asks for") {
		t.Errorf("the card of a server of the catalogue is %q; want no mark of an unchecked one, and no ask for the token given", card)
	}
}

func TestPipelineWhatIsNotAConnectionLinkLeavesTheServerWaiting(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	m := ownServer(t, f)
	for key, want := range map[string]string{
		"abc":                                  "Own is connected by a connection link, https://<address>#token=<token>.",
		strings.Replace(link, "#", "?a=1#", 1): "Own does not connect by this link: it carries a query or a fragment.",
	} {
		var refusal connectors.ActionRefusalError
		if _, err := m.Key(t.Context(), "own", key); !errors.As(err, &refusal) || refusal.Text != want {
			t.Errorf("Key(%q) = %v; want the refusal %q", key, err, want)
		}
		if got := run(t, m, "key", "own "+key); got != ownAsks {
			t.Errorf("/key own %s replied %q; want %q", key, got, ownAsks)
		}
	}
	if c := f.kept(t, "own"); c.URL != "" || c.Connected {
		t.Errorf("own is %+v; want it without an address, not connected", c)
	}
}

func TestPipelineAConnectionLinkOfAServerThatRefusesItsTokenKeepsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")})

	got, err := manager.ConnectText(t.Context(), f.manager, link)

	if want := "srv.test did not sign in: no resource metadata"; err != nil || got != want {
		t.Errorf("Connect() with a token the server refuses = %q, %v; want %q, nil", got, err, want)
	}
	if list, err := f.manager.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() = %+v, %v; want none, nil", list, err)
	}
}

func TestPipelineAConnectionLinkGivenAsTheKeyGivesItsToken(t *testing.T) {
	t.Parallel()
	elsewhere := strings.Replace(link, "srv.", "other.", 1)
	for name, give := range map[string]func(*testing.T, *manager.Manager, string){
		"in_the_client": func(t *testing.T, m *manager.Manager, key string) {
			t.Helper()
			if _, err := m.Key(t.Context(), "srv-test", key); err != nil {
				t.Fatal(err)
			}
		},
		"by_the_command": func(t *testing.T, m *manager.Manager, key string) {
			t.Helper()
			run(t, m, "key", "srv-test "+key)
		},
	} {
		for key, sends := range map[string]string{link: "t1", elsewhere: elsewhere} {
			t.Run(name+"/"+key, func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				f.servers.Serve(linked, connectorstest.Server{
					Failure: refused, SignInFailure: connectors.Failure{Refused: true, Cause: connectors.ErrNoSignIn},
				})
				if _, err := manager.ConnectText(t.Context(), f.manager, linked); err != nil {
					t.Fatal(err)
				}
				f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})

				give(t, f.manager, key)

				sent := f.servers.Requests(linked)
				if got := sent[len(sent)-1].Server.Headers["Authorization"]; got != "Bearer "+sends {
					t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer "+sends)
				}
			})
		}
	}
}

func TestPipelineAServerConnectedByItsAddressHasTheNameItGivesItself(t *testing.T) {
	t.Parallel()
	own := connectors.Connector{Name: "own", Title: "Own Notes", Headers: []connectors.Header{{Name: "Authorization", Value: "Bearer {token}", Required: true}}}
	hosted := connectors.Connector{Name: "own", Title: "Own Notes", URL: "https://own.test/mcp", Transport: connectors.StreamableHTTP}
	for _, c := range []struct {
		scenario, name, title string
		listed                []connectors.Connector
		unread                error
		want                  string
	}{
		{scenario: "a name and a title", name: "own", title: "Own\nNotes", want: "Own Notes is connected as own with"},
		{scenario: "a name alone", name: "Own Notes", want: "Own Notes is connected as own-notes with"},
		{scenario: "none", want: "srv.test is connected as srv-test with"},
		{scenario: "a name Duq cannot give", name: "_", want: "srv.test is connected as srv-test with"},
		{scenario: "the name of a kept connector", name: "kept", want: "srv.test is connected as srv-test with"},
		{scenario: "the name of a server of the catalogue each user has", name: "own", listed: []connectors.Connector{own}, want: "Own Notes is connected as own with"},
		{scenario: "the name of a server of the catalogue at its address", name: "own", listed: []connectors.Connector{hosted}, want: "srv.test is connected as srv-test with"},
		{scenario: "a name while the catalogue does not answer", name: "own", unread: errors.New("503"), want: "srv.test is connected as srv-test with"},
	} {
		t.Run(c.scenario, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find"), Name: c.name, Title: c.title})
			if _, err := f.store.Add(t.Context(), connectors.Connector{Name: "kept", Title: "Kept", URL: "https://kept.test/mcp", Transport: connectors.StreamableHTTP}); err != nil {
				t.Fatal(err)
			}
			m := manager.New(manager.Dependencies{
				Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns, Return: f.ret,
				Notify:  func(context.Context, string) {},
				Catalog: func(context.Context) ([]connectors.Connector, error) { return c.listed, c.unread },
			}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})

			got, err := manager.ConnectText(t.Context(), m, link)

			if err != nil || !strings.HasPrefix(got, c.want) {
				t.Errorf("Connect() = %q, %v; want the prefix %q, nil", got, err, c.want)
			}
			again, err := manager.ConnectText(t.Context(), m, linked)
			title, _, _ := strings.Cut(c.want, " is connected")
			if want := title + " is already connected."; err != nil || again != want {
				t.Errorf("Connect() again = %q, %v; want %q, nil", again, err, want)
			}
		})
	}
}

func TestPipelineAServerThatEndsBeforeItSaysItsNameIsConnectedByItsHost(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find"), Name: "own"})
	opened := 0
	f.reach = meanwhile{f.servers, func() {
		if opened++; opened == 2 {
			f.servers.Serve(linked, connectorstest.Server{Failure: failing("boom")})
		}
	}}

	got, err := manager.ConnectText(t.Context(), f.built(t, f.store, f.secrets, 16384), link)

	if want := "srv.test is connected as srv-test with"; err != nil || !strings.HasPrefix(got, want) {
		t.Errorf("Connect() = %q, %v; want the prefix %q, nil", got, err, want)
	}
}

// brokenName is the store of connectors in memory that fails to keep the name a server gives itself.
type brokenName struct {
	*connectorstest.Store
}

func (brokenName) SetName(context.Context, connectors.Connector, string, string) error {
	return errBroken
}

func TestPipelineAStoreThatFailsToKeepTheNameLeavesAConnectionToGoOnWith(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find"), Name: "own"})

	if _, err := manager.ConnectText(t.Context(), f.built(t, brokenName{f.store}, f.secrets, 16384), link); !errors.Is(err, errBroken) {
		t.Errorf("Connect() with a store that fails = %v; want %v", err, errBroken)
	}
	if c := f.kept(t, "srv-test"); c.Connected {
		t.Errorf("the connector is %+v; want it not connected", c)
	}

	got, err := manager.ConnectText(t.Context(), f.manager, linked)
	if want := "own is connected as own with"; err != nil || !strings.HasPrefix(got, want) {
		t.Errorf("Connect() again = %q, %v; want the prefix %q, nil", got, err, want)
	}
}

// nameless are the servers in memory whose sessions cannot say who their server is.
type nameless struct{ *connectorstest.Servers }

func (n nameless) Open(ctx context.Context, s connectors.Server) (connectors.Session, connectors.Failure, error) {
	session, failed, err := n.Servers.Open(ctx, s)
	if session == nil {
		return nil, failed, err
	}
	return struct{ connectors.Session }{session}, failed, err
}

func TestPipelineAServerThatCannotSayItsNameIsConnectedByItsHost(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find"), Name: "own"})
	f.reach = nameless{f.servers}

	got, err := manager.ConnectText(t.Context(), f.built(t, f.store, f.secrets, 16384), link)

	if want := "srv.test is connected as srv-test with"; err != nil || !strings.HasPrefix(got, want) {
		t.Errorf("Connect() = %q, %v; want the prefix %q, nil", got, err, want)
	}
}

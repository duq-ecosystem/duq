package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// waiting keeps the connector srv, titled Srv, at https://srv.test/mcp, not connected, with the headers, and the
// secret connector/srv holding key when key is not empty.
func (f *fixture) waiting(t *testing.T, key string, headers ...connectors.Header) {
	t.Helper()
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: headers})
	if key == "" {
		return
	}
	if err := f.secrets.Put(t.Context(), f.key(t, "srv"), key); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", "connector/srv", err)
	}
}

// stillWaits fails the test unless the connector srv is kept, not connected, with the secret connector/srv holding key.
func (f *fixture) stillWaits(t *testing.T, key string) {
	t.Helper()
	if c, err := f.store.Get(t.Context(), "srv"); err != nil || c.Connected {
		t.Errorf("Get(%q) = %+v, %v; want the connector kept, not connected", "srv", c, err)
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err != nil || secret != key {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "connector/srv", secret, err, key)
	}
}

// unclassified are servers whose listing fails with an error nobody saw a server make, and with no failure.
type unclassified struct {
	connectors.Servers
	err error
}

func (u unclassified) Tools(context.Context, connectors.Server, int) (connectors.Listing, connectors.Failure, error) {
	return connectors.Listing{}, connectors.Failure{}, u.err
}

func TestPipelineAnErrorNobodySawAServerMakeIsTheCoresAndRemovesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	broken := errors.New("the client is broken")
	f.reach = unclassified{Servers: f.servers, err: broken}
	f.waiting(t, `{"X-Key":"k"}`)

	got, err := f.built(t, f.store, f.secrets, 200, 16384).Connect(t.Context(), "srv")

	if !errors.Is(err, broken) || got != "" {
		t.Errorf("Connect(%q) over servers that fail as Duq = %q, %v; want no text and %v", "srv", got, err, broken)
	}
	f.stillWaits(t, `{"X-Key":"k"}`)
}

func TestPipelineAKeptConnectorWhoseServerDoesNotAnswerStaysKept(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.waiting(t, `{"X-Key":"k"}`)

	got, err := f.manager.Connect(t.Context(), "srv")

	if want := "Srv did not connect: no server at https://srv.test/mcp"; err != nil || got != want {
		t.Errorf("Connect(%q) of a server that cannot be reached = %q, %v; want %q, nil", "srv", got, err, want)
	}
	f.stillWaits(t, `{"X-Key":"k"}`)
}

func TestPipelineAServerThatCannotBeReachedAfterTheKeyKeepsTheConnectorAndItsKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.waiting(t, "", token)

	got, err := f.manager.Key(t.Context(), "srv", "abc")

	if err != nil || !strings.HasPrefix(got, "Srv did not connect: ") {
		t.Errorf("Key(%q, %q) of a server that cannot be reached = %q, %v; want the text to begin %q, nil", "srv", "abc", got, err, "Srv did not connect: ")
	}
	f.stillWaits(t, `{"Authorization":"Bearer abc"}`)
}

func TestPipelineAServerThatCannotBeReachedAtACallBeginsNoSignIn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"token":"t1"}`)

		got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

		if err != nil || !got.IsError || !strings.HasPrefix(got.Content, "Title of srv did not answer: ") {
			t.Errorf("Call(%q) = %+v, %v; want an error result that begins with %q, nil", "srv_find", got, err, "Title of srv did not answer: ")
		}
		f.noNotice(t)
		if c := f.kept(t, "srv"); !c.Connected || c.SignIn != "" {
			t.Errorf("Get(%q) after the call = %+v; want it connected, no sign-in begun", "srv", c)
		}
		if tools, want := f.states(t, "srv"), map[string]connectors.State{"find": connectors.Free}; !reflect.DeepEqual(tools, want) {
			t.Errorf("the states of the tools of srv are %v; want %v", tools, want)
		}
		if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv")); err != nil || grant != `{"token":"t1"}` {
			t.Errorf("Get(%q) of the secrets = %q, %v; want the grant as it was, nil", "oauth/srv", grant, err)
		}
	})
}

// removesSecond is a store of connectors in memory whose first removal fails.
type removesSecond struct {
	*connectorstest.Store
	failed *bool
}

func (s removesSecond) Remove(ctx context.Context, c connectors.Connector) error {
	if !*s.failed {
		*s.failed = true
		return errBroken
	}
	return s.Store.Remove(ctx, c)
}

func TestPipelineARemovalThatFailsAfterTheSecretsIsFinishedByTheNext(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, `{"token":"t1"}`)
	if err := f.secrets.Put(t.Context(), f.key(t, "srv"), `{"X-Key":"k"}`); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", "connector/srv", err)
	}
	m := f.built(t, removesSecond{Store: f.store, failed: new(bool)}, f.secrets, 200, 16384)

	first, err := m.Remove(t.Context(), "srv")

	if !errors.Is(err, errBroken) {
		t.Errorf("the first Remove(%q) = %q, %v; want %v", "srv", first, err, errBroken)
	}
	if c, err := f.store.Get(t.Context(), "srv"); err != nil {
		t.Errorf("Get(%q) after the failed Remove = %+v, %v; want the connector kept", "srv", c, err)
	}
	for _, name := range []secrets.Name{f.key(t, "srv"), f.oauth(t, "srv")} {
		if secret, err := f.secrets.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%v) of the secrets after the failed Remove = %q, %v; want %v", name, secret, err, secrets.ErrNotFound)
		}
	}
	if second, err := m.Remove(t.Context(), "srv"); err != nil || second != "Title of srv is removed." {
		t.Errorf("the second Remove(%q) = %q, %v; want %q, nil", "srv", second, err, "Title of srv is removed.")
	}
	if c, err := f.store.Get(t.Context(), "srv"); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("Get(%q) after the second Remove = %+v, %v; want %v", "srv", c, err, connectors.ErrNotFound)
	}
}

func TestPipelineADefinitionWhoseSchemaCannotBeReadIsLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: append(definitions("good"),
		connectors.Definition{Name: "bad", Description: "Does bad", InputSchema: json.RawMessage(`{"type":"object","properties":[]}`)})})

	got, err := f.manager.Connect(t.Context(), "https://srv.test/mcp")
	refreshed, refreshErr := f.manager.Refresh(t.Context(), "srv-test")

	if want := "srv.test is connected as srv-test with 1 tool: good.\nLeft out: bad\nEvery tool asks the owner before it runs."; err != nil || got != want {
		t.Errorf("Connect(%q) = %q, %v; want %q, nil", "https://srv.test/mcp", got, err, want)
	}
	if want := "srv.test: new none; changed none; gone none.\nLeft out: bad"; refreshErr != nil || refreshed != want {
		t.Errorf("Refresh(%q) = %q, %v; want %q, nil", "srv-test", refreshed, refreshErr, want)
	}
	if tools, want := f.states(t, "srv-test"), map[string]connectors.State{"good": connectors.Asks}; !reflect.DeepEqual(tools, want) {
		t.Errorf("the states of the tools of srv-test are %v; want %v", tools, want)
	}
}

func TestPipelineTheListClaimsASignInOnlyWhileItsLinkIsKept(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.waiting(t, "")
	if got, err := f.manager.Connect(t.Context(), "srv"); err != nil || !strings.HasPrefix(got, "Srv did not connect: ") {
		t.Fatalf("Connect(%q) of a server that cannot be reached = %q, %v; want that it did not connect, nil", "srv", got, err)
	}

	unreached, err := f.manager.List(t.Context())
	_, begun := f.store.SetSignIn(t.Context(), f.kept(t, "srv"), "https://as.test/authorize")
	linked, linkedErr := f.manager.List(t.Context())

	if want := "srv — Srv, https://srv.test/mcp, not connected"; err != nil || unreached != want {
		t.Errorf("List() of a connector whose server did not answer = %q, %v; want %q, nil", unreached, err, want)
	}
	if want := "srv — Srv, https://srv.test/mcp, waits for a sign-in"; begun != nil || linkedErr != nil || linked != want {
		t.Errorf("List() of a connector with the link of a sign-in = %q, %v after %v; want %q, nil", linked, linkedErr, begun, want)
	}
}

func TestPipelineAKeptToolWhoseSchemaCannotBeReadIsNotGivenToTheModel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("good")})
	f.keep(t, "srv", connectors.Free, "good", "bad")
	if err := f.store.ReplaceTools(t.Context(), f.kept(t, "srv"), func(kept []connectors.Tool) []connectors.Tool {
		kept[1].InputSchema = json.RawMessage(`{"type":"object","properties":[]}`)
		return kept
	}); err != nil {
		t.Fatal(err)
	}
	p := provider(t, f.manager)

	listed, err := p.List(t.Context())
	called, callErr := p.Call(t.Context(), "srv_bad", json.RawMessage(`{}`))
	refreshed, refreshErr := f.manager.Refresh(t.Context(), "srv")

	var given []string
	for _, tool := range listed {
		if tool.Group == "srv" {
			given = append(given, tool.Name)
		}
	}
	if err != nil || !reflect.DeepEqual(given, []string{"srv_good"}) {
		t.Errorf("List() gives of srv %v, %v; want srv_good alone, nil", given, err)
	}
	if want := `unknown tool "srv_bad"`; callErr != nil || !called.IsError || called.Content != want {
		t.Errorf("Call(%q) = %+v, %v; want the error result %s, nil", "srv_bad", called, callErr, want)
	}
	if want := "Title of srv: new none; changed none; gone bad."; refreshErr != nil || refreshed != want {
		t.Errorf("Refresh(%q) = %q, %v; want %q, nil", "srv", refreshed, refreshErr, want)
	}
}

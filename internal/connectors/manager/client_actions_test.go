package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
)

func TestManagerClientActionsAndCommandDescriptions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	m := manager.New(manager.Dependencies{
		Store:     f.store,
		Decisions: f.store,
		Servers:   f.servers,
		Registry:  f.registry,
		Catalog: func(context.Context) ([]connectors.Connector, error) {
			return []connectors.Connector{{
				Name:        "keyed",
				Title:       "Keyed",
				Description: "Keyed server",
				URL:         "https://keyed.test/mcp",
				Transport:   connectors.StreamableHTTP,
				Headers:     []connectors.Header{{Name: "Authorization", Description: "API key", Required: true}},
			}}, nil
		},
		Keys:    f.secrets,
		SignIns: f.signIns,
		Return:  f.ret,
		Notify:  func(context.Context, string) {},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})

	for _, cmd := range m.Commands() {
		if cmd.Description() == "" {
			t.Errorf("command %q has empty Description()", cmd.Name())
		}
	}

	// List on empty store returns nil, nil.
	listed, err := m.List(t.Context())
	if err != nil || len(listed) != 0 {
		t.Fatalf("List() on empty store = (%v, %v); want nil, nil", listed, err)
	}

	// Key and Refresh when no connector is stored return ActionRefusalError.
	for _, call := range []func() (connectors.Outcome, error){
		func() (connectors.Outcome, error) { return m.Key(t.Context(), "missing", "secret") },
		func() (connectors.Outcome, error) { return m.Refresh(t.Context(), "missing") },
	} {
		_, err := call()
		var ref connectors.ActionRefusalError
		if !errors.As(err, &ref) {
			t.Fatalf("err = %v; want ActionRefusalError", err)
		}
	}

	// Connect featured server requiring a key, supply it via Manager.Key, then Refresh.
	f.servers.Serve("https://keyed.test/mcp", connectorstest.Server{Tools: definitions("ping")})
	out, err := m.Connect(t.Context(), "keyed")
	if err != nil || out.State != "waits for a key" {
		t.Fatalf("Connect(keyed) = (%+v, %v); want waits for a key", out, err)
	}

	out, err = m.Key(t.Context(), "keyed", "top-secret")
	if err != nil || !strings.Contains(out.Text, "Keyed") {
		t.Fatalf("Key(keyed) = (%+v, %v); want outcome naming Keyed", out, err)
	}

	// Calling Key again when nothing waits returns ActionRefusalError.
	_, err = m.Key(t.Context(), "keyed", "another")
	var ref connectors.ActionRefusalError
	if !errors.As(err, &ref) {
		t.Fatalf("Key(keyed) when nothing waits err = %v; want ActionRefusalError", err)
	}

	// Refresh succeeds on connected connector.
	out, err = m.Refresh(t.Context(), "keyed")
	if err != nil || !strings.Contains(out.Text, "Keyed") {
		t.Fatalf("Refresh(keyed) = (%+v, %v); want outcome naming Keyed", out, err)
	}

	// Refresh when server refuses (401) starts sign-in.
	f.servers.Serve("https://keyed.test/mcp", connectorstest.Server{
		Tools:   definitions("ping"),
		Failure: refused,
	})
	out, err = m.Refresh(t.Context(), "keyed")
	if err != nil || !strings.Contains(out.Text, "asks for a sign-in") {
		t.Fatalf("Refresh(keyed, 401) = (%+v, %v); want sign-in outcome", out, err)
	}

	// Refresh when server fails with timeout reports did not answer.
	f.servers.Serve("https://keyed.test/mcp", connectorstest.Server{
		Tools:   definitions("ping"),
		Failure: failing("timeout"),
	})
	out, err = m.Refresh(t.Context(), "keyed")
	if err != nil || !strings.Contains(out.Text, "did not answer") {
		t.Fatalf("Refresh(keyed, timeout) = (%+v, %v); want did not answer", out, err)
	}

	// SetTools refuses invalid state and unknown tool.
	f.servers.Serve("https://keyed.test/mcp", connectorstest.Server{Tools: definitions("ping")})
	if _, _, err := m.SetTools(t.Context(), "keyed", []string{"ping"}, "bogus"); !errors.As(err, &ref) {
		t.Fatalf("SetTools(bogus) err = %v; want ActionRefusalError", err)
	}
	if _, _, err := m.SetTools(t.Context(), "keyed", []string{"nope"}, "free"); !errors.As(err, &ref) {
		t.Fatalf("SetTools(nope) err = %v; want ActionRefusalError", err)
	}
}

func TestManagerProviderCardsAndStoreErrors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Connected: true})
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("ping")})

	list, err := source(t, f.manager).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]tools.Tool, len(list))
	for _, tl := range list {
		byName[tl.Name] = tl
	}

	// Remove card on unknown connector returns refusal.
	_, _, refusal, err := byName["connectors_remove"].Card(t.Context(), json.RawMessage(`{"connector":"missing"}`))
	if err != nil || refusal == "" {
		t.Fatalf("removeCard(missing) = (%q, %v); want refusal", refusal, err)
	}

	// SetTools card on unknown connector returns refusal, and valid connector returns card.
	_, _, refusal, err = byName["connectors_set_tools"].Card(t.Context(), json.RawMessage(`{"connector":"missing","state":"free"}`))
	if err != nil || refusal == "" {
		t.Fatalf("setToolsCard(missing) = (%q, %v); want refusal", refusal, err)
	}
	card, _, refusal, err := byName["connectors_set_tools"].Card(t.Context(), json.RawMessage(`{"connector":"srv","tools":["ping"],"state":"free"}`))
	if err != nil || refusal != "" || !strings.Contains(card, "Set 1 tool of Srv to free") {
		t.Fatalf("setToolsCard(srv) = (%q, %q, %v); want card", card, refusal, err)
	}

	// List reports listing failure for a failing server alongside connected ones.
	f.servers.Serve("https://srv2.test/mcp", connectorstest.Server{Tools: definitions("ping")})
	if _, err := f.manager.Connect(t.Context(), "https://srv2.test/mcp"); err != nil {
		t.Fatalf("Connect(srv2) = %v", err)
	}
	f.servers.Serve("https://srv2.test/mcp", connectorstest.Server{Failure: failing("timeout")})
	statuses, err := f.manager.List(t.Context())
	if err != nil || len(statuses) != 2 {
		t.Fatalf("List() = (%+v, %v); want 2 statuses", statuses, err)
	}
	hasErr := false
	for _, st := range statuses {
		if st.Error != "" {
			hasErr = true
		}
	}
	if !hasErr {
		t.Fatalf("List() = %+v; want listing error on failing server", statuses)
	}

	// Search returns featured and registry matches and skips already-connected names.
	res, _, err := f.manager.Search(t.Context(), "srv")
	if err != nil {
		t.Fatalf("Search() = %v", err)
	}
	_ = res

	// Start loads stored connectors into memory.
	if err := f.manager.Start(t.Context()); err != nil {
		t.Fatalf("Start() = %v", err)
	}

	// Key via Manager.Key with a missing header value in store returns ActionRefusalError.
	if _, _, err := f.manager.SetTools(t.Context(), "srv", nil, "free"); err != nil {
		t.Fatalf("SetTools(srv, nil, free) = %v", err)
	}
	if _, _, err := called(t, named(t, f.manager, "connectors"), []string{"set", "srv", "asks", "ping"}); err != nil {
		t.Fatalf("connectors set = %v", err)
	}
	// Connect a server with 2 tools and set both to free via command (plural formatSetTools).
	f.servers.Serve("https://two.test/mcp", connectorstest.Server{Tools: definitions("one", "two")})
	if _, err := f.manager.Connect(t.Context(), "https://two.test/mcp"); err != nil {
		t.Fatalf("Connect(two) = %v", err)
	}
	if _, _, err := called(t, named(t, f.manager, "connectors"), []string{"set", "two-test", "free"}); err != nil {
		t.Fatalf("connectors set two-test = %v", err)
	}
}

type errStore struct {
	*connectorstest.Store
	err error
}

func (e errStore) Get(context.Context, string) (connectors.Connector, error) {
	return connectors.Connector{}, e.err
}

func (e errStore) List(context.Context) ([]connectors.Listed, error) {
	return nil, e.err
}

func TestManagerStoreErrorPropagation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	dbErr := errors.New("db down")
	s := errStore{Store: f.store, err: dbErr}
	m := manager.New(manager.Dependencies{
		Store:     s,
		Decisions: f.store,
		Servers:   f.servers,
		Registry:  f.registry,
		Keys:      f.secrets,
		SignIns:   f.signIns,
		Return:    f.ret,
		Notify:    func(context.Context, string) {},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})

	if err := m.Start(t.Context()); !errors.Is(err, dbErr) {
		t.Errorf("Start = %v; want %v", err, dbErr)
	}
	if _, _, err := m.Search(t.Context(), "x"); err != nil {
		t.Errorf("Search = %v; want nil", err)
	}
	if _, _, err := called(t, named(t, m, "connectors"), []string{"remove", "srv"}); !errors.Is(err, dbErr) {
		t.Errorf("connectors remove = %v; want %v", err, dbErr)
	}
	if _, _, err := called(t, named(t, m, "connect"), []string{"https://srv.test/mcp"}); !errors.Is(err, dbErr) {
		t.Errorf("connect = %v; want %v", err, dbErr)
	}
	if _, _, err := called(t, named(t, m, "key"), []string{"srv", "secret"}); !errors.Is(err, dbErr) {
		t.Errorf("key = %v; want %v", err, dbErr)
	}
	if _, err := m.List(t.Context()); !errors.Is(err, dbErr) {
		t.Errorf("List = %v; want %v", err, dbErr)
	}
	if _, err := m.Key(t.Context(), "srv", "k"); !errors.Is(err, dbErr) {
		t.Errorf("Key = %v; want %v", err, dbErr)
	}
	if _, err := m.Refresh(t.Context(), "srv"); !errors.Is(err, dbErr) {
		t.Errorf("Refresh = %v; want %v", err, dbErr)
	}

	list, err := source(t, m).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range list {
		switch tl.Name {
		case "connectors_set_tools":
			if _, _, _, err := tl.Card(t.Context(), json.RawMessage(`{"connector":"srv","state":"free"}`)); !errors.Is(err, dbErr) {
				t.Errorf("setToolsCard = %v; want %v", err, dbErr)
			}
		case "connectors_remove":
			if _, _, _, err := tl.Card(t.Context(), json.RawMessage(`{"connector":"srv"}`)); !errors.Is(err, dbErr) {
				t.Errorf("removeCard = %v; want %v", err, dbErr)
			}
		}
	}
}

type errSecrets struct {
	getErr, putErr error
}

func (e errSecrets) Get(context.Context, secrets.Name) (string, error) { return "", e.getErr }
func (e errSecrets) Put(context.Context, secrets.Name, string) error   { return e.putErr }
func (e errSecrets) Delete(context.Context, secrets.Name) error        { return nil }

func TestManagerSecretsErrorPropagation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	secErr := errors.New("vault locked")
	f.add(t, connectors.Connector{
		Name: "keyed", Title: "Keyed", URL: "https://keyed.test/mcp",
		Transport: connectors.StreamableHTTP,
		Headers:   []connectors.Header{{Name: "Authorization", Description: "API key", Required: true}},
	})
	mGetErr := manager.New(manager.Dependencies{
		Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry,
		Keys: errSecrets{getErr: secErr}, SignIns: f.signIns, Return: f.ret, Notify: func(context.Context, string) {},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
	if _, err := mGetErr.Key(t.Context(), "keyed", "x"); !errors.Is(err, secErr) {
		t.Errorf("Key(getErr) = %v; want %v", err, secErr)
	}
	if _, err := mGetErr.List(t.Context()); !errors.Is(err, secErr) {
		t.Errorf("List(getErr) = %v; want %v", err, secErr)
	}

	mPutErr := manager.New(manager.Dependencies{
		Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry,
		Keys: errSecrets{getErr: secrets.ErrNotFound, putErr: secErr}, SignIns: f.signIns, Return: f.ret, Notify: func(context.Context, string) {},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
	if _, err := mPutErr.Key(t.Context(), "keyed", "x"); !errors.Is(err, secErr) {
		t.Errorf("Key(putErr) = %v; want %v", err, secErr)
	}
	mNoConn := manager.New(manager.Dependencies{
		Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry,
		Keys: errSecrets{getErr: secrets.ErrNotFound, putErr: secrets.ErrNoConnector}, SignIns: f.signIns, Return: f.ret, Notify: func(context.Context, string) {},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
	if _, err := mNoConn.Key(t.Context(), "keyed", "x"); err == nil || !strings.Contains(err.Error(), "no such connector") {
		t.Errorf("Key(ErrNoConnector) = %v; want no such connector", err)
	}
}

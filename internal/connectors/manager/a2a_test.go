package manager

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type fakeA2ASession struct {
	name      string
	title     string
	transport string
	updated   chan string
	ended     chan struct{}

	mu         sync.Mutex
	closed     bool
	subscribed []string
	queue      []string
	calls      []string
}

func newFakeA2ASession(name, title string) *fakeA2ASession {
	return &fakeA2ASession{
		name:      name,
		title:     title,
		transport: connectors.A2A,
		updated:   make(chan string, 1),
		ended:     make(chan struct{}),
	}
}

func (f *fakeA2ASession) Transport() string                  { return f.transport }
func (f *fakeA2ASession) Introduction() (name, title string) { return f.name, f.title }
func (f *fakeA2ASession) Changed() <-chan struct{}           { return nil }
func (f *fakeA2ASession) Ended() <-chan struct{}             { return f.ended }
func (f *fakeA2ASession) Updated() <-chan string             { return f.updated }

func (f *fakeA2ASession) Close() {
	f.mu.Lock()
	if !f.closed {
		f.closed = true
		close(f.ended)
	}
	f.mu.Unlock()
}

func (f *fakeA2ASession) Tools(context.Context) ([]connectors.Definition, connectors.Failure, error) {
	return []connectors.Definition{
		{Name: "send_task", Description: "Delegate a task", InputSchema: json.RawMessage(`{"type":"object","properties":{"prompt":{"type":"string"}},"required":["prompt"]}`)},
		{Name: "get_task", Description: "Inspect a task", InputSchema: json.RawMessage(`{"type":"object","properties":{"task_id":{"type":"string"}},"required":["task_id"]}`), ReadOnly: true},
		{Name: "list_tasks", Description: "List tasks", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true},
		{Name: "cancel_task", Description: "Cancel a task", InputSchema: json.RawMessage(`{"type":"object","properties":{"task_id":{"type":"string"}},"required":["task_id"]}`)},
	}, connectors.Failure{}, nil
}

func (f *fakeA2ASession) Call(_ context.Context, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	f.mu.Lock()
	f.calls = append(f.calls, tool+":"+string(arguments))
	f.mu.Unlock()
	return tools.Result{Content: `{"task_id":"t-1","state":"working"}`}, connectors.Failure{}, nil
}

func (f *fakeA2ASession) Resources(context.Context) ([]connectors.Resource, connectors.Failure, error) {
	return []connectors.Resource{{URI: "a2a://tasks/updates", Name: "tasks", MIMEType: "application/json"}}, connectors.Failure{}, nil
}

func (f *fakeA2ASession) ReadResource(_ context.Context, uri string) (connectors.ResourceContent, connectors.Failure, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queue) == 0 {
		return connectors.ResourceContent{URI: uri, Text: `{"items":[]}`}, connectors.Failure{}, nil
	}
	next := f.queue[0]
	f.queue = f.queue[1:]
	return connectors.ResourceContent{URI: uri, Text: next}, connectors.Failure{}, nil
}

func (f *fakeA2ASession) Subscribe(_ context.Context, uri string) (connectors.Failure, error) {
	f.mu.Lock()
	f.subscribed = append(f.subscribed, uri)
	f.mu.Unlock()
	return connectors.Failure{}, nil
}

func (f *fakeA2ASession) Unsubscribe(context.Context, string) (connectors.Failure, error) {
	return connectors.Failure{}, nil
}

func (f *fakeA2ASession) emit(payload string) {
	f.mu.Lock()
	f.queue = append(f.queue, payload)
	f.mu.Unlock()
	select {
	case f.updated <- "a2a://tasks/updates":
	default:
	}
}

type fakeA2AServers struct {
	wantToken string
	makeSess  func() *fakeA2ASession

	mu       sync.Mutex
	seenSrv  []connectors.Server
	currSess *fakeA2ASession
}

func (s *fakeA2AServers) Open(_ context.Context, srv connectors.Server) (connectors.Session, connectors.Failure, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seenSrv = append(s.seenSrv, srv)
	if s.wantToken != "" && srv.Headers["Authorization"] != "Bearer "+s.wantToken {
		return nil, connectors.Failure{Refused: true, Cause: errors.New("401 Unauthorized")}, nil
	}
	sess := s.makeSess()
	s.currSess = sess
	return sess, connectors.Failure{}, nil
}

func (s *fakeA2AServers) SignIn(context.Context, connectors.Server, connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	return nil, connectors.Failure{Refused: true, Cause: connectors.ErrNoSignIn}, nil
}

func TestManagerPersistsDiscoveredA2ATransportAndEmitsTaskSignals(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	st := connectorstest.New()
	srvs := &fakeA2AServers{
		wantToken: "swarm-secret",
		makeSess: func() *fakeA2ASession {
			return newFakeA2ASession("Duq Swarm", "Duq Swarm")
		},
	}
	signals := make(chan string, 4)
	m := New(Dependencies{
		Store:     st,
		Decisions: st,
		Keys:      st.Secrets(),
		Servers:   srvs,
		Registry:  &connectorstest.Registry{},
		SignIns:   NewSignIns(ctx),
		Return:    &connectorstest.Return{},
		Notify:    func(context.Context, string) {},
		Signal: func(_ context.Context, conn, uri, content string) {
			signals <- conn + "|" + uri + "|" + content
		},
	}, Config{HubURL: "https://hub.example", SignInStart: time.Second, SignInTimeout: 2 * time.Second, Text: 4000})
	defer m.Close()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// 1. Bare https:// connection gets 401 -> ErrNoSignIn -> waits for a key.
	out, err := m.Connect(ctx, "https://swarm.example")
	if err != nil {
		t.Fatalf("Connect bare: %v", err)
	}
	if out.State != "waits for a key" {
		t.Fatalf("Connect bare state = %q, text = %q; want waits for a key", out.State, out.Text)
	}

	// 2. Give key via Manager.Key -> connects, updates stored transport to "a2a", introduces as "duq-swarm", and subscribes watcher.
	out, err = m.Key(ctx, "swarm-example", "swarm-secret")
	if err != nil {
		t.Fatalf("Key: %v", err)
	}
	if out.State != "connected" || out.Connector.Name != "duq-swarm" || out.Connector.Transport != connectors.A2A {
		t.Fatalf("Key outcome = %+v; want connected duq-swarm with transport a2a", out)
	}

	kept, err := st.Get(ctx, "duq-swarm")
	if err != nil {
		t.Fatalf("store.Get(duq-swarm): %v", err)
	}
	if kept.Transport != connectors.A2A || kept.Title != "Duq Swarm" || !kept.Connected {
		t.Errorf("kept connector = %+v; want Transport=a2a, Title=Duq Swarm, Connected=true", kept)
	}
	if _, _, listErr := m.listing(ctx, kept); listErr != nil {
		t.Fatalf("m.listing(duq-swarm): %v", listErr)
	}
	if gotInst := m.lists.instructions(kept.ID); gotInst != "" {
		t.Errorf("instructions for non-Instructed session = %q; want empty", gotInst)
	}

	// 3. Subsequent openings carry Transport == "a2a" from Postgres/store!
	srvs.mu.Lock()
	lastSrv := srvs.seenSrv[len(srvs.seenSrv)-1]
	activeSess := srvs.currSess
	srvs.mu.Unlock()
	if lastSrv.Transport != connectors.A2A {
		t.Errorf("last opened server transport = %q, want %q", lastSrv.Transport, connectors.A2A)
	}

	// 4. Push input-required and completed events on a2a://tasks/updates -> signals arrive without polling.
	activeSess.emit(`{"items":[{"task_id":"t-1","state":"input-required","text":"Confirm scope?"}]}`)
	if got := <-signals; !strings.Contains(got, "duq-swarm|a2a://tasks/updates|") || !strings.Contains(got, `"input-required"`) {
		t.Fatalf("first signal = %q", got)
	}

	activeSess.emit(`{"items":[{"task_id":"t-1","state":"completed","artifacts":[{"name":"diff.patch","text":"+ok"}]}]}`)
	if got := <-signals; !strings.Contains(got, `"completed"`) || !strings.Contains(got, "diff.patch") {
		t.Fatalf("second signal = %q", got)
	}
}

func TestCatalogueAcceptsA2ARemoteEntries(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	st := connectorstest.New()
	reg := &connectorstest.Registry{
		Entries: []connectors.Entry{{
			Name:        "io.duq/swarm",
			Title:       "Duq Swarm",
			Description: "Remote A2A agent swarm",
			Remotes: []connectors.Remote{{
				Transport: connectors.A2A,
				URL:       "https://swarm.example/a2a",
			}},
		}},
	}
	m := New(Dependencies{
		Store:     st,
		Decisions: st,
		Keys:      st.Secrets(),
		Servers:   &fakeA2AServers{makeSess: func() *fakeA2ASession { return newFakeA2ASession("Duq Swarm", "Duq Swarm") }},
		Registry:  reg,
		SignIns:   NewSignIns(ctx),
	}, Config{HubURL: "https://hub.example", Text: 4000})
	defer m.Close()

	offers, warning, err := m.Search(ctx, "swarm")
	if err != nil || warning != "" || len(offers) != 1 || offers[0].Name != "io.duq/swarm" {
		t.Fatalf("Search(swarm) = %+v, %q, %v", offers, warning, err)
	}
	out, err := m.Connect(ctx, "io.duq/swarm")
	if err != nil || out.Connector.Transport != connectors.A2A {
		t.Fatalf("Connect(io.duq/swarm) = %+v, %v", out, err)
	}
}

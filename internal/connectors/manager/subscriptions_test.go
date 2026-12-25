package manager

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type resourceSession struct {
	resources []connectors.Resource
	content   map[string]string
	subCh     chan string
	updated   chan string
	ended     chan struct{}
	mu        sync.Mutex
	closed    bool
}

func (r *resourceSession) Tools(context.Context) ([]connectors.Definition, connectors.Failure, error) {
	return nil, connectors.Failure{}, nil
}

func (r *resourceSession) Call(context.Context, string, json.RawMessage) (tools.Result, connectors.Failure, error) {
	return tools.Result{}, connectors.Failure{}, nil
}

func (r *resourceSession) Changed() <-chan struct{} { return nil }
func (r *resourceSession) Ended() <-chan struct{}   { return r.ended }
func (r *resourceSession) Close() {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		close(r.ended)
	}
	r.mu.Unlock()
}

func (r *resourceSession) Resources(context.Context) ([]connectors.Resource, connectors.Failure, error) {
	return r.resources, connectors.Failure{}, nil
}

func (r *resourceSession) ReadResource(_ context.Context, uri string) (connectors.ResourceContent, connectors.Failure, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return connectors.ResourceContent{URI: uri, Text: r.content[uri]}, connectors.Failure{}, nil
}

func (r *resourceSession) Subscribe(_ context.Context, uri string) (connectors.Failure, error) {
	r.subCh <- uri
	return connectors.Failure{}, nil
}

func (r *resourceSession) Unsubscribe(context.Context, string) (connectors.Failure, error) {
	return connectors.Failure{}, nil
}

func (r *resourceSession) Updated() <-chan string { return r.updated }

type stubServers struct {
	openFn func() connectors.Session
}

func (s stubServers) Open(context.Context, connectors.Server) (connectors.Session, connectors.Failure, error) {
	return s.openFn(), connectors.Failure{}, nil
}

func (s stubServers) SignIn(context.Context, connectors.Server, connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	return nil, connectors.Failure{}, nil
}

// Pipeline: Subscription delivers resource update on connect and notification
func TestManagerResourceSubscriptionEmitsSignals(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	st := connectorstest.New()
	c, err := st.Add(ctx, connectors.Connector{Name: "board", Title: "Board", URL: "https://hub.example/mcp"})
	if err != nil {
		t.Fatalf("Keep: %v", err)
	}
	if err := st.SetConnected(ctx, c); err != nil {
		t.Fatalf("SetConnected: %v", err)
	}

	rs := &resourceSession{
		resources: []connectors.Resource{{URI: "board://projects/duq/feed"}},
		content:   map[string]string{"board://projects/duq/feed": `{"items":[{"id":1}]}`},
		subCh:     make(chan string, 4),
		updated:   make(chan string, 4),
		ended:     make(chan struct{}),
	}
	signals := make(chan string, 4)
	m := New(Dependencies{
		Store: st, Decisions: st, Keys: st.Secrets(),
		Servers: stubServers{openFn: func() connectors.Session { return rs }},
		Notify:  func(context.Context, string) {},
		Signal: func(_ context.Context, conn, uri, content string) {
			signals <- conn + "|" + uri + "|" + content
		},
	}, Config{HubURL: "https://hub.example", Text: 4000})
	defer m.Close()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if got := <-rs.subCh; got != "board://projects/duq/feed" {
		t.Fatalf("subscribed %q", got)
	}
	if got := <-signals; got != `board|board://projects/duq/feed|{"items":[{"id":1}]}` {
		t.Fatalf("initial signal = %q", got)
	}

	rs.mu.Lock()
	rs.content["board://projects/duq/feed"] = `{"items":[{"id":2}]}`
	rs.mu.Unlock()
	rs.updated <- "board://projects/duq/feed"

	if got := <-signals; got != `board|board://projects/duq/feed|{"items":[{"id":2}]}` {
		t.Fatalf("update signal = %q", got)
	}
}

// Pipeline: Reconnect reads missed resource state once
func TestManagerResourceSubscriptionReconnectsOnEnded(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	st := connectorstest.New()
	c, err := st.Add(ctx, connectors.Connector{Name: "board", Title: "Board", URL: "https://hub.example/mcp"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := st.SetConnected(ctx, c); err != nil {
		t.Fatalf("SetConnected: %v", err)
	}

	rs1 := &resourceSession{
		resources: []connectors.Resource{{URI: "board://projects/duq/feed"}},
		content:   map[string]string{"board://projects/duq/feed": `{"items":[{"id":1}]}`},
		subCh:     make(chan string, 4),
		updated:   make(chan string, 4),
		ended:     make(chan struct{}),
	}
	rs2 := &resourceSession{
		resources: []connectors.Resource{{URI: "board://projects/duq/feed"}},
		content:   map[string]string{"board://projects/duq/feed": `{"items":[{"id":2}]}`},
		subCh:     make(chan string, 4),
		updated:   make(chan string, 4),
		ended:     make(chan struct{}),
	}
	var mu sync.Mutex
	opens := 0
	signals := make(chan string, 4)
	m := New(Dependencies{
		Store: st, Decisions: st, Keys: st.Secrets(),
		Servers: stubServers{openFn: func() connectors.Session {
			mu.Lock()
			defer mu.Unlock()
			opens++
			if opens == 1 {
				return rs1
			}
			return rs2
		}},
		Notify: func(context.Context, string) {},
		Signal: func(_ context.Context, conn, _, content string) {
			signals <- conn + "|" + content
		},
	}, Config{HubURL: "https://hub.example", Text: 4000})
	defer m.Close()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got := <-signals; got != `board|{"items":[{"id":1}]}` {
		t.Fatalf("first signal = %q", got)
	}

	// Simulate disconnect -> manager must reopen and read rs2.
	rs1.Close()
	if got := <-rs2.subCh; got != "board://projects/duq/feed" {
		t.Fatalf("re-subscribed %q", got)
	}
	if got := <-signals; got != `board|{"items":[{"id":2}]}` {
		t.Fatalf("reconnect signal = %q", got)
	}
}

func TestManagerSkipsEmptyFeedSignals(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	st := connectorstest.New()
	c, err := st.Add(ctx, connectors.Connector{Name: "board", Title: "Board", URL: "https://hub.example/mcp"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := st.SetConnected(ctx, c); err != nil {
		t.Fatalf("SetConnected: %v", err)
	}

	rs := &resourceSession{
		resources: []connectors.Resource{{URI: "board://projects/duq/feed"}},
		content:   map[string]string{"board://projects/duq/feed": `{"items":[],"latest_id":51}`},
		subCh:     make(chan string, 4),
		updated:   make(chan string, 4),
		ended:     make(chan struct{}),
	}
	signals := make(chan string, 4)
	m := New(Dependencies{
		Store: st, Decisions: st, Keys: st.Secrets(),
		Servers: stubServers{openFn: func() connectors.Session { return rs }},
		Notify:  func(context.Context, string) {},
		Signal: func(_ context.Context, conn, _, content string) {
			signals <- conn + "|" + content
		},
	}, Config{HubURL: "https://hub.example", Text: 4000})
	defer m.Close()

	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got := <-rs.subCh; got != "board://projects/duq/feed" {
		t.Fatalf("subscribed %q", got)
	}

	// Non-empty update must still arrive while the initial empty feed was skipped.
	rs.mu.Lock()
	rs.content["board://projects/duq/feed"] = `{"items":[{"id":52}],"latest_id":52}`
	rs.mu.Unlock()
	rs.updated <- "board://projects/duq/feed"

	if got := <-signals; got != `board|{"items":[{"id":52}],"latest_id":52}` {
		t.Fatalf("signal = %q, want only non-empty item 52", got)
	}
}

package manager

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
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
	// failFn is what the next opening fails with, when it is set.
	failFn func() connectors.Failure
}

func (s stubServers) Open(context.Context, connectors.Server) (connectors.Session, connectors.Failure, error) {
	if s.failFn != nil {
		if failed := s.failFn(); failed.Occurred() {
			return nil, failed, nil
		}
	}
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

// Pipeline: A server that was down is subscribed to again
// Pipeline: A server that refused Duq is not asked again
func TestManagerSubscribesAgainOnceTheServerAnswers(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		failed connectors.Failure
		opens  int
		want   int
	}{
		"down three times": {failed: connectors.Failure{Cause: errors.New("connection refused")}, opens: 4, want: 1},
		"refused":          {failed: connectors.Failure{Refused: true, Cause: errors.New("401")}, opens: 1, want: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				st := connectorstest.New()
				c, err := st.Add(t.Context(), connectors.Connector{Name: "board", Title: "Board", URL: "https://hub.example/mcp"})
				if err != nil {
					t.Fatalf("Add: %v", err)
				}
				if err := st.SetConnected(t.Context(), c); err != nil {
					t.Fatalf("SetConnected: %v", err)
				}
				rs := &resourceSession{
					resources: []connectors.Resource{{URI: "board://projects/duq/feed"}},
					content:   map[string]string{"board://projects/duq/feed": `{"items":[{"id":1}]}`},
					subCh:     make(chan string, 4), updated: make(chan string, 4), ended: make(chan struct{}),
				}
				var opens, signals atomic.Int64
				m := New(Dependencies{
					Store: st, Decisions: st, Keys: st.Secrets(),
					Servers: stubServers{
						openFn: func() connectors.Session { return rs },
						failFn: func() connectors.Failure {
							if opens.Add(1) <= 3 {
								return tc.failed
							}
							return connectors.Failure{}
						},
					},
					Notify: func(context.Context, string) {},
					Signal: func(context.Context, string, string, string) { signals.Add(1) },
				}, Config{HubURL: "https://hub.example", Text: 4000})
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
				defer cancel()
				if err := m.Start(ctx); err != nil {
					t.Fatalf("Start: %v", err)
				}
				<-ctx.Done()
				synctest.Wait()
				if int(opens.Load()) != tc.opens || int(signals.Load()) != tc.want {
					t.Errorf("%d openings and %d signals, want %d and %d", opens.Load(), signals.Load(), tc.opens, tc.want)
				}
				m.Close()
			})
		})
	}
}

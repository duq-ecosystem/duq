package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	resources   []connectors.Resource
	content     map[string]string
	subCh       chan string
	updated     chan string
	listChanged chan struct{}
	ended       chan struct{}
	mu          sync.Mutex
	closed      bool
	// unread is how many of the next readings fail.
	unread int
	// failList is how many of the next Resources listings fail.
	failList int
	// failSubURI fails the next Subscribe call for that URI when non-empty.
	failSubURI string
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
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failList > 0 {
		r.failList--
		return nil, connectors.Failure{Cause: context.DeadlineExceeded}, nil
	}
	out := make([]connectors.Resource, len(r.resources))
	copy(out, r.resources)
	return out, connectors.Failure{}, nil
}

func (r *resourceSession) ReadResource(_ context.Context, uri string) (connectors.ResourceContent, connectors.Failure, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.unread > 0 {
		r.unread--
		return connectors.ResourceContent{}, connectors.Failure{Cause: context.DeadlineExceeded}, nil
	}
	return connectors.ResourceContent{URI: uri, Text: r.content[uri]}, connectors.Failure{}, nil
}

func (r *resourceSession) Subscribe(_ context.Context, uri string) (connectors.Failure, error) {
	r.mu.Lock()
	if r.failSubURI != "" && r.failSubURI == uri {
		r.failSubURI = ""
		r.mu.Unlock()
		return connectors.Failure{Cause: context.DeadlineExceeded}, nil
	}
	r.mu.Unlock()
	r.subCh <- uri
	return connectors.Failure{}, nil
}

func (r *resourceSession) Unsubscribe(context.Context, string) (connectors.Failure, error) {
	return connectors.Failure{}, nil
}

func (r *resourceSession) Updated() <-chan string { return r.updated }

func (r *resourceSession) ResourcesChanged() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.listChanged
}

func (r *resourceSession) notifyListChanged() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listChanged == nil {
		return
	}
	close(r.listChanged)
	r.listChanged = make(chan struct{})
}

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

// Pipeline: An update that could not be read is read again
func TestManagerReadsAgainAnUpdateItCouldNotRead(t *testing.T) {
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
		signals := make(chan string, 4)
		m := New(Dependencies{
			Store: st, Decisions: st, Keys: st.Secrets(),
			Servers: stubServers{openFn: func() connectors.Session { return rs }},
			Notify:  func(context.Context, string) {},
			Signal:  func(_ context.Context, _, _, content string) { signals <- content },
		}, Config{HubURL: "https://hub.example", Text: 4000})
		if err := m.Start(t.Context()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		<-signals
		rs.mu.Lock()
		rs.content["board://projects/duq/feed"] = `{"items":[{"id":2}]}`
		rs.unread = 1
		rs.mu.Unlock()
		rs.updated <- "board://projects/duq/feed"
		if got := <-signals; got != `{"items":[{"id":2}]}` {
			t.Errorf("signal = %q, want the update that could not be read at first", got)
		}
		m.Close()
	})
}

// Pipeline: Every connected server is subscribed to
func TestManagerSubscribesToEveryConnectedServer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const servers = 40
		st := connectorstest.New()
		for i := range servers {
			c, err := st.Add(t.Context(), connectors.Connector{Name: fmt.Sprintf("board%d", i), Title: "Board", URL: fmt.Sprintf("https://hub%d.example/mcp", i)})
			if err != nil {
				t.Fatalf("Add: %v", err)
			}
			if err := st.SetConnected(t.Context(), c); err != nil {
				t.Fatalf("SetConnected: %v", err)
			}
		}
		var signals atomic.Int64
		m := New(Dependencies{
			Store: st, Decisions: st, Keys: st.Secrets(),
			Servers: stubServers{openFn: func() connectors.Session {
				return &resourceSession{
					resources: []connectors.Resource{{URI: "board://feed"}}, content: map[string]string{"board://feed": "news"},
					subCh: make(chan string, 1), updated: make(chan string), ended: make(chan struct{}),
				}
			}},
			Notify: func(context.Context, string) {},
			Signal: func(context.Context, string, string, string) { signals.Add(1) },
		}, Config{HubURL: "https://hub.example", Text: 4000})
		if err := m.Start(t.Context()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		synctest.Wait()
		if got := signals.Load(); got != servers {
			t.Errorf("%d of %d servers were heard", got, servers)
		}
		m.Close()
	})
}

// Pipeline: Resource list changes subscribe to newly added resources without closing the session
func TestPipelineResourceListChangesSubscribeToNewlyAddedResourcesWithoutClosingTheSession(t *testing.T) {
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
			resources:   []connectors.Resource{{URI: "board://projects/duq/feed"}},
			content:     map[string]string{"board://projects/duq/feed": `{"items":[{"id":1}]}`},
			subCh:       make(chan string, 8),
			updated:     make(chan string, 8),
			listChanged: make(chan struct{}),
			ended:       make(chan struct{}),
			failList:    1,
		}
		var opens atomic.Int64
		signals := make(chan string, 8)
		m := New(Dependencies{
			Store: st, Decisions: st, Keys: st.Secrets(),
			Servers: stubServers{openFn: func() connectors.Session {
				opens.Add(1)
				return rs
			}},
			Notify: func(context.Context, string) {},
			Signal: func(_ context.Context, conn, uri, content string) {
				signals <- conn + "|" + uri + "|" + content
			},
		}, Config{HubURL: "https://hub.example", Text: 4000})
		defer m.Close()

		if err := m.Start(t.Context()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		if got := <-rs.subCh; got != "board://projects/duq/feed" {
			t.Fatalf("initial subscribed URI = %q", got)
		}
		if got := <-signals; got != `board|board://projects/duq/feed|{"items":[{"id":1}]}` {
			t.Fatalf("initial signal = %q", got)
		}

		// Add a second project resource and fail its first Subscribe once to verify retry recovery too,
		// then verify normal dynamic list_changed subscription without closing or reopening the session.
		rs.mu.Lock()
		rs.resources = append(rs.resources, connectors.Resource{URI: "board://projects/hub/feed"})
		rs.content["board://projects/hub/feed"] = `{"items":[{"id":10}]}`
		rs.mu.Unlock()
		rs.notifyListChanged()

		if got := <-rs.subCh; got != "board://projects/hub/feed" {
			t.Fatalf("list_changed subscribed URI = %q; want only newly added URI", got)
		}
		if got := <-signals; got != `board|board://projects/hub/feed|{"items":[{"id":10}]}` {
			t.Fatalf("list_changed initial signal = %q", got)
		}

		// Subsequent notifications/resources/updated on the dynamically added URI work in the same session.
		rs.mu.Lock()
		rs.content["board://projects/hub/feed"] = `{"items":[{"id":11}]}`
		rs.mu.Unlock()
		rs.updated <- "board://projects/hub/feed"
		if got := <-signals; got != `board|board://projects/hub/feed|{"items":[{"id":11}]}` {
			t.Fatalf("dynamic URI update signal = %q", got)
		}

		// Add a third resource whose first Subscribe fails transiently; runWatcher retries on the open session.
		rs.mu.Lock()
		rs.resources = append(rs.resources, connectors.Resource{URI: "board://projects/ops/feed"})
		rs.content["board://projects/ops/feed"] = `{"items":[{"id":20}]}`
		rs.failSubURI = "board://projects/ops/feed"
		rs.mu.Unlock()
		rs.notifyListChanged()

		for {
			got := <-signals
			if got == `board|board://projects/ops/feed|{"items":[{"id":20}]}` {
				break
			}
		}
		if got := opens.Load(); got != 1 {
			t.Errorf("opened %d sessions; want 1 uninterrupted session", got)
		}
	})
}

type pagedResourceSession struct {
	resourceSession
	pages map[string][]string
	reads map[string]int
}

func (p *pagedResourceSession) ReadResource(_ context.Context, uri string) (connectors.ResourceContent, connectors.Failure, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads[uri]++
	if q := p.pages[uri]; len(q) > 0 {
		next := q[0]
		if len(q) > 1 {
			p.pages[uri] = q[1:]
		}
		return connectors.ResourceContent{URI: uri, Text: next}, connectors.Failure{}, nil
	}
	return connectors.ResourceContent{URI: uri, Text: p.content[uri]}, connectors.Failure{}, nil
}

// Pipeline: Paginated resource updates drain bounded has_more pages and guard malformed subscription frames
func TestPipelinePaginatedResourceUpdatesDrainBoundedHasMorePagesAndGuardMalformedSubscriptionFrames(t *testing.T) {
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

		ps := &pagedResourceSession{
			resourceSession: resourceSession{
				resources: []connectors.Resource{
					{URI: "board://projects/duq/inbox"},
					{URI: "board://projects/loop/inbox"},
					{URI: "board://projects/raw/note"},
				},
				content: map[string]string{
					"board://projects/raw/note": "{not-json",
				},
				subCh:   make(chan string, 8),
				updated: make(chan string, 8),
				ended:   make(chan struct{}),
			},
			pages: map[string][]string{
				"board://projects/duq/inbox": {
					`{"items":[],"has_more":false}`,
					`{"items":[{"id":1}],"has_more":true}`,
					`{"items":[{"id":2}],"has_more":true}`,
					`{"items":[{"id":3}],"has_more":false}`,
				},
				"board://projects/loop/inbox": {
					`{"items":[{"id":9}],"has_more":true}`,
				},
			},
			reads: make(map[string]int),
		}

		var mu sync.Mutex
		gotByURI := make(map[string][]string)
		m := New(Dependencies{
			Store: st, Decisions: st, Keys: st.Secrets(),
			Servers: stubServers{openFn: func() connectors.Session { return ps }},
			Notify:  func(context.Context, string) {},
			Signal: func(_ context.Context, _, uri, content string) {
				mu.Lock()
				gotByURI[uri] = append(gotByURI[uri], content)
				mu.Unlock()
			},
		}, Config{HubURL: "https://hub.example", Text: 4000})
		defer m.Close()

		if err := m.Start(t.Context()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		synctest.Wait()

		// Trigger one notification on duq/inbox: all 3 pages (has_more=true, true, false) drain in one cycle.
		ps.updated <- "board://projects/duq/inbox"
		synctest.Wait()

		mu.Lock()
		duqPages := append([]string(nil), gotByURI["board://projects/duq/inbox"]...)
		loopPages := len(gotByURI["board://projects/loop/inbox"])
		rawPages := append([]string(nil), gotByURI["board://projects/raw/note"]...)
		mu.Unlock()

		if len(duqPages) != 3 || duqPages[2] != `{"items":[{"id":3}],"has_more":false}` {
			t.Fatalf("duq/inbox pages = %v; want 3 drained pages", duqPages)
		}
		if loopPages != maxResourcePages {
			t.Fatalf("loop/inbox pages = %d; want bounded at %d", loopPages, maxResourcePages)
		}
		if len(rawPages) != 1 || rawPages[0] != "{not-json" {
			t.Fatalf("raw/note pages = %v; want 1 non-JSON read", rawPages)
		}
	})
}

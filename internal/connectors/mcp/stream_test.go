package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

const feed = "board://projects/duq/feed"

// restarting is a handler that ends the subscriptions/listen streams it holds when it is told to, as a server that is
// started anew does, and goes on answering.
type restarting struct {
	http.Handler
	mu      sync.Mutex
	streams []context.CancelFunc
}

func (r *restarting) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		panic(err)
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	if bytes.Contains(body, []byte(`"subscriptions/listen"`)) {
		ctx, cancel := context.WithCancel(req.Context())
		defer cancel()
		r.mu.Lock()
		r.streams = append(r.streams, cancel)
		r.mu.Unlock()
		req = req.WithContext(ctx)
	}
	r.Handler.ServeHTTP(w, req)
}

func (r *restarting) restart() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cancel := range r.streams {
		cancel()
	}
	r.streams = nil
}

// board returns a server with the resource feed, whose tool and resource lists change according to toolsListed and
// resourcesListed, and which answers a subscription with refusal.
func board(toolsListed, resourcesListed bool, refusal error) *sdk.Server {
	srv := sdk.NewServer(&sdk.Implementation{Name: "board", Version: "1.0"}, &sdk.ServerOptions{
		Capabilities: &sdk.ServerCapabilities{
			Tools:     &sdk.ToolCapabilities{ListChanged: toolsListed},
			Resources: &sdk.ResourceCapabilities{Subscribe: true, ListChanged: resourcesListed},
		},
		SubscribeHandler:   func(context.Context, *sdk.SubscribeRequest) error { return refusal },
		UnsubscribeHandler: func(context.Context, *sdk.UnsubscribeRequest) error { return nil },
	})
	srv.AddTool(&sdk.Tool{Name: "card", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{}, nil
		})
	return srv
}

// heard opens a session with the server behind a handler that restarts.
func heard(t *testing.T, srv *sdk.Server) (connectors.Session, *restarting) {
	t.Helper()
	handler := &restarting{Handler: sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv }, &sdk.StreamableHTTPOptions{Stateless: true})}
	c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)
	sess, failed, err := c.Open(t.Context(), connectors.Server{URL: "https://hub.example/mcp"})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open: failed=%+v err=%v", failed, err)
	}
	return sess, handler
}

func resourcesOf(t *testing.T, sess connectors.Session) connectors.Resources {
	t.Helper()
	res, ok := sess.(connectors.Resources)
	if !ok {
		t.Fatal("the session does not implement connectors.Resources")
	}
	return res
}

func hasEnded(sess connectors.Session) bool {
	synctest.Wait()
	select {
	case <-sess.Ended():
		return true
	default:
		return false
	}
}

// Pipeline: A server that restarted ends the session it was heard in
func TestTheEndOfAStreamOfTheServerEndsTheSession(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		toolsChanged     bool
		resourcesChanged bool
	}{
		"of a resource":          {},
		"of the list of tools":   {toolsChanged: true},
		"of the list of entries": {resourcesChanged: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				sess, server := heard(t, board(tc.toolsChanged, tc.resourcesChanged, nil))
				defer sess.Close()
				if !tc.toolsChanged && !tc.resourcesChanged {
					if failed, err := resourcesOf(t, sess).Subscribe(t.Context(), feed); failed.Occurred() || err != nil {
						t.Fatalf("Subscribe: failed=%+v err=%v", failed, err)
					}
				}
				if hasEnded(sess) {
					t.Fatal("the session ended while the server was up")
				}
				server.restart()
				if !hasEnded(sess) {
					t.Error("the session goes on with no stream to hear the server over")
				}
			})
		})
	}
}

// Pipeline: An event-stream subscription outlives the response body limit
func TestPipelineAnEventStreamSubscriptionOutlivesTheResponseBodyLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		srv := board(false, false, nil)
		handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv }, &sdk.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
		})
		c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, 1500, discard)
		sess, failed, err := c.Open(t.Context(), connectors.Server{URL: "https://hub.example/mcp"})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open: failed=%+v err=%v", failed, err)
		}
		defer sess.Close()

		res := resourcesOf(t, sess)
		if failed, err := res.Subscribe(t.Context(), feed); failed.Occurred() || err != nil {
			t.Fatalf("Subscribe: failed=%+v err=%v", failed, err)
		}
		const updates = 25
		for range updates {
			if err := srv.ResourceUpdated(t.Context(), &sdk.ResourceUpdatedNotificationParams{URI: feed}); err != nil {
				t.Fatalf("ResourceUpdated: %v", err)
			}
			if got := <-res.Updated(); got != feed {
				t.Fatalf("Updated() = %q, want %q", got, feed)
			}
		}
		if hasEnded(sess) {
			t.Fatal("the session ended after cumulative text/event-stream bytes exceeded Limits.Body")
		}
	})
}

func TestOpenSurvivesStalledListChangedStreamWithNilChangedChannels(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		srv := board(true, true, nil)
		base := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv }, &sdk.StreamableHTTPOptions{Stateless: true})
		release := make(chan struct{})
		defer close(release)
		stalling := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				panic(err)
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			if bytes.Contains(body, []byte(`"subscriptions/listen"`)) {
				<-release
				return
			}
			base.ServeHTTP(w, req)
		})
		c := newClient(t, handlerTransport{t: t, handler: stalling}, resultLimit, bodyLimit, discard)
		sess, failed, err := c.Open(t.Context(), connectors.Server{URL: "https://hub.example/mcp"})
		if failed.Occurred() || err != nil {
			t.Fatalf("Open: failed=%+v err=%v", failed, err)
		}
		defer sess.Close()
		if sess.Changed() != nil {
			t.Error("Changed() != nil after stalled subscriptions/listen")
		}
		if rc, ok := sess.(connectors.ResourcesChanged); !ok || rc.ResourcesChanged() != nil {
			t.Errorf("ResourcesChanged() = (%v, %+v); want (true, nil)", ok, rc)
		}
	})
}

func TestASubscriptionTheServerRefusesFailsAndEndsNoSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		sess, _ := heard(t, board(false, false, errors.New("no such resource")))
		defer sess.Close()
		failed, err := resourcesOf(t, sess).Subscribe(t.Context(), feed)
		if !failed.Occurred() || failed.Refused || err != nil {
			t.Errorf("Subscribe: failed=%+v err=%v; want the failure of the server", failed, err)
		}
		if hasEnded(sess) {
			t.Error("a refused subscription ended the session")
		}
	})
}

func TestAnUnsubscriptionEndsNoSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		sess, _ := heard(t, board(false, false, nil))
		defer sess.Close()
		res := resourcesOf(t, sess)
		if failed, err := res.Subscribe(t.Context(), feed); failed.Occurred() || err != nil {
			t.Fatalf("Subscribe: failed=%+v err=%v", failed, err)
		}
		if failed, err := res.Unsubscribe(t.Context(), feed); failed.Occurred() || err != nil {
			t.Fatalf("Unsubscribe: failed=%+v err=%v", failed, err)
		}
		if hasEnded(sess) {
			t.Error("Duq's own end of a subscription ended the session")
		}
	})
}

func TestUpdatesNobodyHearsEndTheSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		srv := board(false, false, nil)
		sess, _ := heard(t, srv)
		defer sess.Close()
		if failed, err := resourcesOf(t, sess).Subscribe(t.Context(), feed); failed.Occurred() || err != nil {
			t.Fatalf("Subscribe: failed=%+v err=%v", failed, err)
		}
		for range 33 {
			if err := srv.ResourceUpdated(t.Context(), &sdk.ResourceUpdatedNotificationParams{URI: feed}); err != nil {
				t.Fatalf("ResourceUpdated: %v", err)
			}
		}
		if !hasEnded(sess) {
			t.Error("an update was lost and the session goes on")
		}
	})
}

func TestSubscriptionMiddlewareGuardsNilNotificationsAndClonesResourceSlice(t *testing.T) {
	t.Parallel()
	s := &session{
		ended:   make(chan struct{}),
		streams: make(map[string]*stream),
	}
	called := 0
	next := func(context.Context, string, sdk.Request) (sdk.Result, error) {
		called++
		return &sdk.CallToolResult{}, nil
	}

	// Nil params in streaming/acknowledging pass straight through without panicking.
	if _, err := s.streaming(next)(t.Context(), "subscriptions/listen",
		&sdk.ClientRequest[*sdk.SubscriptionsListenParams]{Params: nil}); err != nil {
		t.Fatalf("streaming(nil) err: %v", err)
	}
	if _, err := s.acknowledging(next)(t.Context(), "notifications/subscriptions/acknowledged",
		&sdk.ServerRequest[*sdk.SubscriptionsAcknowledgedParams]{Params: nil}); err != nil {
		t.Fatalf("acknowledging(nil) err: %v", err)
	}
	if called != 2 || len(s.streams) != 0 {
		t.Fatalf("called=%d streams=%d, want 2 and 0", called, len(s.streams))
	}

	// Spare capacity in ResourceSubscriptions backing array must never be overwritten when listTools is appended.
	feedStream := s.stream(feed)
	listStream := s.stream(listTools)
	backing := []string{feed, "preserve-me"}
	ackReq := &sdk.ServerRequest[*sdk.SubscriptionsAcknowledgedParams]{
		Params: &sdk.SubscriptionsAcknowledgedParams{
			Notifications: sdk.NotificationSubscriptions{
				ResourceSubscriptions: backing[:1],
				ToolsListChanged:      true,
			},
		},
	}
	if _, err := s.acknowledging(next)(t.Context(), "notifications/subscriptions/acknowledged", ackReq); err != nil {
		t.Fatalf("acknowledging(slice) err: %v", err)
	}
	if backing[1] != "preserve-me" {
		t.Fatalf("ResourceSubscriptions backing array mutated: got %q, want preserve-me", backing[1])
	}
	if !feedStream.acknowledged || !listStream.acknowledged {
		t.Fatalf("acknowledged = (feed=%v, list=%v), want both true", feedStream.acknowledged, listStream.acknowledged)
	}
}

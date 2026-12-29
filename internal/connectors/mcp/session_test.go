package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// sessionHeader is the header of the session identifier of the streamable HTTP transport.
const sessionHeader = "Mcp-Session-Id"

// counting returns a server whose tool count answers how many times the session of its call called it: what the
// server keeps for a session between two requests.
func counting() *sdk.Server {
	var mu sync.Mutex
	calls := map[string]int{}
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{Name: "count", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			mu.Lock()
			defer mu.Unlock()
			calls[req.Session.ID()]++
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: strconv.Itoa(calls[req.Session.ID()])}}}, nil
		})
	return server
}

// stateful returns the handler of a server of the streamable HTTP transport that gives each session an identifier
// and speaks the revision of MCP that has them.
func stateful(server *sdk.Server) http.Handler {
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
}

// ending is a handler that passes every request on until the server ends its sessions: it then answers a request
// that carries a session identifier with the status 404 and the body, and counts the requests it ended so.
type ending struct {
	http.Handler
	body  string
	ended atomic.Bool
	met   atomic.Int64
}

func (e *ending) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if e.ended.Load() && req.Header.Get(sessionHeader) != "" {
		e.met.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte(e.body)); err != nil { //nolint:gosec // G705: the body is the test's own.
			panic(err)
		}
		return
	}
	e.Handler.ServeHTTP(w, req)
}

func TestPipelineAServerKeepsBetweenTwoCallsOfASessionWhatTheFirstToldIt(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	client := newClient(t, handlerTransport{t: t, handler: rec.wrap(stateful(counting()))}, resultLimit, bodyLimit, discard)
	session, failed, err := client.Open(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: connectors.StreamableHTTP})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open() = %+v, %v; want a session", failed, err)
	}
	defer session.Close()

	listed, _, listErr := session.Tools(t.Context())
	first, _, firstErr := session.Call(t.Context(), "count", json.RawMessage(`{}`))
	second, _, secondErr := session.Call(t.Context(), "count", json.RawMessage(`{}`))

	if listErr != nil || firstErr != nil || secondErr != nil || len(listed) != 1 || !first.Equal(tools.Result{Content: "1"}) || !second.Equal(tools.Result{Content: "2"}) {
		t.Errorf("Tools(), Call(count), Call(count) = %+v, %+v, %+v (%v, %v, %v); want the one tool, then 1, then 2: the second call in the session of the first",
			listed, first, second, listErr, firstErr, secondErr)
	}
	ids := map[string]int{}
	for _, h := range rec.all() {
		ids[h.Get(sessionHeader)]++
	}
	delete(ids, "")
	if len(ids) != 1 {
		t.Errorf("the requests carried the session identifiers %v; want the one the server gave when the session was opened", ids)
	}
}

func TestPipelineASessionTheServerEndedIsEndedAndItsRequestIsTheServersFailure(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, body string }{
		{name: "with_no_body"},
		{name: "with_an_error_of_json_rpc", body: `{"jsonrpc":"2.0","error":{"code":-32001,"message":"Session not found"},"id":null}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			server := &ending{Handler: stateful(counting()), body: c.body}
			client := newClient(t, handlerTransport{t: t, handler: server}, resultLimit, bodyLimit, discard)
			at := connectors.Server{URL: "http://server.test/mcp", Transport: connectors.StreamableHTTP}
			session, failed, err := client.Open(t.Context(), at)
			if failed.Occurred() || err != nil {
				t.Fatalf("Open() = %+v, %v; want a session", failed, err)
			}
			if _, failed, err := session.Call(t.Context(), "count", json.RawMessage(`{}`)); failed.Occurred() || err != nil {
				t.Fatalf("Call(count) = %+v, %v; want a result", failed, err)
			}
			select {
			case <-session.Ended():
				t.Fatal("the session is ended before the server ended it")
			default:
			}

			server.ended.Store(true)
			_, failed, err = session.Call(t.Context(), "count", json.RawMessage(`{}`))

			if err != nil || !failed.Occurred() || failed.Refused {
				t.Errorf("Call(count) in a session the server ended = %+v, %v; want a failure that is no refusal, nil", failed, err)
			}
			<-session.Ended()
			session.Close()
			if met := server.met.Load(); met != 1 {
				t.Errorf("the server answered 404 to %d requests of the ended session; want the one call, and no request after it", met)
			}

			server.ended.Store(false)
			again, failed, err := client.Open(t.Context(), at)
			if failed.Occurred() || err != nil {
				t.Fatalf("Open() after the end = %+v, %v; want a session", failed, err)
			}
			defer again.Close()
			if got, failed, err := again.Call(t.Context(), "count", json.RawMessage(`{}`)); failed.Occurred() || err != nil || got.Content != "1" {
				t.Errorf("Call(count) in the session opened anew = %+v, %+v, %v; want 1, the first call of another session", got, failed, err)
			}
		})
	}
}

func TestPipelineASessionTheServerRefusedDuqInIsEnded(t *testing.T) {
	t.Parallel()
	var refusing atomic.Bool
	inner := stateful(counting())
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if refusing.Load() && req.Method == http.MethodPost {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		inner.ServeHTTP(w, req)
	})
	client := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)
	session, failed, err := client.Open(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: connectors.StreamableHTTP})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open() = %+v, %v; want a session", failed, err)
	}
	defer session.Close()

	refusing.Store(true)
	_, failed, err = session.Call(t.Context(), "count", json.RawMessage(`{}`))

	if err != nil || !failed.Refused {
		t.Errorf("Call(count) in a session the server answers 401 in = %+v, %v; want a refusal, nil", failed, err)
	}
	select {
	case <-session.Ended():
	default:
		t.Error("the session the server refused Duq in is not ended")
	}
}

// expiring returns the OAuth of a server with the kept token t1, valid for a minute, renewed at tokenURL.
func expiring(tokenURL string) *connectors.OAuth {
	g := json.RawMessage(`{"client_id":"` + client.ClientID + `","token_url":"` + tokenURL +
		`","token":{"access_token":"t1","refresh_token":"r","expiry":"` + time.Now().Add(time.Minute).Format(time.RFC3339) + `"}}`)
	return &connectors.OAuth{Client: client, Grant: g, Grants: &connectorstest.Grants{Kept: []json.RawMessage{g}}}
}

// unreachable is an http.RoundTripper that fails every request to the authorization server auth.test while it is
// down, and passes every other on.
type unreachable struct {
	http.RoundTripper
	down atomic.Bool
}

func (u *unreachable) RoundTrip(req *http.Request) (*http.Response, error) {
	if u.down.Load() && req.URL.Host == "auth.test" {
		return nil, errors.New("unreachable")
	}
	return u.RoundTripper.RoundTrip(req)
}

func TestPipelineASessionRenewsItsSignInAfterTheRequestThatOpenedItEnded(t *testing.T) {
	t.Parallel()
	tool := &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)}
	for _, c := range []struct {
		name  string
		down  bool
		check func(t *testing.T, asked *authorization, failed connectors.Failure, err error)
	}{
		{name: "by_the_token_endpoint", check: func(t *testing.T, asked *authorization, failed connectors.Failure, err error) {
			t.Helper()
			if failed.Occurred() || err != nil || asked.tokens != 1 {
				t.Errorf("Call(c) after the token expired = %+v, %v, the token endpoint asked %d times; want a result of the token renewed once", failed, err, asked.tokens)
			}
		}},
		{name: "and_a_token_endpoint_that_cannot_be_reached_is_the_servers_failure", down: true, check: func(t *testing.T, _ *authorization, failed connectors.Failure, err error) {
			t.Helper()
			if err != nil || failed.Refused || failed.Cause == nil || !strings.Contains(failed.Cause.Error(), "unreachable") {
				t.Errorf("Call(c) with an unreachable token endpoint = %+v, %v; want a failure that is no refusal whose cause holds %q, nil", failed, err, "unreachable")
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				asked := &authorization{}
				transport := &unreachable{RoundTripper: handlerTransport{t: t, handler: protected(t, asked, true, tool)}}
				client := newClient(t, transport, resultLimit, bodyLimit, discard)
				session, failed, err := client.Open(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: connectors.StreamableHTTP, OAuth: expiring("https://auth.test/token")})
				if failed.Occurred() || err != nil {
					t.Fatalf("Open() = %+v, %v; want a session", failed, err)
				}
				defer session.Close()

				later, cancel := context.WithTimeout(t.Context(), time.Hour)
				<-later.Done()
				cancel()
				transport.down.Store(c.down)
				_, failed, err = session.Call(t.Context(), "c", json.RawMessage(`{}`))
				transport.down.Store(false)

				c.check(t, asked, failed, err)
			})
		})
	}
}

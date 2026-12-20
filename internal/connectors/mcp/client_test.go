package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// timeout is the bound of one call in these tests.
const timeout = 5 * time.Second

// limits are the bounds of a call in these tests, unless a test gives its own.
var limits = Limits{Result: 100000, Body: 10485760}

// recorder keeps the headers of the requests a handler served.
type recorder struct {
	mu      sync.Mutex
	headers []http.Header
}

func (r *recorder) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.headers = append(r.headers, req.Header.Clone())
		r.mu.Unlock()
		h.ServeHTTP(w, req)
	})
}

// all returns the headers of every request.
func (r *recorder) all() []http.Header {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.headers
}

// newServer returns an MCP server of the SDK that lists one tool on each page and has the tools.
func newServer(offered ...*sdk.Tool) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, &sdk.ServerOptions{PageSize: 1})
	for _, tool := range offered {
		server.AddTool(tool, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{}, nil
		})
	}
	return server
}

// streamable returns the client of a server served over the streamable HTTP transport, and the recorder of its
// requests.
func streamable(t *testing.T, server *sdk.Server) (*Client, *recorder) {
	t.Helper()
	rec := &recorder{}
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	return New(handlerTransport{t: t, handler: rec.wrap(handler)}, timeout, limits), rec
}

func TestToolsReadsEveryPageWithTheHeaders(t *testing.T) {
	t.Parallel()
	client, rec := streamable(t, newServer(
		&sdk.Tool{Name: "a.b", Description: "Does a", InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`)},
		&sdk.Tool{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)},
	))

	got, err := client.Tools(t.Context(), Server{
		URL: "http://server.test/mcp", Transport: "streamable-http", Headers: map[string]string{"X-Key": "k"},
	}, wide)

	want := []Definition{
		{Name: "a.b", Description: "Does a", InputSchema: json.RawMessage(`{"properties":{"q":{"type":"string"}},"type":"object"}`)},
		{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}
	if err != nil || !reflect.DeepEqual(got.Definitions, want) {
		t.Fatalf("Tools returned %s, %v; want %s", got.Definitions, err, want)
	}
	for _, h := range rec.all() {
		if h.Get("X-Key") != "k" {
			t.Fatalf("a request had the headers %v, want X-Key: k", h)
		}
	}
}

func TestToolsSpeaksTheSSETransport(t *testing.T) {
	t.Parallel()
	server := newServer(&sdk.Tool{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)})
	handler := sdk.NewSSEHandler(func(*http.Request) *sdk.Server { return server }, nil)
	client := New(handlerTransport{t: t, handler: handler}, timeout, limits)

	got, err := client.Tools(t.Context(), Server{URL: "http://server.test/sse", Transport: "sse"}, wide)

	want := []Definition{{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)}}
	if err != nil || !reflect.DeepEqual(got.Definitions, want) {
		t.Fatalf("Tools returned %s, %v; want %s", got.Definitions, err, want)
	}
}

func TestAnUnknownTransportIsAnError(t *testing.T) {
	t.Parallel()
	client, rec := streamable(t, newServer())

	_, err := client.Tools(t.Context(), Server{URL: "http://server.test/mcp", Transport: "websocket"}, wide)

	if err == nil || err.Error() != `unknown transport "websocket"` {
		t.Fatalf("Tools returned %v, want the unknown transport named", err)
	}
	if len(rec.all()) != 0 {
		t.Fatalf("the server was sent %d requests, want none", len(rec.all()))
	}
}

func TestAServerThatAnswers401IsUnauthorized(t *testing.T) {
	t.Parallel()
	for _, transport := range []string{"streamable-http", "sse"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			})
			client := New(handlerTransport{t: t, handler: handler}, timeout, limits)

			_, err := client.Tools(t.Context(), Server{URL: "http://server.test/mcp", Transport: transport}, wide)

			if !errors.Is(err, ErrUnauthorized) {
				t.Fatalf("Tools returned %v, want ErrUnauthorized", err)
			}
		})
	}
}

func TestCallSendsTheToolAndReturnsTheTextOfTheResult(t *testing.T) {
	t.Parallel()
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	var arguments json.RawMessage
	server.AddTool(&sdk.Tool{Name: "z.1", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			arguments = req.Params.Arguments
			return &sdk.CallToolResult{
				Content: []sdk.Content{
					&sdk.TextContent{Text: "first"},
					&sdk.ImageContent{Data: []byte("png"), MIMEType: "image/png"},
					&sdk.TextContent{Text: "second"},
				},
				IsError: true,
			}, nil
		})
	client, rec := streamable(t, server)

	got, err := client.Call(t.Context(), Server{
		URL: "http://server.test/mcp", Transport: "streamable-http", Headers: map[string]string{"X-Key": "k"},
	}, "z.1", json.RawMessage(`{"q":1}`))

	want := tools.Result{Content: "first\n[image]\nsecond", IsError: true}
	if err != nil || got != want {
		t.Fatalf("Call returned %+v, %v; want %+v", got, err, want)
	}
	if string(arguments) != `{"q":1}` {
		t.Fatalf("the server was given the arguments %s, want {\"q\":1}", arguments)
	}
	if h := rec.all(); len(h) == 0 || h[len(h)-1].Get("X-Key") != "k" {
		t.Fatalf("the requests had the headers %v, want X-Key: k", h)
	}
}

func TestACallIsBoundedByTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		silent := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release })
		client := New(handlerTransport{t: t, handler: silent}, timeout, limits)
		start := time.Now()

		_, err := client.Call(t.Context(), Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
			"slow", json.RawMessage(`{}`))

		close(release)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) < timeout {
			t.Fatalf("Call returned %v after %v, want the deadline of %v", err, time.Since(start), timeout)
		}
	})
}

func TestALongResultIsCut(t *testing.T) {
	t.Parallel()
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{Name: "long", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "0123456789abcdefghijklmno"}}}, nil
		})
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	client := New(handlerTransport{t: t, handler: handler}, timeout, Limits{Result: 10, Body: limits.Body})

	got, err := client.Call(t.Context(), Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		"long", json.RawMessage(`{}`))

	want := tools.Result{Content: "0123456789… (cut: the result was 25 bytes)"}
	if err != nil || got != want {
		t.Fatalf("Call returned %+v, %v; want %+v", got, err, want)
	}
}

func TestAResultIsCutAtACharactersBoundary(t *testing.T) {
	t.Parallel()
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{Name: "long", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "ééé"}}}, nil
		})
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	client := New(handlerTransport{t: t, handler: handler}, timeout, Limits{Result: 3, Body: limits.Body})

	got, err := client.Call(t.Context(), Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		"long", json.RawMessage(`{}`))

	want := tools.Result{Content: "é… (cut: the result was 6 bytes)"}
	if err != nil || got != want {
		t.Fatalf("Call returned %+v, %v; want %+v", got, err, want)
	}
}

func TestTheKeyNeverLeavesTheServersOrigin(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("server.test/sse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if _, err := w.Write([]byte("event: endpoint\ndata: https://other.test/messages\n\n")); err != nil {
			t.Error(err)
		}
		<-r.Context().Done()
	})
	mux.HandleFunc("other.test/messages", func(http.ResponseWriter, *http.Request) {
		t.Error("other.test was sent a request")
	})
	c := New(handlerTransport{t: t, handler: mux}, timeout, limits)

	_, err := c.Tools(t.Context(), Server{URL: "https://server.test/sse", Transport: "sse", Headers: map[string]string{"X-Key": "k"}}, wide)

	if err == nil || !strings.Contains(err.Error(), "https://other.test is not the server's address") {
		t.Fatalf("Tools returned %v, want the other origin refused", err)
	}
}

func TestAnOriginIsComparedAsAHost(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]string{
		{"https://Example.org./mcp", "https://example.org:443/messages"},
		{"https://EXAMPLE.org:8443/mcp", "https://example.org.:8443/x"},
	} {
		a, errA := url.Parse(pair[0])
		b, errB := url.Parse(pair[1])
		if errA != nil || errB != nil || origin(a) != origin(b) {
			t.Errorf("origin(%s) = %q and origin(%s) = %q, want them equal", pair[0], origin(a), pair[1], origin(b))
		}
	}
	a, errA := url.Parse("https://example.org/mcp")
	b, errB := url.Parse("http://example.org/mcp")
	if errA != nil || errB != nil || origin(a) == origin(b) {
		t.Fatalf("origin of https and of http are both %q, want them to differ", origin(a))
	}
}

// wide is a bound of the reading of the tools of a server that the tests do not reach.
var wide = Bound{Tools: 1000, Bytes: 1 << 20}

func TestToolsReadsNoMorePagesThanTheToolsBoundAndOne(t *testing.T) {
	t.Parallel()
	server := newServer()
	var pages atomic.Int32
	server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if method != "tools/list" {
				return next(ctx, method, req)
			}
			pages.Add(1)
			return &sdk.ListToolsResult{Tools: []*sdk.Tool{}, NextCursor: "more"}, nil
		}
	})
	client, _ := streamable(t, server)

	got, err := client.Tools(t.Context(), Server{URL: "http://server.test/mcp", Transport: "streamable-http"}, Bound{Tools: 3, Bytes: 1 << 20})

	if err != nil || !got.Unread || len(got.Definitions) != 0 || pages.Load() != 4 {
		t.Fatalf("Tools returned %+v, %v after %d pages; want nothing read and more unread after 4 pages", got, err, pages.Load())
	}
}

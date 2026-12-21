package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// timeout is the bound of one call in these tests.
const timeout = 5 * time.Second

// resultLimit and bodyLimit are the bounds of a call's result and of one response in these tests.
const (
	resultLimit = 100000
	bodyLimit   = 10485760
)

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
func newServer(tools ...*sdk.Tool) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, &sdk.ServerOptions{PageSize: 1})
	for _, tool := range tools {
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
	return New(handlerTransport{t: t, handler: rec.wrap(handler)}, timeout, resultLimit, bodyLimit), rec
}

func TestToolsReadsEveryPageWithTheHeaders(t *testing.T) {
	t.Parallel()
	client, rec := streamable(t, newServer(
		&sdk.Tool{Name: "a.b", Description: "Does a", InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`)},
		&sdk.Tool{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)},
	))

	got, err := client.Tools(t.Context(), connectors.Server{
		URL: "http://server.test/mcp", Transport: "streamable-http", Headers: map[string]string{"X-Key": "k"},
	})

	want := []connectors.Definition{
		{Name: "a.b", Description: "Does a", InputSchema: json.RawMessage(`{"properties":{"q":{"type":"string"}},"type":"object"}`)},
		{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %s, %v; want %s", got, err, want)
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
	client := New(handlerTransport{t: t, handler: handler}, timeout, resultLimit, bodyLimit)

	got, err := client.Tools(t.Context(), connectors.Server{URL: "http://server.test/sse", Transport: "sse"})

	want := []connectors.Definition{{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Tools returned %s, %v; want %s", got, err, want)
	}
}

func TestAnUnknownTransportIsAnError(t *testing.T) {
	t.Parallel()
	client, rec := streamable(t, newServer())

	_, err := client.Tools(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "websocket"})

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
			client := New(handlerTransport{t: t, handler: handler}, timeout, resultLimit, bodyLimit)

			_, err := client.Tools(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: transport})

			if !errors.Is(err, connectors.ErrUnauthorized) {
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

	got, err := client.Call(t.Context(), connectors.Server{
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

func TestALongResultIsCut(t *testing.T) {
	t.Parallel()
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{Name: "long", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "0123456789abcdefghijklmno"}}}, nil
		})
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	client := New(handlerTransport{t: t, handler: handler}, timeout, 10, bodyLimit)

	got, err := client.Call(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		"long", json.RawMessage(`{}`))

	if want := "0123456789… (cut: the result was 25 bytes)"; err != nil || got.Content != want {
		t.Fatalf("Call returned %+v, %v; want %q", got, err, want)
	}
}

func TestPipelineAResultIsCutBetweenCharacters(t *testing.T) {
	t.Parallel()
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{Name: "long", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "012345678éabc"}}}, nil
		})
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	client := New(handlerTransport{t: t, handler: handler}, timeout, 10, bodyLimit)

	got, err := client.Call(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		"long", json.RawMessage(`{}`))

	if want := "012345678… (cut: the result was 14 bytes)"; err != nil || got.Content != want {
		t.Fatalf("Call returned %+v, %v; want %q", got, err, want)
	}
}

func TestACallIsBoundedByTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		silent := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release })
		client := New(handlerTransport{t: t, handler: silent}, timeout, resultLimit, bodyLimit)
		start := time.Now()

		_, err := client.Call(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
			"slow", json.RawMessage(`{}`))

		close(release)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) < timeout {
			t.Fatalf("Call returned %v after %v, want the deadline of %v", err, time.Since(start), timeout)
		}
	})
}

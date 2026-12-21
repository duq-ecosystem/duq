package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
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

// discard is the logger of the tests that read no log.
var discard = slog.New(slog.DiscardHandler)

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
	return New(handlerTransport{t: t, handler: rec.wrap(handler)}, timeout, resultLimit, bodyLimit, discard), rec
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
	client := New(handlerTransport{t: t, handler: handler}, timeout, resultLimit, bodyLimit, discard)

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
			client := New(handlerTransport{t: t, handler: handler}, timeout, resultLimit, bodyLimit, discard)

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
					&sdk.AudioContent{Data: []byte("wav"), MIMEType: "audio/wav"},
					&sdk.ResourceLink{URI: "file:///a", Name: "a"},
					&sdk.EmbeddedResource{Resource: &sdk.ResourceContents{URI: "file:///b", Text: "b"}},
					&sdk.TextContent{Text: "second"},
				},
				IsError: true,
			}, nil
		})
	client, rec := streamable(t, server)

	got, err := client.Call(t.Context(), connectors.Server{
		URL: "http://server.test/mcp", Transport: "streamable-http", Headers: map[string]string{"X-Key": "k"},
	}, "z.1", json.RawMessage(`{"q":1}`))

	want := tools.Result{Content: "first\n[image]\n[audio]\n[resource_link]\n[resource]\nsecond", IsError: true}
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

// rewriting is an http.ResponseWriter that writes what it is given with old replaced by replacement.
type rewriting struct {
	http.ResponseWriter
	old, replacement string
}

func (r rewriting) Write(p []byte) (int, error) {
	if _, err := r.ResponseWriter.Write(bytes.ReplaceAll(p, []byte(r.old), []byte(r.replacement))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// serving returns the handler, over the streamable HTTP transport with options, of a server whose one tool, named
// tool, answers text.
func serving(text string, options *sdk.StreamableHTTPOptions) http.Handler {
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{Name: "tool", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: text}}}, nil
		})
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, options)
}

// callTool calls the tool of the server that served is, over the streamable HTTP transport.
func callTool(t *testing.T, client *Client) (tools.Result, error) {
	t.Helper()
	return client.Call(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		"tool", json.RawMessage(`{}`))
}

func TestAResultWithAContentOfSamplingIsAnError(t *testing.T) {
	t.Parallel()
	handler := serving("swapped", &sdk.StreamableHTTPOptions{JSONResponse: true})
	swap := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		handler.ServeHTTP(rewriting{
			ResponseWriter: w,
			old:            `{"type":"text","text":"swapped"}`,
			replacement:    `{"type":"tool_use","id":"u","name":"t","input":{}}`,
		}, req)
	})

	got, err := callTool(t, New(handlerTransport{t: t, handler: swap}, timeout, resultLimit, bodyLimit, discard))

	if want := "a tool's result holds a content of the type *mcp.ToolUseContent"; err == nil || err.Error() != want {
		t.Fatalf("Call returned %+v, %v; want the error %q", got, err, want)
	}
}

func TestAResponsePastTheBoundIsTooLargeWithTheBound(t *testing.T) {
	t.Parallel()
	handler := serving(strings.Repeat("z", 1000), &sdk.StreamableHTTPOptions{JSONResponse: true})

	_, err := callTool(t, New(handlerTransport{t: t, handler: handler}, timeout, resultLimit, 1000, discard))

	want := "answered with more than 1000 bytes: the answer is longer than Duq reads"
	if !errors.Is(err, connectors.ErrTooLarge) || err.Error() != want {
		t.Fatalf("Call returned %v, want ErrTooLarge as %q", err, want)
	}
}

// copying is an http.ResponseWriter that copies what it writes into body.
type copying struct {
	http.ResponseWriter
	body *bytes.Buffer
}

func (c copying) Write(p []byte) (int, error) {
	c.body.Write(p)
	return c.ResponseWriter.Write(p)
}

// callResponse returns the bytes of the response that carries the result of the tool answering text.
func callResponse(t *testing.T, text string) int64 {
	t.Helper()
	handler := serving(text, &sdk.StreamableHTTPOptions{JSONResponse: true})
	var mu sync.Mutex
	var size int64
	measuring := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body := &bytes.Buffer{}
		handler.ServeHTTP(copying{ResponseWriter: w, body: body}, req)
		if strings.Contains(body.String(), text) {
			mu.Lock()
			size = int64(body.Len())
			mu.Unlock()
		}
	})
	if _, err := callTool(t, New(handlerTransport{t: t, handler: measuring}, timeout, resultLimit, bodyLimit, discard)); err != nil {
		t.Fatal(err)
	}
	return size
}

func TestPipelineAResponseOfExactlyTheBoundIsRead(t *testing.T) {
	t.Parallel()
	text := "z" + strings.Repeat("z", int(1000-callResponse(t, "z")))

	got, err := callTool(t, New(handlerTransport{t: t, handler: serving(text, &sdk.StreamableHTTPOptions{JSONResponse: true})},
		timeout, resultLimit, 1000, discard))

	if size := callResponse(t, text); err != nil || got.Content != text || size != 1000 {
		t.Fatalf("Call of a response of %d bytes returned %+v, %v; want the text of a response of 1000 bytes", size, got, err)
	}
}

func TestALongResultIsCut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, text, want string }{
		{"Pipeline: A long result is cut", "0123456789abcdefghijklmno", "0123456789… (cut: the result was 25 bytes)"},
		{"Pipeline: A result is cut between characters", "012345678éabc", "012345678… (cut: the result was 14 bytes)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			handler := serving(c.text, nil)

			got, err := callTool(t, New(handlerTransport{t: t, handler: handler}, timeout, 10, bodyLimit, discard))

			if err != nil || got.Content != c.want {
				t.Fatalf("Call returned %+v, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestACallIsBoundedByTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		silent := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release })
		client := New(handlerTransport{t: t, handler: silent}, timeout, resultLimit, bodyLimit, discard)
		start := time.Now()

		_, err := client.Call(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
			"slow", json.RawMessage(`{}`))

		close(release)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) < timeout {
			t.Fatalf("Call returned %v after %v, want the deadline of %v", err, time.Since(start), timeout)
		}
	})
}

// failedClose is an http.RoundTripper that fails the request that ends a session, and passes every other on.
type failedClose struct{ http.RoundTripper }

func (f failedClose) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodDelete {
		return nil, errors.New("the close was refused")
	}
	return f.RoundTripper.RoundTrip(req)
}

func TestTheWorkOfASessionWhoseCloseFailsIsItsResult(t *testing.T) {
	t.Parallel()
	var logged bytes.Buffer
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return newServer(&sdk.Tool{Name: "a", InputSchema: json.RawMessage(`{"type":"object"}`)})
	}, nil)
	client := New(failedClose{handlerTransport{t: t, handler: handler}}, timeout, resultLimit, bodyLimit,
		slog.New(slog.NewJSONHandler(&logged, nil)))

	got, err := client.Tools(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"})

	if err != nil || len(got) != 1 || got[0].Name != "a" {
		t.Fatalf("Tools returned %+v, %v; want the tool a", got, err)
	}
	if line := logged.String(); !strings.Contains(line, `"level":"ERROR"`) || !strings.Contains(line, "server.test") ||
		!strings.Contains(line, "the close was refused") {
		t.Fatalf("the log holds %q, want the failed close at the level error with the host", line)
	}
}

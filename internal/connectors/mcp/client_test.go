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
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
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

// newClient returns the client of New, failing the test when New refuses.
func newClient(t *testing.T, transport http.RoundTripper, result int, body int64, log *slog.Logger) *Client {
	t.Helper()
	c, err := New(transport, nil, Limits{Start: timeout, Timeout: timeout, Result: result, Body: body}, log)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

// either returns what a method of the client returned, its error and the cause of its failure as one error, for a
// test that wants neither or reads their text alone.
func either[T any](got T, failed connectors.Failure, err error) (T, error) {
	return got, errors.Join(err, failed.Cause)
}

// listOnce opens a session of the client with the server, reads the tools the server lists in it, and closes it.
func listOnce(ctx context.Context, c *Client, s connectors.Server) ([]connectors.Definition, connectors.Failure, error) {
	session, failed, err := c.Open(ctx, s)
	if failed.Occurred() || err != nil {
		return nil, failed, err
	}
	defer session.Close()
	return session.Tools(ctx)
}

// callOnce opens a session of the client with the server, calls the tool in it, and closes it.
func callOnce(ctx context.Context, c *Client, s connectors.Server, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	session, failed, err := c.Open(ctx, s)
	if failed.Occurred() || err != nil {
		return tools.Result{}, failed, err
	}
	defer session.Close()
	return session.Call(ctx, tool, arguments)
}

func TestNewRefusesAClientWithoutATransport(t *testing.T) {
	t.Parallel()
	if _, err := New(nil, nil, Limits{}, discard); err == nil {
		t.Error("New(nil, ...) = nil error; want the refusal of a client without a transport")
	}
}

// streamable returns the client of a server served over the streamable HTTP transport, and the recorder of its
// requests.
func streamable(t *testing.T, server *sdk.Server) (*Client, *recorder) {
	t.Helper()
	rec := &recorder{}
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	return newClient(t, handlerTransport{t: t, handler: rec.wrap(handler)}, resultLimit, bodyLimit, discard), rec
}

// Pipeline: The client of the servers names what a server answered.
func TestToolsReadsEveryPageWithTheHeaders(t *testing.T) {
	t.Parallel()
	client, rec := streamable(t, newServer(
		&sdk.Tool{Name: "a.b", Description: "Does a", InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`)},
		&sdk.Tool{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)},
	))

	got, err := either(listOnce(t.Context(), client, connectors.Server{
		URL: "http://server.test/mcp", Transport: "streamable-http", Headers: map[string]string{"X-Key": "k"},
	}))

	want := []connectors.Definition{
		{Name: "a.b", Description: "Does a", InputSchema: json.RawMessage(`{"properties":{"q":{"type":"string"}},"type":"object"}`)},
		{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Tools() = %+v, %v; want %+v, nil", got, err, want)
	}
	for _, h := range rec.all() {
		if h.Get("X-Key") != "k" {
			t.Errorf("Tools() sent a request with the headers %v; want X-Key: k", h)
		}
	}
}

func TestToolsSpeaksTheSSETransport(t *testing.T) {
	t.Parallel()
	server := newServer(&sdk.Tool{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)})
	handler := sdk.NewSSEHandler(func(*http.Request) *sdk.Server { return server }, nil)
	client := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)

	got, err := either(listOnce(t.Context(), client, connectors.Server{URL: "http://server.test/sse", Transport: "sse"}))

	want := []connectors.Definition{{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Tools() over SSE = %+v, %v; want %+v, nil", got, err, want)
	}
}

func TestPipelineAnSSEServerThatNamesAnEndpointAtAnotherOriginIsNotFollowed(t *testing.T) {
	t.Parallel()
	asked := &recorder{}
	mux := http.NewServeMux()
	mux.HandleFunc("srv.test/sse", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if _, err := w.Write([]byte("event: endpoint\ndata: https://other.test/messages\n\n")); err != nil {
			t.Error(err)
		}
		<-req.Context().Done()
	})
	mux.Handle("other.test/", asked.wrap(http.NotFoundHandler()))
	client := newClient(t, handlerTransport{t: t, handler: mux}, resultLimit, bodyLimit, discard)

	_, err := either(listOnce(t.Context(), client, connectors.Server{URL: "https://srv.test/sse", Transport: "sse", Headers: map[string]string{"X-Key": "k"}}))

	if err == nil || !strings.Contains(err.Error(), "the server sent Duq to another address: other.test") {
		t.Errorf("Tools() over SSE = %v; want the error %q", err, "the server sent Duq to another address: other.test")
	}
	if len(asked.all()) != 0 {
		t.Errorf("other.test was sent %d requests; want none", len(asked.all()))
	}
}

func TestPipelineAnSSEServerThatNamesAnEndpointOfItsOwnOriginIsSentTheKey(t *testing.T) {
	t.Parallel()
	server := newServer(&sdk.Tool{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)})
	handler := sdk.NewSSEHandler(func(*http.Request) *sdk.Server { return server }, nil)
	messages := &recorder{}
	mux := http.NewServeMux()
	mux.HandleFunc("srv.test/sse", func(w http.ResponseWriter, req *http.Request) {
		req.URL.Path = "/messages"
		handler.ServeHTTP(w, req)
	})
	mux.Handle("srv.test/messages", messages.wrap(handler))
	client := newClient(t, handlerTransport{t: t, handler: mux}, resultLimit, bodyLimit, discard)

	got, err := either(listOnce(t.Context(), client, connectors.Server{URL: "https://srv.test/sse", Transport: "sse", Headers: map[string]string{"X-Key": "k"}}))

	want := []connectors.Definition{{Name: "c", Description: "Does c", InputSchema: json.RawMessage(`{"type":"object"}`)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Tools() over SSE = %+v, %v; want %+v, nil", got, err, want)
	}
	if len(messages.all()) == 0 {
		t.Errorf("srv.test/messages was sent no request; want the session's messages")
	}
	for _, h := range messages.all() {
		if h.Get("X-Key") != "k" {
			t.Errorf("srv.test/messages was sent a request with the headers %v; want X-Key: k", h)
		}
	}
}

// Pipeline: A refusal the fetch returns is the cause of the sign-in's failure.
// Pipeline: A sign-in over SSE is refused before any request.
func TestTheClientKeepsTheContractOfTheServers(t *testing.T) {
	t.Parallel()
	connectorstest.ServersContract(t, func(t *testing.T, s connectorstest.Server) (connectors.Servers, connectors.Server) {
		t.Helper()
		listed := make([]*sdk.Tool, 0, len(s.Tools))
		for _, d := range s.Tools {
			listed = append(listed, &sdk.Tool{Name: d.Name, Description: d.Description, InputSchema: d.InputSchema})
		}
		at := connectors.Server{URL: "https://server.test/mcp", Transport: connectors.StreamableHTTP}
		var handler http.Handler
		switch {
		case s.Failure.Refused:
			handler = protected(t, &authorization{}, true, listed...)
		case s.Failure.Cause != nil:
			handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "boom", http.StatusInternalServerError) })
		default:
			server := sdk.NewServer(&sdk.Implementation{Name: s.Name, Title: s.Title, Version: "1.0.0"}, nil)
			for _, tool := range listed {
				server.AddTool(tool, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
					return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: s.Result.Content}}, IsError: s.Result.IsError}, nil
				})
			}
			handler = sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
		}
		return newClient(t, downTransport{handlerTransport{t: t, handler: handler}}, resultLimit, bodyLimit, discard), at
	})
}

// Pipeline: A call reaches a server through the SDK's session.
// Pipeline: Every kind of content is its line.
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
					&sdk.ResourceLink{URI: "file:///a", Name: "a.txt", Description: "left out"},
					&sdk.EmbeddedResource{Resource: &sdk.ResourceContents{URI: "file:///b", Text: "b"}},
					&sdk.EmbeddedResource{Resource: &sdk.ResourceContents{URI: "file:///c", MIMEType: "image/png", Blob: []byte("png")}},
					&sdk.TextContent{Text: "second"},
				},
				IsError: true,
			}, nil
		})
	client, rec := streamable(t, server)

	got, err := either(callOnce(t.Context(), client, connectors.Server{
		URL: "http://server.test/mcp", Transport: "streamable-http", Headers: map[string]string{"X-Key": "k"},
	}, "z.1", json.RawMessage(`{"q":1}`)))

	want := tools.Result{
		Content: "first\n[image: image/png, 3 bytes]\n[audio]\n[resource_link] file:///a a.txt\nb\n[resource] file:///c\nsecond",
		IsError: true,
		Blobs:   []tools.Blob{{MimeType: "image/png", Data: []byte("png")}},
	}
	if err != nil || !got.Equal(want) {
		t.Errorf("Call(%q) = %+v, %v; want %+v, nil", "z.1", got, err, want)
	}
	if string(arguments) != `{"q":1}` {
		t.Errorf("Call(%q) gave the server the arguments %s; want %s", "z.1", arguments, `{"q":1}`)
	}
	if h := rec.all(); len(h) == 0 || h[len(h)-1].Get("X-Key") != "k" {
		t.Errorf("Call(%q) sent requests with the headers %v; want X-Key: k on the last", "z.1", h)
	}
}

// Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs
func TestMCPClientDecodesImageContentIntoResultBlobsWithinBodyLimit(t *testing.T) {
	t.Parallel()
	t.Run("decodes_image_content", func(t *testing.T) {
		t.Parallel()
		img := []byte{0xff, 0xd8, 0xff, 0xd9}
		handler := answering(&sdk.CallToolResult{
			Content: []sdk.Content{
				&sdk.TextContent{Text: "snapshot"},
				&sdk.ImageContent{Data: img, MIMEType: "image/jpeg"},
			},
		}, nil)
		c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)

		got, err := callTool(t, c)
		want := tools.Result{
			Content: "snapshot\n[image: image/jpeg, 4 bytes]",
			Blobs:   []tools.Blob{{MimeType: "image/jpeg", Data: img}},
		}
		if err != nil || !got.Equal(want) {
			t.Errorf("Call() = %+v, %v; want %+v, nil", got, err, want)
		}
	})

	t.Run("enforces_body_limit_over_sse", func(t *testing.T) {
		t.Parallel()
		server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
		server.AddTool(&sdk.Tool{Name: "snap", InputSchema: json.RawMessage(`{"type":"object"}`)},
			func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
				return &sdk.CallToolResult{
					Content: []sdk.Content{
						&sdk.ImageContent{Data: bytes.Repeat([]byte{0xab}, 32), MIMEType: "image/png"},
					},
				}, nil
			})
		handler := sdk.NewSSEHandler(func(*http.Request) *sdk.Server { return server }, nil)
		c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, 16, discard)

		_, failed, err := callOnce(t.Context(), c, connectors.Server{URL: "http://server.test/sse", Transport: connectors.SSE}, "snap", json.RawMessage(`{}`))
		if err != nil || failed.Refused || !errors.Is(failed.Cause, connectors.TooLargeError{Limit: 16}) {
			t.Errorf("Call() = %+v, %v; want non-Refused failure with TooLargeError{Limit: 16}", failed, err)
		}
	})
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
	return answering(&sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: text}}}, options)
}

// answering returns the handler, over the streamable HTTP transport with options, of a server whose one tool, named
// tool, answers result.
func answering(result *sdk.CallToolResult, options *sdk.StreamableHTTPOptions) http.Handler {
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{Name: "tool", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) { return result, nil })
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, options)
}

// callTool calls the tool of the server that served is, over the streamable HTTP transport.
func callTool(t *testing.T, client *Client) (tools.Result, error) {
	t.Helper()
	return either(callOnce(t.Context(), client, connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		"tool", json.RawMessage(`{}`)))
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

	got, err := callTool(t, newClient(t, handlerTransport{t: t, handler: swap}, resultLimit, bodyLimit, discard))

	if want := "a tool's result holds a content of the type *mcp.ToolUseContent"; err == nil || err.Error() != want {
		t.Errorf("Call(%q) = %+v, %v; want the error %q", "tool", got, err, want)
	}
}

// Pipeline: Structured content alone is its JSON.
// Pipeline: A result that holds nothing is the empty text.
// Pipeline: Structured content beside content is not read.
func TestTheModelReadsAResultWithStructuredContent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		result sdk.CallToolResult
		want   string
	}{
		{
			name:   "pipeline_structured_content_alone_is_its_json",
			result: sdk.CallToolResult{StructuredContent: json.RawMessage(`{"t": "<a>", "n": 1.50}`)},
			want:   `{"n":1.50,"t":"<a>"}`,
		},
		{name: "pipeline_a_result_that_holds_nothing_is_the_empty_text"},
		{
			name: "pipeline_structured_content_beside_content_is_not_read",
			result: sdk.CallToolResult{
				Content:           []sdk.Content{&sdk.TextContent{Text: "one"}},
				StructuredContent: json.RawMessage(`{"a": 1}`),
			},
			want: "one",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			handler := answering(&c.result, nil)

			got, err := callTool(t, newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard))

			if err != nil || got.Content != c.want {
				t.Errorf("Call(%q) = %+v, %v; want the content %q, nil", "tool", got, err, c.want)
			}
		})
	}
}

func TestPipelineAnEmbeddedResourceWithoutAResourceIsTheServersFailure(t *testing.T) {
	t.Parallel()
	handler := answering(&sdk.CallToolResult{Content: []sdk.Content{&sdk.EmbeddedResource{}}}, nil)
	c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)

	got, failed, err := callOnce(t.Context(), c, connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"}, "tool", json.RawMessage(`{}`))

	want := "a tool's result holds a resource without its contents"
	if err != nil || failed.Refused || failed.Cause == nil || failed.Cause.Error() != want {
		t.Errorf("Call(%q) = %+v, %+v, %v; want a failure that is no refusal with the cause %q, nil", "tool", got, failed, err, want)
	}
}

// Pipeline: A response past the bound is too large with the bound.
func TestAResponsePastTheBoundIsTooLargeWithTheBound(t *testing.T) {
	t.Parallel()
	handler := serving(strings.Repeat("z", 1000), &sdk.StreamableHTTPOptions{JSONResponse: true})

	c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, 1000, discard)

	_, failed, err := callOnce(t.Context(), c, connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"}, "tool", json.RawMessage(`{}`))

	want := "the answer is longer than the 1000 bytes Duq reads"
	if err != nil || failed.Refused || !errors.Is(failed.Cause, connectors.TooLargeError{Limit: 1000}) || failed.Cause.Error() != want {
		t.Errorf("Call() = %+v, %v; want a failure that is no refusal whose cause is %q, nil", failed, err, want)
	}
}

func TestPipelineAnAnswerThatIsNotOneOfMCPIsTheServersFailure(t *testing.T) {
	t.Parallel()
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if _, err := w.Write([]byte("<html><body>Example Domain</body></html>")); err != nil {
			t.Log(err) // the client may close an answer it cannot read.
		}
	})
	c := newClient(t, handlerTransport{t: t, handler: page}, resultLimit, bodyLimit, discard)

	_, failed, err := listOnce(t.Context(), c, connectors.Server{URL: "https://server.test/", Transport: "streamable-http"})

	if err != nil || failed.Refused || failed.Cause == nil {
		t.Errorf("Tools() of a page of HTML = %+v, %v; want a failure that is no refusal with its cause, nil", failed, err)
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
	if _, err := callTool(t, newClient(t, handlerTransport{t: t, handler: measuring}, resultLimit, bodyLimit, discard)); err != nil {
		t.Fatalf("Call(%q) = %v; want nil", "tool", err)
	}
	return size
}

func TestPipelineAResponseOfExactlyTheBoundIsRead(t *testing.T) {
	t.Parallel()
	text := "z" + strings.Repeat("z", int(1000-callResponse(t, "z")))

	got, err := callTool(t, newClient(t, handlerTransport{t: t, handler: serving(text, &sdk.StreamableHTTPOptions{JSONResponse: true})},
		resultLimit, 1000, discard))

	if size := callResponse(t, text); err != nil || got.Content != text || size != 1000 {
		t.Errorf("Call(%q) of a response of %d bytes = %+v, %v; want the content %q of a response of 1000 bytes, nil", "tool", size, got, err, text)
	}

	unboundedGot, unboundedErr := callTool(t, newClient(t, handlerTransport{t: t, handler: serving(text, &sdk.StreamableHTTPOptions{JSONResponse: true})},
		resultLimit, 0, discard))
	if unboundedErr != nil || unboundedGot.Content != text {
		t.Errorf("Call(%q) with zero body limit = %+v, %v; want %q, nil", "tool", unboundedGot, unboundedErr, text)
	}
}

// Pipeline: A long result is cut.
// Pipeline: A result is cut between characters.
// Pipeline: A long result of structured content is cut.
func TestALongResultIsCut(t *testing.T) {
	t.Parallel()
	text := func(text string) sdk.CallToolResult {
		return sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: text}}}
	}
	for _, c := range []struct {
		name   string
		result sdk.CallToolResult
		want   string
	}{
		{name: "pipeline_a_long_result_is_cut", result: text("0123456789abcdefghijklmno"), want: "0123456789… (cut: the result was 25 bytes)"},
		{name: "pipeline_a_result_is_cut_between_characters", result: text("012345678éabc"), want: "012345678… (cut: the result was 14 bytes)"},
		{
			name:   "pipeline_a_long_result_of_structured_content_is_cut",
			result: sdk.CallToolResult{StructuredContent: json.RawMessage(`{"a": "0123456789"}`)},
			want:   `{"a":"0123… (cut: the result was 18 bytes)`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			handler := answering(&c.result, nil)

			got, err := callTool(t, newClient(t, handlerTransport{t: t, handler: handler}, 10, bodyLimit, discard))

			if err != nil || got.Content != c.want {
				t.Errorf("Call(%q) = %+v, %v; want the content %q, nil", "tool", got, err, c.want)
			}
		})
	}
}

// Pipeline: A call is bounded by the timeout.
func TestACallIsBoundedByTheTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		silent := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release })
		client := newClient(t, handlerTransport{t: t, handler: silent}, resultLimit, bodyLimit, discard)
		start := time.Now()

		_, err := either(callOnce(t.Context(), client, connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
			"slow", json.RawMessage(`{}`)))

		close(release)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) < timeout {
			t.Errorf("Call(%q) = %v after %v; want %v after %v", "slow", err, time.Since(start), context.DeadlineExceeded, timeout)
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
	client := newClient(t, failedClose{handlerTransport{t: t, handler: handler}}, resultLimit, bodyLimit,
		slog.New(slog.NewJSONHandler(&logged, nil)))

	got, err := either(listOnce(t.Context(), client, connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"}))

	if want := []connectors.Definition{{Name: "a", InputSchema: json.RawMessage(`{"type":"object"}`)}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Tools() = %+v, %v; want %+v, nil", got, err, want)
	}
	if line := logged.String(); !strings.Contains(line, `"level":"ERROR"`) || !strings.Contains(line, "server.test") ||
		!strings.Contains(line, "the close was refused") {
		t.Errorf("Tools() logged %q; want the failed close at the level error with the host", line)
	}
}

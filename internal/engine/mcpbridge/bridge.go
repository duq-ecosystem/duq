// Package mcpbridge exposes a step's tools.Provider over an authenticated MCP streamable HTTP server for subscription
// runtime CLIs.
package mcpbridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// ServerName is the MCP server name registered with CLI runtimes.
const ServerName = "duq"

var errNoActiveStep = errors.New("no active step")

// Listen serves handler and returns its MCP endpoint URL and its close, which returns what ended it other than the
// close.
type Listen func(ctx context.Context, handler http.Handler) (url string, closeServer func() error, err error)

// ImageSteerer delivers raster image blobs of a tool's result to the runtime out-of-band (such as an ACP steered
// prompt) before the MCP tool call returns, reporting whether the runtime took them in place of MCP ImageContent.
type ImageSteerer func(ctx context.Context, tool string, blobs []tools.Blob) bool

type steeredProvider struct {
	tools.Provider
	steer ImageSteerer
}

// WithImageSteerer wraps provider so Offer delivers raster image blobs of tool results through steer before returning
// the MCP tool response; when steer returns true, CallToolResult carries the textual journal note in place of
// mcp.ImageContent blocks that the runtime would offload to disk.
func WithImageSteerer(provider tools.Provider, steer ImageSteerer) tools.Provider {
	if provider == nil || steer == nil {
		return provider
	}
	return steeredProvider{Provider: provider, steer: steer}
}

// step is one step: its provider, what stops it, optional out-of-band image steering, the tool-part slots reserved in
// arrival order, the parts of its results that are longer than the runtime gives the model whole, and the errors the
// provider returned for its calls.
type step struct {
	provider tools.Provider
	stop     func()
	steer    ImageSteerer
	spanCtx  trace.SpanContext
	calls    [][]dialog.Part
	longMu   sync.Mutex
	long     [][]string
	failed   error
}

// Bridge serves the tools of a step over MCP, runs the calls a runtime makes concurrently through the provider, and
// records every tool call and response in arrival order.
type Bridge struct {
	// authorization is the value of the Authorization header a runtime presents: the bearer token.
	authorization string
	log           *slog.Logger
	server        *mcp.Server
	// handler is the bearer-checked MCP HTTP handler.
	handler http.Handler
	listen  Listen
	// resultBytes is the most bytes of a tool's result the runtime gives the model whole.
	resultBytes int

	mu         sync.Mutex
	registered []string
	step       *step
	url        string
	close      func() error
}

// New creates a bridge served by listen, protected by a fresh random bearer token of rand.Text, that logs to log the
// error of a tool whose step ended before it. A result of more than resultBytes, the most the runtime gives the model
// whole, is given in parts, which the model reads with the bridge's own tool.
func New(log *slog.Logger, listen Listen, resultBytes int) *Bridge {
	b := &Bridge{
		authorization: "Bearer " + rand.Text(),
		log:           log,
		listen:        listen,
		resultBytes:   resultBytes,
		server: mcp.NewServer(&mcp.Implementation{Name: ServerName, Version: version.Version()}, &mcp.ServerOptions{
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{ListChanged: true}},
		}),
	}
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return b.server },
		&mcp.StreamableHTTPOptions{JSONResponse: true})
	want := []byte(b.authorization)
	b.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		streamable.ServeHTTP(w, r)
	})
	return b
}

// Loopback returns the Listen that serves handler on a listener of the loopback address, opened by listen.
func Loopback(listen func(ctx context.Context, addr string) (net.Listener, error)) Listen {
	return func(ctx context.Context, handler http.Handler) (string, func() error, error) {
		ln, err := listen(ctx, "127.0.0.1:0")
		if err != nil {
			return "", nil, err
		}
		srv := &http.Server{Handler: handler} //nolint:gosec // G112: the listener is bound to loopback only.
		served := make(chan error, 1)
		go func() { served <- srv.Serve(ln) }()
		return "http://" + ln.Addr().String() + "/mcp", func() error { // NOSONAR: loopback, no TLS inside the container
			err := srv.Close()
			if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
				err = errors.Join(err, serveErr)
			}
			return err
		}, nil
	}
}

// Offer is where a runtime reaches the tools of a step.
type Offer struct {
	URL string
	// Authorization is the whole value of the Authorization header the runtime presents.
	Authorization string
	Tools         []tools.Tool
}

// Offer begins a step whose tools are the provider's and the bridge's own and returns where the runtime reaches them; the zero Offer when
// provider is nil or lists none. An error the provider returns for a call, a failure of the core, is the failure of
// the step, which Taken returns, and stop is called at once, which ends the step. The listener starts with the first
// offer of tools and serves every later one, so that a kept runtime is not started again between steps.
func (b *Bridge) Offer(ctx context.Context, provider tools.Provider, stop func()) (Offer, error) {
	var steer ImageSteerer
	if sp, ok := provider.(steeredProvider); ok {
		provider, steer = sp.Provider, sp.steer
	}
	var listed []tools.Tool
	if provider != nil {
		var err error
		if listed, err = provider.List(ctx); err != nil {
			return Offer{}, err
		}
	}
	if len(listed) > 0 {
		listed = slices.Clone(listed)
		if slices.ContainsFunc(listed, func(t tools.Tool) bool { return !t.Bounded }) {
			listed = append(listed, parting())
		}
	}
	names := make([]string, len(listed))
	for i, t := range listed {
		names[i] = t.Name
	}
	b.mu.Lock()
	removed := b.registered
	b.registered = names
	b.step = &step{provider: provider, stop: stop, steer: steer, spanCtx: trace.SpanContextFromContext(ctx)}
	b.mu.Unlock()
	b.server.RemoveTools(removed...)
	for _, t := range listed {
		b.server.AddTool(&mcp.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema()}, b.call(t.Name))
	}
	if len(listed) == 0 {
		return Offer{}, nil
	}
	url, err := b.served(ctx)
	if err != nil {
		return Offer{}, err
	}
	return Offer{URL: url, Authorization: b.authorization, Tools: listed}, nil
}

// served returns the MCP endpoint URL, starting the listener when it has not started.
func (b *Bridge) served(ctx context.Context) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.url != "" {
		return b.url, nil
	}
	url, closeServer, err := b.listen(ctx, b.handler)
	if err != nil {
		return "", err
	}
	b.url, b.close = url, closeServer
	return url, nil
}

// Taken ends the step: it returns the tool parts the step's calls recorded in arrival order and the failure of the
// step, the errors the provider returned for its calls, and refuses every later call until the next offer.
func (b *Bridge) Taken() ([]dialog.Part, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.step
	b.step = nil
	if st == nil {
		return nil, nil
	}
	var parts []dialog.Part
	for _, call := range st.calls {
		parts = append(parts, call...)
	}
	return parts, st.failed
}

// Close ends the step and stops the listener, if it has started, returning what ended it other than Close.
func (b *Bridge) Close() error {
	b.mu.Lock()
	b.step = nil
	closeServer := b.close
	b.url, b.close = "", nil
	b.mu.Unlock()
	if closeServer == nil {
		return nil
	}
	return closeServer()
}

// call returns the handler of the tool name: it reserves a slot in arrival order, runs the tool concurrently through
// the provider of the step without holding the bridge lock, and records the call and its response in its slot. What is
// recorded is what the runtime is given: a part of a result that is given in parts. An error of the provider fails the
// step and is the error of the call; when the step has ended before it, nothing is left to fail, and the error is
// logged.
func (b *Bridge) call(name string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		b.mu.Lock()
		st := b.step
		if st == nil {
			b.mu.Unlock()
			return nil, errNoActiveStep
		}
		slot := len(st.calls)
		st.calls = append(st.calls, nil)
		b.mu.Unlock()
		callCtx := contextWithTrace(ctx, reqMeta(req), st.spanCtx)
		args := tools.Arguments(string(req.Params.Arguments))
		res, err := st.call(tools.WithCallIndex(callCtx, slot), name, args, b.resultBytes)
		var journaled string
		var content []mcp.Content
		if err == nil {
			journaled = res.JournalContent()
			content = encodeResult(callCtx, st.steer, name, res, journaled)
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		switch {
		case err != nil && b.step != st:
			b.log.ErrorContext(callCtx, "tool of an ended step", "tool", name, "error", err)
			return nil, err
		case err != nil:
			st.failed = errors.Join(st.failed, err)
			st.stop()
			return nil, err
		}
		if b.step == st {
			// The runtime numbers its requests anew in every session, so a call is named by an identifier of its own.
			st.calls[slot] = dialog.ToolCalled(rand.Text(), name, args, journaled, res.IsError)
		}
		return &mcp.CallToolResult{Content: content, IsError: res.IsError}, nil
	}
}

func reqMeta(req *mcp.CallToolRequest) map[string]any {
	if req == nil || req.Params == nil {
		return nil
	}
	return req.Params.GetMeta()
}

func contextWithTrace(ctx context.Context, meta map[string]any, stepSpan trace.SpanContext) context.Context {
	if tp, ok := meta["traceparent"].(string); ok && tp != "" {
		extracted := propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": tp})
		if trace.SpanContextFromContext(extracted).IsValid() {
			return extracted
		}
	}
	if stepSpan.IsValid() {
		return trace.ContextWithSpanContext(ctx, stepSpan)
	}
	return ctx
}

func encodeResult(ctx context.Context, steer ImageSteerer, name string, res tools.Result, journaled string) []mcp.Content {
	if steer != nil {
		if images := imageBlobs(res.Blobs); len(images) > 0 && steer(ctx, name, images) {
			return []mcp.Content{&mcp.TextContent{Text: journaled}}
		}
	}
	return mcpContent(res)
}

func imageBlobs(blobs []tools.Blob) []tools.Blob {
	var out []tools.Blob
	for _, b := range blobs {
		if mime, ok := b.ImageMime(); ok && len(b.Data) > 0 {
			out = append(out, tools.Blob{Name: b.Name, MimeType: mime, Data: b.Data})
		}
	}
	return out
}

// mcpContent encodes res for the runtime's MCP tool response, omitting an empty text block when raster blobs are present.
func mcpContent(res tools.Result) []mcp.Content {
	out := make([]mcp.Content, 0, 1+len(res.Blobs))
	if res.Content != "" {
		out = append(out, &mcp.TextContent{Text: res.Content})
	}
	for _, blob := range res.Blobs {
		if mime, ok := blob.ImageMime(); ok && len(blob.Data) > 0 {
			out = append(out, &mcp.ImageContent{MIMEType: mime, Data: blob.Data})
		}
	}
	if len(out) == 0 {
		out = append(out, &mcp.TextContent{Text: res.Content})
	}
	return out
}

// call runs the tool name, the bridge's own or the provider's, and returns its result as the runtime is given it.
func (st *step) call(ctx context.Context, name string, args json.RawMessage, limit int) (tools.Result, error) {
	if name == partTool {
		return st.again(args), nil
	}
	res, err := st.provider.Call(ctx, name, args)
	if err != nil {
		return tools.Result{}, err
	}
	return st.given(res, limit), nil
}

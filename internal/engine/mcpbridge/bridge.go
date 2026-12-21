// Package mcpbridge exposes a step's tools.Provider over an authenticated MCP streamable HTTP server for subscription
// runtime CLIs.
package mcpbridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// ServerName is the MCP server name registered with CLI runtimes.
const ServerName = "duq"

// ToolPrefix is the prefix a runtime gives the name of each of Duq's tools: mcp__<server>__<tool>.
const ToolPrefix = "mcp__" + ServerName + "__"

const tokenBytes = 32

var errNoActiveStep = errors.New("no active step")

// listen serves handler and returns its MCP endpoint URL and its close, which returns what ended it other than the
// close.
type listen func(ctx context.Context, handler http.Handler) (url string, closeServer func() error, err error)

// step is one step: its provider, the tool parts its calls recorded, and the first error its provider returned.
type step struct {
	provider tools.Provider
	parts    []dialog.Part
	failure  error
}

// Bridge serves the tools of a step over MCP and records every tool call and response in order.
type Bridge struct {
	// authorization is the value of the Authorization header a runtime presents: the bearer token.
	authorization string
	log           *slog.Logger
	server        *mcp.Server
	// handler is the bearer-checked MCP HTTP handler.
	handler http.Handler
	listen  listen

	mu         sync.Mutex
	registered []string
	step       *step
	url        string
	close      func() error
}

// New creates a bridge on a loopback listener, protected by a fresh random 32-byte bearer token, that logs to log the
// error of a tool whose step ended before it.
func New(log *slog.Logger) *Bridge {
	return newBridge(log, loopback)
}

func newBridge(log *slog.Logger, listen listen) *Bridge {
	raw := make([]byte, tokenBytes)
	_, _ = rand.Read(raw) // It never returns an error.
	b := &Bridge{
		authorization: "Bearer " + hex.EncodeToString(raw),
		log:           log,
		listen:        listen,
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

// loopback serves handler on a listener of the loopback address.
func loopback(ctx context.Context, handler http.Handler) (string, func() error, error) {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{Handler: handler} //nolint:gosec // G112: the listener is bound to loopback only.
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	return "http://" + ln.Addr().String() + "/mcp", func() error {
		err := srv.Close()
		if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		return err
	}, nil
}

// Offer is where a runtime reaches the tools of a step.
type Offer struct {
	URL string
	// Authorization is the whole value of the Authorization header the runtime presents.
	Authorization string
	Tools         []tools.Tool
}

// Offer begins a step whose tools are the provider's and returns where the runtime reaches them; the zero Offer when
// provider is nil or lists none. The listener starts with the first offer of tools and serves every later one, so
// that a kept runtime is not started again between steps.
func (b *Bridge) Offer(ctx context.Context, provider tools.Provider) (Offer, error) {
	var listed []tools.Tool
	if provider != nil {
		var err error
		if listed, err = provider.List(ctx); err != nil {
			return Offer{}, err
		}
	}
	offered := make([]*mcp.Tool, len(listed))
	names := make([]string, len(listed))
	for i, t := range listed {
		schema, err := objectSchema(t)
		if err != nil {
			return Offer{}, err
		}
		offered[i] = &mcp.Tool{Name: t.Name, Description: t.Description, InputSchema: schema}
		names[i] = t.Name
	}
	b.mu.Lock()
	removed := b.registered
	b.registered = names
	b.step = &step{provider: provider}
	b.mu.Unlock()
	b.server.RemoveTools(removed...)
	for _, t := range offered {
		b.server.AddTool(t, b.call(t.Name))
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

// Taken ends the step: it returns the tool parts the step's calls recorded and the first error its provider returned,
// a failure of the core, which fails the step, and refuses every later call until the next offer.
func (b *Bridge) Taken() ([]dialog.Part, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.step
	b.step = nil
	if st == nil {
		return nil, nil
	}
	return st.parts, st.failure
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

// call returns the handler of the tool name: it runs the tool through the provider of the step and records the call
// and its response.
func (b *Bridge) call(name string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		b.mu.Lock()
		st := b.step
		b.mu.Unlock()
		if st == nil {
			return nil, errNoActiveStep
		}
		args := tools.Arguments(string(req.Params.Arguments))
		var id string
		if req.ID.IsValid() {
			id = fmt.Sprint(req.ID.Raw())
		}
		res, err := st.provider.Call(ctx, name, args)
		resp := dialog.Part{Type: dialog.ToolResponse, ID: id, Name: name, Content: res.Content, IsError: res.IsError}
		b.mu.Lock()
		if err != nil {
			resp.Content, resp.IsError = err.Error(), true
			if st.failure == nil {
				st.failure = err
			}
		}
		st.parts = append(st.parts, dialog.Part{Type: dialog.ToolCall, ID: id, Name: name, Arguments: args}, resp)
		late := b.step != st
		b.mu.Unlock()
		if err != nil && late {
			b.log.Error("tool of an ended step", "tool", name, "error", err)
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: resp.Content}}, IsError: resp.IsError}, nil
	}
}

// objectSchema returns the input schema of the tool, which a runtime is given only when it is of type object.
func objectSchema(t tools.Tool) (json.RawMessage, error) {
	raw := t.Schema()
	var schema struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, fmt.Errorf("tool %q has an invalid input schema: %w", t.Name, err)
	}
	if schema.Type != "object" {
		return nil, fmt.Errorf("the input schema of tool %q is not of type object", t.Name)
	}
	return raw, nil
}

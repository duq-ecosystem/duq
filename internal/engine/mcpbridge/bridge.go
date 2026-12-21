// Package mcpbridge exposes a step's tools.Provider over an authenticated MCP streamable HTTP server for subscription
// runtime CLIs.
package mcpbridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// ServerName is the MCP server name registered with CLI runtimes.
const ServerName = "duq"

// ToolPrefix is the prefix a runtime gives the name of each of Duq's tools: mcp__<server>__<tool>.
const ToolPrefix = "mcp__" + ServerName + "__"

const (
	tokenBytes      = 32
	emptyObjectArgs = `{}`
)

var errNoActiveStep = errors.New("no active step")

type stepState struct {
	provider tools.Provider
	parts    []dialog.Part
}

// Bridge serves the active step's tools over MCP and records every tool call and response in order.
type Bridge struct {
	// authorization is the value of the Authorization header a runtime presents: the bearer token.
	authorization string
	mcpServer     *mcp.Server
	mcpHandler    *mcp.StreamableHTTPHandler

	mu         sync.Mutex
	registered []string
	step       *stepState
	// err is the first error the provider returned since the last setStep.
	err        error
	httpServer *http.Server
	url        string
	// served receives the error the HTTP server's Serve returned.
	served chan error
}

// New creates a bridge protected by a fresh random 32-byte bearer token.
func New() *Bridge {
	raw := make([]byte, tokenBytes)
	_, _ = rand.Read(raw) // It never returns an error.
	b := &Bridge{
		authorization: "Bearer " + hex.EncodeToString(raw),
		mcpServer: mcp.NewServer(
			&mcp.Implementation{Name: ServerName, Version: "1.0.0"},
			&mcp.ServerOptions{
				Capabilities: &mcp.ServerCapabilities{
					Tools: &mcp.ToolCapabilities{ListChanged: true},
				},
			},
		),
	}
	b.mcpHandler = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return b.mcpServer
	}, &mcp.StreamableHTTPOptions{JSONResponse: true})
	return b
}

// handler returns the bearer-checked MCP HTTP handler.
func (b *Bridge) handler() http.Handler {
	want := []byte(b.authorization)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		b.mcpHandler.ServeHTTP(w, r)
	})
}

// Offer is where a runtime reaches the tools of a step.
type Offer struct {
	URL string
	// Authorization is the whole value of the Authorization header the runtime presents.
	Authorization string
	Tools         []tools.Tool
}

// Offer makes the provider's tools the tools of the step and returns where the runtime reaches them; the zero Offer
// when provider is nil or lists none.
func (b *Bridge) Offer(ctx context.Context, provider tools.Provider) (Offer, error) {
	listed, err := b.setStep(ctx, provider)
	if err != nil || len(listed) == 0 {
		return Offer{}, err
	}
	url, err := b.listen(ctx)
	if err != nil {
		return Offer{}, err
	}
	return Offer{URL: url, Authorization: b.authorization, Tools: listed}, nil
}

// setStep syncs the MCP server's registered tools with p.List and resets the recorded trace for a new step.
func (b *Bridge) setStep(ctx context.Context, p tools.Provider) ([]tools.Tool, error) {
	var listed []tools.Tool
	if p != nil {
		var err error
		listed, err = p.List(ctx)
		if err != nil {
			return nil, err
		}
	}
	schemas := make([]json.RawMessage, len(listed))
	for i, tl := range listed {
		schema, err := normalizeSchema(tl)
		if err != nil {
			return nil, err
		}
		schemas[i] = schema
	}
	b.mu.Lock()
	prev := b.registered
	next := make([]string, 0, len(listed))
	for _, tl := range listed {
		next = append(next, tl.Name)
	}
	b.registered = next
	b.step = &stepState{provider: p}
	b.err = nil
	b.mu.Unlock()

	if len(prev) > 0 {
		b.mcpServer.RemoveTools(prev...)
	}
	for i, tl := range listed {
		b.mcpServer.AddTool(&mcp.Tool{
			Name:        tl.Name,
			Description: tl.Description,
			InputSchema: schemas[i],
		}, b.toolHandler(tl.Name))
	}
	return listed, nil
}

// Err returns the first error the step's provider returned from Call since the last setStep: a failure of the core,
// which fails the step.
func (b *Bridge) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

// TakeParts returns the recorded tool parts of the finished step and clears the active step provider so stray calls
// outside a step are refused.
func (b *Bridge) TakeParts() []dialog.Part {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.step == nil {
		return nil
	}
	parts := b.step.parts
	b.step = nil
	return parts
}

// Taken returns the recorded tool parts of the finished step, as TakeParts does, and the first error its provider
// returned, as Err does.
func (b *Bridge) Taken() ([]dialog.Part, error) {
	return b.TakeParts(), b.Err()
}

// listen starts the loopback HTTP server once and returns its MCP endpoint URL. Subsequent calls return the same URL so
// a kept CLI process does not restart between turns.
func (b *Bridge) listen(ctx context.Context) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.url != "" {
		return b.url, nil
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	srv := &http.Server{ //nolint:gosec // G112: the listener is bound to loopback only.
		Handler: b.handler(),
	}
	served := make(chan error, 1)
	b.httpServer = srv
	b.url = "http://" + ln.Addr().String() + "/mcp"
	b.served = served
	go func() { served <- srv.Serve(ln) }()
	return b.url, nil
}

// Close stops the HTTP server if listening, returning what ended it other than Close, and clears the active step
// provider.
func (b *Bridge) Close() error {
	b.mu.Lock()
	b.step = nil
	srv := b.httpServer
	served := b.served
	b.httpServer = nil
	b.url = ""
	b.served = nil
	b.mu.Unlock()
	if srv == nil {
		return nil
	}
	err := srv.Close()
	if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
		err = errors.Join(err, serveErr)
	}
	return err
}

func (b *Bridge) toolHandler(name string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		b.mu.Lock()
		st := b.step
		b.mu.Unlock()
		if st == nil || st.provider == nil {
			return nil, errNoActiveStep
		}
		rawArgs := bytes.Clone(req.Params.Arguments)
		if len(bytes.TrimSpace(rawArgs)) == 0 {
			rawArgs = json.RawMessage(emptyObjectArgs)
		}
		var id string
		if req.ID.IsValid() {
			id = fmt.Sprint(req.ID.Raw())
		}
		res, err := st.provider.Call(ctx, name, rawArgs)
		resp := dialog.Part{
			Type:    dialog.ToolResponse,
			ID:      id,
			Name:    name,
			Content: res.Content,
			IsError: res.IsError,
		}
		b.mu.Lock()
		if err != nil {
			resp.Content = err.Error()
			resp.IsError = true
			if b.err == nil {
				b.err = err
			}
		}
		st.parts = append(st.parts, dialog.Part{
			Type:      dialog.ToolCall,
			ID:        id,
			Name:      name,
			Arguments: rawArgs,
		}, resp)
		b.mu.Unlock()
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: resp.Content}},
			IsError: resp.IsError,
		}, nil
	}
}

func normalizeSchema(t tools.Tool) (json.RawMessage, error) {
	raw := t.Schema()
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("tool %q has invalid input schema: %w", t.Name, err)
	}
	if obj["type"] != "object" {
		return nil, fmt.Errorf("tool %q input schema must have type \"object\"", t.Name)
	}
	return bytes.Clone(raw), nil
}

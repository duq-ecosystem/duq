package node

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/agents"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// delegateInput is the input of the tool delegate.
type delegateInput struct {
	Agent string `json:"agent" jsonschema:"The domain's name"`
	Task  string `json:"task" jsonschema:"Everything the specialist needs to do the work"`
}

// tools is the node's tool server: an MCP server on a loopback port, open only to requests that carry the secret
// generated at the node's start.
type tools struct {
	log    *slog.Logger
	eng    engine.Engine
	agents agents.Set
	server *http.Server
	// failed receives the error that ends Serve.
	failed chan error
	// endpoint is how the runtime reaches the server.
	endpoint engine.ToolServer
}

// serveTools starts the tool server and logs "tools listening".
func serveTools(ctx context.Context, log *slog.Logger, eng engine.Engine, set agents.Set) (*tools, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	secret := hex.EncodeToString(b)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	t := &tools{log: log, eng: eng, agents: set, failed: make(chan error, 1)}
	server := mcp.NewServer(&mcp.Implementation{Name: engine.NodeToolServer}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "delegate",
		Description: "Hand a task to the specialist of a domain and get its result.",
	}, t.delegate)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	want := []byte("Bearer " + secret)
	t.server = &http.Server{ //nolint:gosec // G112: the port is on loopback only and open only to the runtime.
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}
			handler.ServeHTTP(w, r)
		}),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	addr := listener.Addr().String()
	t.endpoint = engine.ToolServer{Name: engine.NodeToolServer, URL: "http://" + addr, Secret: secret}
	go func() {
		if err := t.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			t.failed <- err
		}
	}()
	log.Info("tools listening", "addr", addr)
	return t, nil
}

// close stops the server and drops its connections.
func (t *tools) close() error {
	return t.server.Close()
}

// delegate runs one turn of the specialist of the named domain, in a new session with the domain's tool servers or
// on the domain's runner, and returns its answer.
func (t *tools) delegate(ctx context.Context, _ *mcp.CallToolRequest, in delegateInput) (*mcp.CallToolResult, any, error) {
	specialist, ok := t.agents.Specialist(in.Agent)
	if !ok {
		return nil, nil, fmt.Errorf("unknown agent: %s", in.Agent)
	}
	var answer string
	var err error
	if specialist.Runner != nil {
		answer, err = run(ctx, *specialist.Runner, in.Task)
	} else {
		_, answer, err = t.eng.Turn(ctx, engine.Request{Text: in.Task, System: specialist.Instructions, Tools: specialist.Tools}, func(engine.Event) {})
	}
	outcome := "answered"
	if err != nil {
		outcome = "failed"
	}
	t.log.Info("delegation done", "agent", specialist.Name, "outcome", outcome)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: answer}}}, nil, nil
}

// errRunnerNoText reports a result of the tool run that is not one text block.
var errRunnerNoText = errors.New("runner returned no text")

// run calls the tool run of runner with the task and returns the text of its result, or the text of its tool error
// as the error.
func run(ctx context.Context, runner engine.ToolServer, task string) (string, error) {
	client := http.DefaultClient
	if runner.Secret != "" {
		client = &http.Client{Transport: bearer{secret: runner.Secret}}
	}
	transport := &mcp.StreamableClientTransport{Endpoint: runner.URL, HTTPClient: client}
	session, err := mcp.NewClient(&mcp.Implementation{Name: engine.NodeToolServer}, nil).Connect(ctx, transport, nil)
	if err != nil {
		return "", err
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run", Arguments: map[string]any{"task": task}})
	if err := errors.Join(err, session.Close()); err != nil {
		return "", err
	}
	if len(result.Content) != 1 {
		return "", errRunnerNoText
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		return "", errRunnerNoText
	}
	if result.IsError {
		return "", errors.New(text.Text)
	}
	return text.Text, nil
}

// bearer sends every request with "Authorization: Bearer <secret>".
type bearer struct {
	secret string
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.secret)
	return http.DefaultTransport.RoundTrip(r)
}

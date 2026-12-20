// Package mcp is the client of the MCP servers the owner connected, on the MCP Go SDK.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// streamableHTTP is the transport of a server that speaks the streamable HTTP transport of MCP.
const streamableHTTP = "streamable-http"

// sse is the transport of a server that speaks the SSE transport of the 2024-11-05 version of MCP.
const sse = "sse"

// ErrUnauthorized is the error of a server that answered with the status 401.
var ErrUnauthorized = errors.New("the server asks for a sign-in")

// Server is where an MCP server is and what it is sent.
type Server struct {
	URL string
	// Transport is "streamable-http" or "sse".
	Transport string
	Headers   map[string]string
}

// Definition is a tool as a server lists it.
type Definition struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

// Client calls MCP servers, one session per call.
type Client struct {
	transport http.RoundTripper
	timeout   time.Duration
}

// New returns the client that reaches the servers through transport and bounds each call by timeout.
func New(transport http.RoundTripper, timeout time.Duration) *Client {
	return &Client{transport: transport, timeout: timeout}
}

// Tools returns the tools the server lists, every page.
func (c *Client) Tools(ctx context.Context, s Server) ([]Definition, error) {
	var out []Definition
	err := c.session(ctx, s, func(ctx context.Context, session *sdk.ClientSession) error {
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				return err
			}
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return err
			}
			out = append(out, Definition{Name: tool.Name, Description: tool.Description, InputSchema: schema})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// session opens a session with the server, within the client's timeout, runs work in it, and closes it.
func (c *Client) session(ctx context.Context, s Server, work func(context.Context, *sdk.ClientSession) error) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	rt := &headers{base: c.transport, values: s.Headers}
	transport, err := connection(s, &http.Client{Transport: rt})
	if err != nil {
		return err
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "duq", Version: version.Version}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err == nil {
		err = errors.Join(work(ctx, session), session.Close())
	}
	if err != nil && rt.unauthorized.Load() {
		return ErrUnauthorized
	}
	return err
}

// connection returns the SDK's transport of the server over httpClient.
func connection(s Server, httpClient *http.Client) (sdk.Transport, error) {
	switch s.Transport {
	case streamableHTTP:
		return &sdk.StreamableClientTransport{
			Endpoint: s.URL, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1,
		}, nil
	case sse:
		return &sdk.SSEClientTransport{Endpoint: s.URL, HTTPClient: httpClient}, nil
	default:
		return nil, fmt.Errorf("unknown transport %q", s.Transport)
	}
}

// headers is an http.RoundTripper that sets the server's headers on every request and notes a response with the
// status 401.
type headers struct {
	base         http.RoundTripper
	values       map[string]string
	unauthorized atomic.Bool
}

func (h *headers) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	for name, value := range h.values {
		req.Header.Set(name, value)
	}
	resp, err := h.base.RoundTrip(req)
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		h.unauthorized.Store(true)
	}
	return resp, err
}

// Call calls the tool of the server with the arguments.
func (c *Client) Call(ctx context.Context, s Server, tool string, arguments json.RawMessage) (tools.Result, error) {
	var out tools.Result
	err := c.session(ctx, s, func(ctx context.Context, session *sdk.ClientSession) error {
		res, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: arguments})
		if err != nil {
			return err
		}
		lines := make([]string, 0, len(res.Content))
		for _, content := range res.Content {
			line, err := text(content)
			if err != nil {
				return err
			}
			lines = append(lines, line)
		}
		out = tools.Result{Content: strings.Join(lines, "\n"), IsError: res.IsError}
		return nil
	})
	return out, err
}

// text returns the text of a text content, and the line [<type>] of a content of another type.
func text(content sdk.Content) (string, error) {
	if t, ok := content.(*sdk.TextContent); ok {
		return t.Text, nil
	}
	raw, err := content.MarshalJSON()
	if err != nil {
		return "", err
	}
	var typed struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &typed); err != nil {
		return "", err
	}
	return "[" + typed.Type + "]", nil
}

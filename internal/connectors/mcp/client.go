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

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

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
	// OAuth is how the sessions sign in to the server, or nil for a server Duq has not signed in to.
	OAuth *OAuth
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
	if err := c.session(ctx, s, list(&out)); err != nil {
		return nil, err
	}
	return out, nil
}

// list returns the work that appends to out the tools the server of a session lists, every page.
func list(out *[]Definition) func(context.Context, *sdk.ClientSession) error {
	return func(ctx context.Context, session *sdk.ClientSession) error {
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				return err
			}
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return err
			}
			*out = append(*out, Definition{Name: tool.Name, Description: tool.Description, InputSchema: schema})
		}
		return nil
	}
}

// session opens a session with the server, within the client's timeout, runs work in it, and closes it. A server
// that asks for a sign-in is refused at once; an error after a response with the status 401, and the authorization
// server's refusal to renew the kept token, are ErrUnauthorized. The SDK's transport sends a request without a token
// only for the refusal invalid_grant, and fails the request at any other.
func (c *Client) session(ctx context.Context, s Server, work func(context.Context, *sdk.ClientSession) error) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	unauthorized, err := c.open(ctx, s, refuse, work)
	var refused *oauth2.RetrieveError
	if err != nil && (unauthorized || errors.As(err, &refused)) {
		return ErrUnauthorized
	}
	return err
}

// open opens a session with the server, which signs in by fetch when the server has OAuth, runs work in it, and
// closes it. It reports whether the server answered with the status 401.
func (c *Client) open(ctx context.Context, s Server, fetch Fetch, work func(context.Context, *sdk.ClientSession) error) (bool, error) {
	var handler auth.OAuthHandler
	if s.OAuth != nil {
		h, err := c.handler(ctx, s.OAuth, fetch)
		if err != nil {
			return false, err
		}
		handler = h
	}
	rt := &headers{base: c.transport, values: s.Headers}
	transport, err := connection(s, &http.Client{Transport: rt}, handler)
	if err != nil {
		return false, err
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "duq", Version: version.Version()}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err == nil {
		err = errors.Join(work(ctx, session), session.Close())
	}
	return rt.unauthorized.Load(), err
}

// connection returns the SDK's transport of the server over httpClient, signed in by handler over the streamable
// HTTP transport; the SDK signs in over no other.
func connection(s Server, httpClient *http.Client, handler auth.OAuthHandler) (sdk.Transport, error) {
	switch s.Transport {
	case streamableHTTP:
		return &sdk.StreamableClientTransport{
			Endpoint: s.URL, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1, OAuthHandler: handler,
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

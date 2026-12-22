// Package mcp is the client of the MCP servers the owner connected, on the MCP Go SDK.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// Client calls MCP servers, one session per call.
type Client struct {
	log       *slog.Logger
	transport http.RoundTripper
	timeout   time.Duration
	result    int
	body      int64
}

// New returns the client that reaches the servers through transport, bounds each call by timeout, cuts a call's
// result at result bytes, fails a call at a response of more than body bytes, and logs to log a failed close of a
// session; it refuses a nil transport.
func New(transport http.RoundTripper, timeout time.Duration, result int, body int64, log *slog.Logger) (*Client, error) {
	if transport == nil {
		return nil, errors.New("the client of the MCP servers has no transport")
	}
	return &Client{transport: transport, timeout: timeout, result: result, body: body, log: log}, nil
}

// Tools returns the tools the server lists, every page.
func (c *Client) Tools(ctx context.Context, s connectors.Server) ([]connectors.Definition, error) {
	var out []connectors.Definition
	if err := c.session(ctx, s, list(&out)); err != nil {
		return nil, err
	}
	return out, nil
}

// list returns the work that appends to out the tools the server of a session lists, every page.
func list(out *[]connectors.Definition) func(context.Context, *sdk.ClientSession) error {
	return func(ctx context.Context, session *sdk.ClientSession) error {
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				return err
			}
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return err
			}
			*out = append(*out, connectors.Definition{Name: tool.Name, Description: tool.Description, InputSchema: schema})
		}
		return nil
	}
}

// session opens a session with the server, within the client's timeout, runs work in it, and closes it. A server
// that asks for a sign-in is refused at once, and an error after a response with the status 401 is
// connectors.ErrUnauthorized. The SDK's transport sends a request without a token, which the server answers with 401,
// only for the authorization server's refusal invalid_grant to renew the kept token, and fails the request at any
// other failure of the token endpoint.
func (c *Client) session(ctx context.Context, s connectors.Server, work func(context.Context, *sdk.ClientSession) error) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	rt, err := c.open(ctx, s, refuse, work)
	if err = rt.told(err); err != nil && rt.unauthorized.Load() {
		return connectors.ErrUnauthorized
	}
	return err
}

// open opens a session with the server, which signs in by fetch when the server has OAuth, runs work in it, and
// closes it. It returns the transport of the session, which notes what the server answered, and the error of work; a
// failed close is logged with the host of the server.
func (c *Client) open(ctx context.Context, s connectors.Server, fetch connectors.Fetch, work func(context.Context, *sdk.ClientSession) error) (*headers, error) {
	u, err := url.Parse(s.URL)
	rt := &headers{base: c.transport, values: s.Headers, body: c.body, origin: u}
	if err != nil {
		return rt, err
	}
	var handler auth.OAuthHandler
	if s.OAuth != nil {
		h, err := c.handler(ctx, s.OAuth, fetch)
		if err != nil {
			return rt, err
		}
		handler = h
	}
	transport, err := connection(s, &http.Client{Transport: rt}, handler)
	if err != nil {
		return rt, err
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "duq", Version: version.Version()}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return rt, err
	}
	err = work(ctx, session)
	if closed := session.Close(); closed != nil {
		c.log.Error("mcp session close", "host", u.Host, "error", closed)
	}
	return rt, err
}

// connection returns the SDK's transport of the server over httpClient: SSE for a server of that transport, and
// otherwise the streamable HTTP transport, signed in by handler; the SDK signs in over no other, so a handler for SSE
// is connectors.ErrNoSignIn.
func connection(s connectors.Server, httpClient *http.Client, handler auth.OAuthHandler) (sdk.Transport, error) {
	if s.Transport != connectors.SSE {
		return &sdk.StreamableClientTransport{
			Endpoint: s.URL, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1, OAuthHandler: handler,
		}, nil
	}
	if handler != nil {
		return nil, connectors.ErrNoSignIn
	}
	return &sdk.SSEClientTransport{Endpoint: s.URL, HTTPClient: httpClient}, nil
}

// headers is an http.RoundTripper that sets the server's headers on every request to the scheme and host of the
// server's address, origin, and makes no request to another, noting its refusal as elsewhere; it notes a response
// with the status 401, and fails a read of a response past body bytes, noting it as exceeded.
type headers struct {
	base         http.RoundTripper
	values       map[string]string
	origin       *url.URL
	body         int64
	elsewhere    atomic.Pointer[error]
	unauthorized atomic.Bool
	exceeded     atomic.Bool
}

// told returns the error err of a session as what the server's answers make of it: the refusal of another address,
// or connectors.ErrTooLarge with the bound after a response longer than it.
func (h *headers) told(err error) error {
	switch {
	case err != nil && h.elsewhere.Load() != nil:
		return *h.elsewhere.Load()
	case err != nil && h.exceeded.Load():
		return fmt.Errorf("answered with more than %d bytes: %w", h.body, connectors.ErrTooLarge)
	}
	return err
}

func (h *headers) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != h.origin.Scheme || req.URL.Host != h.origin.Host {
		err := fmt.Errorf("the server sent Duq to another address: %s", req.URL.Host)
		h.elsewhere.Store(&err)
		return nil, err
	}
	req = req.Clone(req.Context())
	for name, value := range h.values {
		req.Header.Set(name, value)
	}
	resp, err := h.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		h.unauthorized.Store(true)
	}
	resp.Body = bounded{ReadCloser: http.MaxBytesReader(nil, resp.Body, h.body), exceeded: &h.exceeded}
	return resp, nil
}

// bounded is a body read through http.MaxBytesReader that notes a read past its bound.
type bounded struct {
	io.ReadCloser
	exceeded *atomic.Bool
}

func (b bounded) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if _, past := errors.AsType[*http.MaxBytesError](err); past {
		b.exceeded.Store(true)
	}
	return n, err
}

// Call calls the tool of the server with the arguments.
func (c *Client) Call(ctx context.Context, s connectors.Server, tool string, arguments json.RawMessage) (tools.Result, error) {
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
		content := strings.Join(lines, "\n")
		if len(content) > c.result {
			bound := c.result
			for !utf8.RuneStart(content[bound]) {
				bound--
			}
			content = fmt.Sprintf("%s… (cut: the result was %d bytes)", content[:bound], len(content))
		}
		out = tools.Result{Content: content, IsError: res.IsError}
		return nil
	})
	return out, err
}

// text returns the text of a text content, and the line [<type>] of a content of another type a tool's result holds.
// A content of sampling, which the SDK reads in a tool's result too, is an error.
func text(content sdk.Content) (string, error) {
	switch c := content.(type) {
	case *sdk.TextContent:
		return c.Text, nil
	case *sdk.ImageContent:
		return "[image]", nil
	case *sdk.AudioContent:
		return "[audio]", nil
	case *sdk.ResourceLink:
		return "[resource_link]", nil
	case *sdk.EmbeddedResource:
		return "[resource]", nil
	default:
		return "", fmt.Errorf("a tool's result holds a content of the type %T", content)
	}
}

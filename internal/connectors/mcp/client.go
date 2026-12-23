// Package mcp is the client of the MCP servers the owner connected, on the MCP Go SDK.
package mcp

import (
	"cmp"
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

// Tools returns the first limit tools the server lists, and how many more it lists, over every page.
func (c *Client) Tools(ctx context.Context, s connectors.Server, limit int) (connectors.Listing, connectors.Failure, error) {
	var out connectors.Listing
	failed, err := c.session(ctx, s, list(&out, limit))
	return out, failed, err
}

// list returns the work that gives out the first limit tools the server of a session lists, and counts the tools of
// every page past them, of which it keeps nothing.
func list(out *connectors.Listing, limit int) func(context.Context, *sdk.ClientSession) error {
	return func(ctx context.Context, session *sdk.ClientSession) error {
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				return err
			}
			if len(out.Definitions) == limit {
				out.More++
				continue
			}
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return err
			}
			out.Definitions = append(out.Definitions, connectors.Definition{Name: tool.Name, Description: tool.Description, InputSchema: schema})
		}
		return nil
	}
}

// session opens a session with the server that does not sign in, within the client's timeout, runs work in it, and
// closes it. The SDK's transport sends a request without a token, which the server answers with 401, only for the
// authorization server's refusal invalid_grant to renew the kept token, and fails the request at any other failure of
// the token endpoint.
func (c *Client) session(ctx context.Context, s connectors.Server, work func(context.Context, *sdk.ClientSession) error) (connectors.Failure, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.open(ctx, s, nil, work)
}

// open opens a session with the server, which signs in by fetch when the server has OAuth and fetch is not nil, runs
// work in it, and closes it; a sign-in over SSE is the failure connectors.ErrNoSignIn before any request. It returns what the session ended as, read before its close: the failure of the server,
// or Duq's own error; a failed close is logged with the host of the server.
func (c *Client) open(ctx context.Context, s connectors.Server, fetch connectors.Fetch, work func(context.Context, *sdk.ClientSession) error) (connectors.Failure, error) {
	u, err := url.Parse(s.URL)
	switch {
	case err != nil:
		return connectors.Failure{}, err
	case s.Transport == connectors.SSE && s.OAuth != nil:
		return connectors.Failure{Kind: connectors.Refused, Cause: connectors.ErrNoSignIn}, nil
	}
	outside := &seen{base: c.transport}
	var handler auth.OAuthHandler
	if s.OAuth != nil {
		h, err := c.handler(ctx, outside, s.OAuth, fetch)
		if err != nil {
			return connectors.Failure{}, err
		}
		handler = h
	}
	server := &http.Client{Transport: &headers{seen: outside, values: s.Headers, body: c.body, origin: u, signs: fetch != nil}}
	client := sdk.NewClient(&sdk.Implementation{Name: "duq", Version: version.Version()}, nil)
	session, err := client.Connect(ctx, connection(s, server, handler), nil)
	if err != nil {
		return outside.ended(err)
	}
	failed, err := outside.ended(work(ctx, session))
	if closed := session.Close(); closed != nil {
		c.log.Error("mcp session close", "host", u.Host, "error", closed)
	}
	return failed, err
}

// connection returns the SDK's transport of the server over httpClient: SSE for a server of that transport, and
// otherwise the streamable HTTP transport, signed in by handler; the SDK signs in over no other.
func connection(s connectors.Server, httpClient *http.Client, handler auth.OAuthHandler) sdk.Transport {
	if s.Transport == connectors.SSE {
		return &sdk.SSEClientTransport{Endpoint: s.URL, HTTPClient: httpClient}
	}
	return &sdk.StreamableClientTransport{
		Endpoint: s.URL, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1, OAuthHandler: handler,
	}
}

// own is the error of a step of Duq's own inside a session: the fetch of a sign-in, the keeping or the renewal of a
// grant. The SDK keeps it in the chain of the session's error.
type own struct{ error }

func (o own) Unwrap() error { return o.error }

// seen is the http.RoundTripper under both HTTP clients of a session, the server's and the authorization server's. It
// notes what the outside did, so that what ended a session is decided where it is seen: at every exchange no answer or
// an answer, and, with its cause, what the server's own transport, headers, knows to end the session whatever follows.
type seen struct {
	base http.RoundTripper
	said atomic.Pointer[connectors.Failure]
}

// note notes that the outside did what the kind says for the cause; without a cause, the cause is the error the
// session ends with, and the note replaces none that has one.
func (s *seen) note(kind connectors.Kind, cause error) {
	if said := s.said.Load(); cause != nil || said == nil || said.Cause == nil {
		s.said.Store(&connectors.Failure{Kind: kind, Cause: cause})
	}
}

func (s *seen) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := s.base.RoundTrip(req)
	if err != nil {
		s.note(connectors.Unreachable, nil)
		return nil, err
	}
	s.note(connectors.Answered, nil)
	return resp, nil
}

// ended returns what a session that ended with err ended as. A step of Duq's own that failed, and a session that
// failed before any exchange with the outside, are Duq's error; any other is the failure noted. No kind is a default.
func (s *seen) ended(err error) (connectors.Failure, error) {
	said := s.said.Load()
	if _, ours := errors.AsType[own](err); err == nil || ours || said == nil {
		return connectors.Failure{}, err
	}
	return connectors.Failure{Kind: said.Kind, Cause: cmp.Or(said.Cause, err)}, nil
}

// headers is the http.RoundTripper of the server's HTTP client: it sets the server's headers on every request to the
// scheme and host of the server's address, origin, and makes no request to another; it bounds a response by body
// bytes. It notes with its cause what ends the session: a request it refused, a response past the bound, and, in a
// session that does not sign in, a response with the status 401.
type headers struct {
	seen   *seen
	values map[string]string
	origin *url.URL
	body   int64
	signs  bool
}

func (h *headers) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != h.origin.Scheme || req.URL.Host != h.origin.Host {
		err := fmt.Errorf("the server sent Duq to another address: %s", req.URL.Host)
		h.seen.note(connectors.Answered, err)
		return nil, err
	}
	req = req.Clone(req.Context())
	for name, value := range h.values {
		req.Header.Set(name, value)
	}
	resp, err := h.seen.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && !h.signs {
		h.seen.note(connectors.Refused, errSignIn)
	}
	resp.Body = bounded{ReadCloser: connectors.Bounded(resp.Body, h.body), seen: h.seen}
	return resp, nil
}

// bounded is a body read up to its bound that notes a read past it.
type bounded struct {
	io.ReadCloser
	seen *seen
}

func (b bounded) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if _, past := errors.AsType[connectors.TooLargeError](err); past {
		b.seen.note(connectors.Answered, err)
	}
	return n, err
}

// Call calls the tool of the server with the arguments.
func (c *Client) Call(ctx context.Context, s connectors.Server, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	var out tools.Result
	failed, err := c.session(ctx, s, func(ctx context.Context, session *sdk.ClientSession) error {
		res, err := session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: arguments})
		if err != nil {
			return err
		}
		content, err := read(res)
		if err != nil {
			return err
		}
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
	return out, failed, err
}

// read returns what the model reads of a tool's result: one line a content, and the JSON of the structured content of
// a result without content. A content of sampling, which the SDK reads in a tool's result too, and an embedded
// resource without its contents are errors.
func read(res *sdk.CallToolResult) (string, error) {
	if len(res.Content) == 0 && res.StructuredContent != nil {
		var b strings.Builder
		encoder := json.NewEncoder(&b)
		encoder.SetEscapeHTML(false)
		err := encoder.Encode(res.StructuredContent)
		return strings.TrimSuffix(b.String(), "\n"), err
	}
	lines := make([]string, 0, len(res.Content))
	for _, content := range res.Content {
		switch c := content.(type) {
		case *sdk.TextContent:
			lines = append(lines, c.Text)
		case *sdk.ImageContent:
			lines = append(lines, "[image]")
		case *sdk.AudioContent:
			lines = append(lines, "[audio]")
		case *sdk.ResourceLink:
			lines = append(lines, "[resource_link] "+c.URI+" "+c.Name)
		case *sdk.EmbeddedResource:
			if c.Resource == nil {
				return "", errors.New("a tool's result holds a resource without its contents")
			}
			line := c.Resource.Text
			if c.Resource.Blob != nil {
				line = "[resource] " + c.Resource.URI
			}
			lines = append(lines, line)
		default:
			return "", fmt.Errorf("a tool's result holds a content of the type %T", content)
		}
	}
	return strings.Join(lines, "\n"), nil
}

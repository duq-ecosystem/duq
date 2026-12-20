// Package mcp is the client of the MCP servers the owner connected, on the MCP Go SDK.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// The transports of MCP the client speaks, by the names the MCP Registry gives them.
const (
	// StreamableHTTP is the streamable HTTP transport of MCP.
	StreamableHTTP = "streamable-http"
	// SSE is the SSE transport of the 2024-11-05 version of MCP.
	SSE = "sse"
)

// ErrUnauthorized is the error of a server that answered with the status 401.
var ErrUnauthorized = errors.New("the server asks for a sign-in")

// Server is where an MCP server is and what it is sent.
type Server struct {
	URL string
	// Transport is StreamableHTTP or SSE.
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

// Limits are the bounds of a call: the bytes of its result given to the model, and of one HTTP response of the
// server.
type Limits struct {
	Result int
	Body   int64
}

// Client calls MCP servers, one session per call.
type Client struct {
	transport http.RoundTripper
	timeout   time.Duration
	limits    Limits
}

// New returns the client that reaches the servers through transport and bounds each call by timeout and limits.
func New(transport http.RoundTripper, timeout time.Duration, limits Limits) *Client {
	return &Client{transport: transport, timeout: timeout, limits: limits}
}

// Bound is how much of the tools of a server is read: once the tools read are more than Tools, or their names,
// descriptions and schemas more than Bytes bytes, or Tools and one pages were read, the next page is not requested.
type Bound struct {
	Tools int
	Bytes int
}

// Listing is the tools a server lists, as far as they were read within a Bound, and whether a page was left unread.
type Listing struct {
	Definitions []Definition
	Unread      bool
}

// Tools returns the tools the server lists, page by page within the bound.
func (c *Client) Tools(ctx context.Context, s Server, b Bound) (Listing, error) {
	var out Listing
	if err := c.session(ctx, s, list(b, &out)); err != nil {
		return Listing{}, err
	}
	return out, nil
}

// list returns the work that reads into out the tools the server of a session lists, page by page, until the tools
// read or the pages pass the bound b; a page after that is left unread.
func list(b Bound, out *Listing) func(context.Context, *sdk.ClientSession) error {
	return func(ctx context.Context, session *sdk.ClientSession) error {
		size := 0
		params := &sdk.ListToolsParams{}
		for pages := 1; ; pages++ {
			page, err := session.ListTools(ctx, params)
			if err != nil {
				return err
			}
			for _, tool := range page.Tools {
				schema, err := json.Marshal(tool.InputSchema)
				if err != nil {
					return err
				}
				size += len(tool.Name) + len(tool.Description) + len(schema)
				out.Definitions = append(out.Definitions, Definition{Name: tool.Name, Description: tool.Description, InputSchema: schema})
			}
			if page.NextCursor == "" {
				return nil
			}
			if len(out.Definitions) > b.Tools || size > b.Bytes || pages > b.Tools {
				out.Unread = true
				return nil
			}
			params.Cursor = page.NextCursor
		}
	}
}

// session opens a session with the server, within the client's timeout, runs work in it, and closes it. A server
// that asks for a sign-in is refused at once; an error after a response with the status 401, and the authorization
// server's refusal invalid_grant to renew the kept token, are ErrUnauthorized; any other failure of the token
// endpoint is the call's error. The SDK's transport sends a request without a token only for the refusal
// invalid_grant, and fails the request at any other.
func (c *Client) session(ctx context.Context, s Server, work func(context.Context, *sdk.ClientSession) error) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	unauthorized, err := c.open(ctx, s, refuse, work)
	var refused *oauth2.RetrieveError
	if err != nil && (unauthorized || errors.As(err, &refused) && refused.ErrorCode == "invalid_grant") {
		return ErrUnauthorized
	}
	return err
}

// open opens a session with the server, which signs in by fetch when the server has OAuth, runs work in it, and
// closes it. It reports whether the server answered with the status 401.
func (c *Client) open(ctx context.Context, s Server, fetch Fetch, work func(context.Context, *sdk.ClientSession) error) (bool, error) {
	var handler auth.OAuthHandler
	if s.OAuth != nil {
		h, err := c.handler(ctx, s, fetch)
		if err != nil {
			return false, err
		}
		handler = h
	}
	address, err := url.Parse(s.URL)
	if err != nil {
		return false, err
	}
	rt := &sessionTransport{base: c.transport, values: s.Headers, origin: origin(address), limit: c.limits.Body}
	transport, err := connection(s, &http.Client{Transport: rt}, handler)
	if err != nil {
		return false, err
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "duq", Version: version.Version}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err == nil {
		err = errors.Join(work(ctx, session), session.Close())
	}
	unauthorized, failure := rt.noted()
	if err != nil && failure != nil {
		err = failure
	}
	return unauthorized, err
}

// connection returns the SDK's transport of the server over httpClient, signed in by handler over the streamable
// HTTP transport; the SDK signs in over no other.
func connection(s Server, httpClient *http.Client, handler auth.OAuthHandler) (sdk.Transport, error) {
	switch s.Transport {
	case StreamableHTTP:
		return &sdk.StreamableClientTransport{
			Endpoint: s.URL, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1, OAuthHandler: handler,
		}, nil
	case SSE:
		return &sdk.SSEClientTransport{Endpoint: s.URL, HTTPClient: httpClient}, nil
	default:
		return nil, fmt.Errorf("unknown transport %q", s.Transport)
	}
}

// sessionTransport is the http.RoundTripper of one session. It sets the server's headers on every request to the
// server's origin and refuses a request to another, bounds every response body by limit bytes, and notes a response
// with the status 401. The SDK does not keep the error of a request it fails or of a body it fails to read, so the
// first such failure is noted, and the session's error is that note.
type sessionTransport struct {
	base   http.RoundTripper
	values map[string]string
	origin string
	limit  int64

	mu           sync.Mutex
	failure      error
	unauthorized bool
}

func (t *sessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if origin(req.URL) != t.origin {
		err := fmt.Errorf("%s://%s is not the server's address", req.URL.Scheme, req.URL.Host)
		t.fail(err)
		return nil, err
	}
	req = req.Clone(req.Context())
	for name, value := range t.values {
		req.Header.Set(name, value)
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		t.mu.Lock()
		t.unauthorized = true
		t.mu.Unlock()
	}
	resp.Body = &bounded{ReadCloser: http.MaxBytesReader(nil, resp.Body, t.limit), session: t}
	return resp, nil
}

// fail notes err, unless a failure is noted already.
func (t *sessionTransport) fail(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.failure == nil {
		t.failure = err
	}
}

// noted returns whether the server answered with the status 401, and the first failure noted, or nil.
func (t *sessionTransport) noted() (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.unauthorized, t.failure
}

// origin returns the origin of the address u: its scheme, its host in lower case without a trailing dot, and its port,
// the scheme's port when u names none.
func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme + "://" + net.JoinHostPort(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), port)
}

// TooLargeError is the error of a server that answered with more than Limit bytes.
type TooLargeError struct {
	Limit int64
}

func (t TooLargeError) Error() string {
	return fmt.Sprintf("answered with more than %d bytes", t.Limit)
}

// bounded is a body that fails past its bound and notes it to its session.
type bounded struct {
	io.ReadCloser
	session *sessionTransport
}

func (b *bounded) Read(p []byte) (int, error) {
	read, err := b.ReadCloser.Read(p)
	var past *http.MaxBytesError
	if errors.As(err, &past) {
		b.session.fail(TooLargeError{Limit: past.Limit})
	}
	return read, err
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
		out = tools.Result{Content: c.cut(strings.Join(lines, "\n")), IsError: res.IsError}
		return nil
	})
	return out, err
}

// cut returns a text of a server given to the model: the text, or, when it is longer than limits.Result bytes, its
// part up to the last character's boundary within them and the note of its length.
func (c *Client) cut(text string) string {
	if len(text) <= c.limits.Result {
		return text
	}
	end := c.limits.Result
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + fmt.Sprintf("… (cut: the result was %d bytes)", len(text))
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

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
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// Client opens sessions with MCP servers.
type Client struct {
	log       *slog.Logger
	transport http.RoundTripper
	packages  connectors.Packages
	Limits
}

// Limits are the bounds of a client: Start bounds the opening of a session with a server of a package, whose first
// start downloads it, and Timeout that of any other and each request in a session; a call's result is cut at Result
// bytes, and a request fails at a response of more than Body bytes.
type Limits struct {
	Start, Timeout time.Duration
	Result         int
	Body           int64
}

// New returns the client that reaches the servers through transport, and those published as packages through
// packages, within limits, and logs to log a failed close of a session; it refuses a nil transport.
func New(transport http.RoundTripper, packages connectors.Packages, limits Limits, log *slog.Logger) (*Client, error) {
	if transport == nil {
		return nil, errors.New("the client of the MCP servers has no transport")
	}
	return &Client{transport: transport, packages: packages, Limits: limits, log: log}, nil
}

// Open opens a session with the server that does not sign in, within the client's bound of an opening: the SDK's session, in
// which the server is heard and which carries the session identifier of a server that gave one. The SDK's transport
// sends a request without a token, which the server answers with 401, only for the authorization server's refusal
// invalid_grant to renew the kept token, and fails the request at any other failure of the token endpoint.
func (c *Client) Open(ctx context.Context, s connectors.Server) (connectors.Session, connectors.Failure, error) {
	life := context.WithoutCancel(ctx)
	bound := c.Timeout
	if s.Package != nil {
		bound = c.Start
	}
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	out := &session{
		client: c, changed: make(chan struct{}), resourcesChanged: make(chan struct{}),
		updated: make(chan string, 32), ended: make(chan struct{}), streams: map[string]*stream{},
	}
	ctx, said := noting(ctx)
	o, err := c.connect(ctx, life, s, nil, out)
	if failed, err := said.ended(err); failed.Occurred() || err != nil {
		return nil, failed, err
	}
	init := o.session.InitializeResult()
	hearTools, hearRes := out.settleLists(ctx, s, init)
	out.mu.Lock()
	if !hearTools {
		out.changed = nil
	}
	if !hearRes {
		out.resourcesChanged = nil
	}
	out.mu.Unlock()
	out.opened = o
	go out.wait()
	return out, connectors.Failure{}, nil
}

// listChangedRevision is the first MCP revision that delivers list-changed notifications over subscriptions/listen.
const listChangedRevision = "2026-07-28"

// hears reports whether tool list changes can be heard in a session with s negotiated as init: the server declared
// tools.listChanged, and either speaks a revision with subscriptions/listen or uses a transport whose stream stays
// open (stdio or SSE). Over streamable HTTP of an older revision the SDK's GET stream stays off.
func hears(s connectors.Server, init *sdk.InitializeResult) bool {
	return init != nil && init.Capabilities != nil && init.Capabilities.Tools != nil && init.Capabilities.Tools.ListChanged &&
		hearsListChanged(s, init)
}

func hearsResourcesList(s connectors.Server, init *sdk.InitializeResult) bool {
	return init != nil && init.Capabilities != nil && init.Capabilities.Resources != nil && init.Capabilities.Resources.ListChanged &&
		hearsListChanged(s, init)
}

func hearsListChanged(s connectors.Server, init *sdk.InitializeResult) bool {
	return init.ProtocolVersion >= listChangedRevision || s.Package != nil || s.Transport == connectors.SSE
}

func hearsResources(init *sdk.InitializeResult) bool {
	return init != nil && init.Capabilities != nil && init.Capabilities.Resources != nil && init.Capabilities.Resources.Subscribe
}

// session is an open session of the SDK with a server. Its mu guards changed, resourcesChanged and streams.
type session struct {
	opened
	client           *Client
	mu               sync.Mutex
	changed          chan struct{}
	resourcesChanged chan struct{}
	updated          chan string
	ended            chan struct{}
	endOnce          sync.Once
	// streams are the subscriptions/listen streams of the session, by the URI each is of.
	streams map[string]*stream
}

var (
	_ connectors.Session          = (*session)(nil)
	_ connectors.Resources        = (*session)(nil)
	_ connectors.ResourcesChanged = (*session)(nil)
	_ connectors.Introduced       = (*session)(nil)
	_ connectors.Instructed       = (*session)(nil)
)

// instructionsLimit is the most UTF-8 bytes Duq keeps of a server's InitializeResult.Instructions.
const instructionsLimit = 2048

// Tools returns the tools the server lists, every page, read within the client's timeout.
func (s *session) Tools(ctx context.Context) ([]connectors.Definition, connectors.Failure, error) {
	var out []connectors.Definition
	failed, err := s.request(ctx, func(ctx context.Context) error { return list(ctx, s.session, &out) })
	return out, failed, err
}

// Call calls the tool of the server with the arguments, within the client's timeout.
func (s *session) Call(ctx context.Context, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	var out tools.Result
	failed, err := s.request(ctx, func(ctx context.Context) error {
		res, err := s.session.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: arguments})
		if err != nil {
			return err
		}
		content, blobs, err := read(res, s.client.Body)
		if err != nil {
			return err
		}
		if limit := s.client.Result; len(content) > limit {
			content = fmt.Sprintf("%s… (cut: the result was %d bytes)", cutUTF8(content, limit), len(content))
		}
		out = tools.Result{Content: content, IsError: res.IsError, Blobs: blobs}
		return nil
	})
	return out, failed, err
}

// request runs work, one request in the session, within the client's timeout, and returns what it ended as. A
// session the server refused Duq in is ended: its sign-in is the one it was opened with.
func (s *session) request(ctx context.Context, work func(context.Context) error) (connectors.Failure, error) {
	ctx, cancel := context.WithTimeout(ctx, s.client.Timeout)
	defer cancel()
	ctx, said := noting(ctx)
	err := work(ctx)
	s.program.note(said)
	failed, err := said.ended(err)
	if failed.Refused {
		s.end()
	}
	return failed, err
}

// Changed returns the channel the server's next word that its list of tools changed closes.
func (s *session) Changed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}

// ResourcesChanged returns the channel the server's next word that its list of resources changed closes.
func (s *session) ResourcesChanged() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resourcesChanged
}

// Introduction returns the name the server gave at the opening of the session, and its title.
func (s *session) Introduction() (name, title string) {
	init := s.session.InitializeResult()
	if init == nil || init.ServerInfo == nil {
		return "", ""
	}
	return init.ServerInfo.Name, cmp.Or(init.ServerInfo.Title, init.ServerInfo.Name)
}

// Instructions returns the server's InitializeResult.Instructions trimmed and cut at instructionsLimit UTF-8 bytes.
func (s *session) Instructions() string {
	return cutUTF8(strings.TrimSpace(s.session.InitializeResult().Instructions), instructionsLimit)
}

func cutUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	bound := limit
	for !utf8.RuneStart(text[bound]) {
		bound--
	}
	return text[:bound]
}

// say notes that the server said that its list of tools changed.
func (s *session) say() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.changed == nil {
		return
	}
	close(s.changed)
	s.changed = make(chan struct{})
}

// sayResources notes that the server said that its list of resources changed.
func (s *session) sayResources() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resourcesChanged == nil {
		return
	}
	close(s.resourcesChanged)
	s.resourcesChanged = make(chan struct{})
}

// Ended returns the channel the end of the session closes.
func (s *session) Ended() <-chan struct{} { return s.ended }

// wait notes the end of the session when the SDK ends its connection: the server answered 404 for its session
// identifier, or with what the SDK goes on with no session after, or Duq closed it. What ended it is the error of the
// request that met it, or of the close.
func (s *session) wait() {
	_ = s.session.Wait() //nolint:errcheck // see above
	s.end()
}

// end notes that the session ended.
func (s *session) end() { s.endOnce.Do(func() { close(s.ended) }) }

// Close ends the session.
func (s *session) Close() { s.close() }

// Resources returns the resources the server lists, every page.
func (s *session) Resources(ctx context.Context) ([]connectors.Resource, connectors.Failure, error) {
	var out []connectors.Resource
	failed, err := s.request(ctx, func(ctx context.Context) error {
		for r, err := range s.session.Resources(ctx, nil) {
			if err != nil {
				return err
			}
			out = append(out, connectors.Resource{
				URI: r.URI, Name: r.Name, Description: r.Description, MIMEType: r.MIMEType,
			})
		}
		return nil
	})
	return out, failed, err
}

// ReadResource reads the text content of the resource uri.
func (s *session) ReadResource(ctx context.Context, uri string) (connectors.ResourceContent, connectors.Failure, error) {
	var out connectors.ResourceContent
	failed, err := s.request(ctx, func(ctx context.Context) error {
		res, err := s.session.ReadResource(ctx, &sdk.ReadResourceParams{URI: uri})
		if err != nil {
			return err
		}
		var texts []string
		var mime string
		for _, c := range res.Contents {
			if mime == "" {
				mime = c.MIMEType
			}
			if c.Text != "" {
				texts = append(texts, c.Text)
			}
		}
		out = connectors.ResourceContent{URI: uri, MIMEType: mime, Text: strings.Join(texts, "\n")}
		return nil
	})
	return out, failed, err
}

// Subscribe subscribes to updates of uri on the server, and returns once the server has acknowledged it.
func (s *session) Subscribe(ctx context.Context, uri string) (connectors.Failure, error) {
	if s.session.InitializeResult().ProtocolVersion >= listChangedRevision {
		return s.listen(ctx, uri)
	}
	return s.request(ctx, func(ctx context.Context) error {
		return s.session.Subscribe(ctx, &sdk.SubscribeParams{URI: uri})
	})
}

// Unsubscribe cancels a subscription to uri on the server.
func (s *session) Unsubscribe(ctx context.Context, uri string) (connectors.Failure, error) {
	return s.request(ctx, func(ctx context.Context) error {
		return s.session.Unsubscribe(ctx, &sdk.UnsubscribeParams{URI: uri})
	})
}

// Updated returns a channel receiving resource URIs on notifications/resources/updated, or nil if unsupported. The
// session ends when more of them wait than it holds, as one that was not heard is an update lost.
func (s *session) Updated() <-chan string {
	if !hearsResources(s.session.InitializeResult()) {
		return nil
	}
	return s.updated
}

// notifyResource notes that the server of init said that the resource uri was updated.
func (s *session) notifyResource(init *sdk.InitializeResult, uri string) {
	if uri == "" || !hearsResources(init) {
		return
	}
	select {
	case s.updated <- uri:
	default:
		s.end()
	}
}

// list appends to out the tools the server of the session lists, every page.
func list(ctx context.Context, session *sdk.ClientSession, out *[]connectors.Definition) error {
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return err
		}
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			return err
		}
		*out = append(*out, connectors.Definition{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: schema,
			ReadOnly:    tool.Annotations != nil && tool.Annotations.ReadOnlyHint,
		})
	}
	return nil
}

// open opens a session with the server as connect does, runs work in it, and closes it. It returns what the session
// ended as, read before its close: the failure of the server, or Duq's own error.
func (c *Client) open(ctx context.Context, s connectors.Server, fetch connectors.Fetch, work func(context.Context, *sdk.ClientSession) error) (connectors.Failure, error) {
	ctx, said := noting(ctx)
	o, err := c.connect(ctx, ctx, s, fetch, nil)
	if err != nil {
		return said.ended(err)
	}
	defer o.close()
	return said.ended(work(ctx, o.session))
}

// opened is an open session of the SDK with a server, and its close, which runs once and logs a failed close with
// the host or the package of the server.
type opened struct {
	session *sdk.ClientSession
	close   func()
	// program is the program of the server's package, or nil for a server with an address.
	program *program
}

// errOverSSE is the error of the opening of a session that would sign in over SSE, noted as the refusal
// connectors.ErrNoSignIn.
var errOverSSE = errors.New("a sign-in over SSE")

// connect opens, in ctx, a session with the server heard by hearer, unless it is nil, which signs in by fetch when the
// server has OAuth and fetch is not nil; a sign-in over SSE is the failure connectors.ErrNoSignIn before any request.
// The sign-in of the session keeps and renews its grant in life, which lasts as long as the session; a session that
// does not sign in is kept past the request that opened it, so each of its requests to the authorization server is
// bounded by the client's timeout, the SDK asking for a token with no context of the request it is for. It returns the
// session, or the error its opening ended with, which the note of ctx tells from the server's failure.
func (c *Client) connect(ctx, life context.Context, s connectors.Server, fetch connectors.Fetch, hearer *session) (opened, error) {
	if s.Package != nil {
		return c.run(ctx, s, hearer)
	}
	u, err := url.Parse(s.URL)
	switch {
	case err != nil:
		return opened{}, err
	case s.Transport == connectors.SSE && s.OAuth != nil:
		noted(ctx).note(true, connectors.ErrNoSignIn)
		return opened{}, errOverSSE
	}
	base := outside{base: c.transport}
	var signIn auth.OAuthHandler
	if s.OAuth != nil {
		authClient := &http.Client{Transport: registering{base}}
		if fetch == nil {
			authClient.Timeout = c.Timeout
		}
		h, err := handler(life, authClient, s.OAuth, fetch)
		if err != nil {
			return opened{}, err
		}
		signIn = h
	}
	server := &http.Client{Transport: &headers{outside: base, values: s.Headers, body: c.Body, origin: u, signs: fetch != nil}}
	return c.begin(ctx, connection(s, server, signIn), hearer, "host", u.Host)
}

// begin opens, in ctx, a session over the transport heard by hearer, unless it is nil; a failed close of it is logged with
// the attribute key of the value of.
func (c *Client) begin(ctx context.Context, over sdk.Transport, hearer *session, key, of string) (opened, error) {
	client := sdk.NewClient(&sdk.Implementation{Name: "duq", Version: version.Version()}, hearer.options())
	if hearer != nil {
		client.AddSendingMiddleware(hearer.streaming)
		client.AddReceivingMiddleware(hearer.acknowledging)
	}
	session, err := client.Connect(ctx, over, nil)
	if err != nil {
		return opened{}, err
	}
	return opened{session: session, close: sync.OnceFunc(func() {
		if closed := session.Close(); closed != nil {
			c.log.Error("mcp session close", key, of, "error", closed)
		}
	})}, nil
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

// asked is the error of a token endpoint that was asked to renew a grant and failed: the outside's, met where the
// SDK gives no context of the request it is for. The SDK keeps it in the chain of the request's error.
type asked struct{ error }

func (a asked) Unwrap() error { return a.error }

// said is the note of one request of a session, or of its opening: what the outside did in it, so that what ended it
// is decided where it is seen. It travels in the context of the request, which the SDK gives every exchange it makes
// for it.
type said struct {
	last atomic.Pointer[connectors.Failure]
}

// noteKey is the key of the note in the context of a request.
type noteKey struct{}

// noting returns ctx with a new note, and the note.
func noting(ctx context.Context) (context.Context, *said) {
	s := &said{}
	return context.WithValue(ctx, noteKey{}, s), s
}

// noted returns the note of the request ctx is of; an exchange of no request, such as the close of a session, gets
// one nobody reads.
func noted(ctx context.Context) *said {
	if s, ok := ctx.Value(noteKey{}).(*said); ok {
		return s
	}
	return &said{}
}

// note notes that the outside ended the request for the cause, as a refusal or not; without a cause, the cause is the
// error the request ends with, and the note replaces none that has one.
func (s *said) note(refused bool, cause error) {
	if last := s.last.Load(); cause != nil || last == nil || last.Cause == nil {
		s.last.Store(&connectors.Failure{Refused: refused, Cause: cause})
	}
}

// ended returns what a request that ended with err ended as. A step of Duq's own that failed, and a request that
// failed before any exchange with the outside, are Duq's error; any other is the failure noted, or the token
// endpoint's.
func (s *said) ended(err error) (connectors.Failure, error) {
	last := s.last.Load()
	_, ours := errors.AsType[own](err)
	_, renewing := errors.AsType[asked](err)
	switch {
	case err == nil || ours || last == nil && !renewing:
		return connectors.Failure{}, err
	case last == nil:
		return connectors.Failure{Cause: err}, nil
	}
	return connectors.Failure{Refused: last.Refused, Cause: cmp.Or(last.Cause, err)}, nil
}

// outside is the http.RoundTripper under both HTTP clients of a session, the server's and the authorization server's.
// It notes, for the request an exchange is of, that the outside gave no answer or an answer.
type outside struct {
	base http.RoundTripper
}

func (o outside) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := o.base.RoundTrip(req)
	noted(req.Context()).note(false, nil)
	return resp, err
}

// headers is the http.RoundTripper of the server's HTTP client: it sets the server's headers on every request to the
// scheme and host of the server's address, origin, and makes no request to another; it bounds a response by body
// bytes. It notes with its cause what ends the request: a request it refused, a response past the bound, and, in a
// session that does not sign in, a response with the status 401.
type headers struct {
	outside
	values map[string]string
	origin *url.URL
	body   int64
	signs  bool
}

func (h *headers) RoundTrip(req *http.Request) (*http.Response, error) {
	said := noted(req.Context())
	if req.URL.Scheme != h.origin.Scheme || req.URL.Host != h.origin.Host {
		err := fmt.Errorf("the server sent Duq to another address: %s", req.URL.Host)
		said.note(false, err)
		return nil, err
	}
	req = req.Clone(req.Context())
	for name, value := range h.values {
		req.Header.Set(name, value)
	}
	resp, err := h.outside.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && !h.signs {
		said.note(true, errSignIn)
	}
	var mediaType string
	if parsed, _, parseErr := mime.ParseMediaType(resp.Header.Get("Content-Type")); parseErr == nil {
		mediaType = parsed
	}
	if h.body > 0 && mediaType != "text/event-stream" {
		resp.Body = bounded{ReadCloser: connectors.Bounded(resp.Body, h.body), said: said}
	}
	return resp, nil
}

// bounded is a body read up to its bound that notes a read past it.
type bounded struct {
	io.ReadCloser
	said *said
}

func (b bounded) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if _, past := errors.AsType[connectors.TooLargeError](err); past {
		b.said.note(false, err)
	}
	return n, err
}

// read returns what the model reads of a tool's result: one line a content, any image blobs within bodyLimit, and
// the JSON of the structured content of a result without content. A content of sampling, which the SDK reads in a
// tool's result too, and an embedded resource without its contents are errors.
func read(res *sdk.CallToolResult, bodyLimit int64) (string, []tools.Blob, error) {
	if len(res.Content) == 0 && res.StructuredContent != nil {
		text, err := readStructured(res.StructuredContent)
		return text, nil, err
	}
	lines := make([]string, 0, len(res.Content))
	var blobs []tools.Blob
	var imageBytes int64
	for _, content := range res.Content {
		line, blob, err := readContent(content)
		if err != nil {
			return "", nil, err
		}
		if blob != nil {
			imageBytes += int64(len(blob.Data))
			if bodyLimit > 0 && imageBytes > bodyLimit {
				return "", nil, connectors.TooLargeError{Limit: bodyLimit}
			}
			blobs = append(blobs, *blob)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), blobs, nil
}

func readStructured(v any) (string, error) {
	var b strings.Builder
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(v)
	return strings.TrimSuffix(b.String(), "\n"), err
}

func readContent(content sdk.Content) (string, *tools.Blob, error) {
	switch c := content.(type) {
	case *sdk.TextContent:
		return c.Text, nil, nil
	case *sdk.ImageContent:
		blob := tools.Blob{MimeType: c.MIMEType, Data: c.Data}
		return blob.ImageNote(), &blob, nil
	case *sdk.AudioContent:
		return "[audio]", nil, nil
	case *sdk.ResourceLink:
		return "[resource_link] " + c.URI + " " + c.Name, nil, nil
	case *sdk.EmbeddedResource:
		if c.Resource == nil {
			return "", nil, errors.New("a tool's result holds a resource without its contents")
		}
		if c.Resource.Blob != nil {
			return "[resource] " + c.Resource.URI, nil, nil
		}
		return c.Resource.Text, nil, nil
	default:
		return "", nil, fmt.Errorf("a tool's result holds a content of the type %T", content)
	}
}

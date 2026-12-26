// Package a2a is the client of connected Agent2Agent (A2A) systems, composing over a fallback connectors.Servers.
package a2a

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
	"sync/atomic"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2aclient/agentcard"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// UpdatesURI is the resource URI on which background A2A task transitions are delivered.
const UpdatesURI = "a2a://tasks/updates"

const wellKnownCardPath = "/.well-known/agent-card.json"

var errNotAgentCard = errors.New("the answer is not an A2A agent card")

// Limits bounds A2A HTTP exchanges and tool results.
type Limits struct {
	Timeout time.Duration
	Result  int
	Body    int64
}

// Client opens sessions with A2A agent servers and delegates non-A2A servers to fallback.
type Client struct {
	log       *slog.Logger
	transport http.RoundTripper
	fallback  connectors.Servers
	Limits
}

var _ connectors.Servers = (*Client)(nil)

// New returns an A2A client using transport and delegating non-A2A endpoints to fallback.
func New(transport http.RoundTripper, fallback connectors.Servers, limits Limits, log *slog.Logger) (*Client, error) {
	if transport == nil {
		return nil, errors.New("the client of the A2A servers has no transport")
	}
	return &Client{log: log, transport: transport, fallback: fallback, Limits: limits}, nil
}

type probeKind int

const (
	probeOK probeKind = iota
	probeNotA2A
	probeRefused
	probeFailed
)

// Open opens an A2A session when s speaks A2A, or delegates to fallback for MCP transports and non-A2A endpoints.
func (c *Client) Open(ctx context.Context, s connectors.Server) (connectors.Session, connectors.Failure, error) {
	if isFallbackOnly(s) {
		return c.openFallback(ctx, s)
	}
	sess, kind, failed, err := c.openA2A(ctx, s)
	if s.Transport == connectors.A2A || err != nil || kind == probeOK {
		return sess, failed, err
	}
	return c.openAfterProbe(ctx, s, kind, failed)
}

func isFallbackOnly(s connectors.Server) bool {
	return s.Package != nil || s.Transport == connectors.Stdio || s.Transport == connectors.SSE
}

func (c *Client) openAfterProbe(ctx context.Context, s connectors.Server, kind probeKind, failed connectors.Failure) (connectors.Session, connectors.Failure, error) {
	switch kind {
	case probeNotA2A:
		return c.openFallback(ctx, s)
	case probeRefused:
		if c.fallback != nil {
			if fbSess, fbFailed, fbErr := c.fallback.Open(ctx, s); fbErr == nil && !fbFailed.Occurred() && fbSess != nil {
				return fbSess, connectors.Failure{}, nil
			}
		}
		return nil, failed, nil
	case probeOK, probeFailed:
		return nil, failed, nil
	default:
		return nil, failed, nil
	}
}

func (c *Client) openFallback(ctx context.Context, s connectors.Server) (connectors.Session, connectors.Failure, error) {
	if c.fallback == nil {
		return nil, connectors.Failure{Cause: errNotAgentCard}, nil
	}
	return c.fallback.Open(ctx, s)
}

// SignIn refuses OAuth sign-in on A2A transport and delegates other transports to fallback.
func (c *Client) SignIn(ctx context.Context, s connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	if s.Transport == connectors.A2A || c.fallback == nil {
		return nil, connectors.Failure{Refused: true, Cause: connectors.ErrNoSignIn}, nil
	}
	return c.fallback.SignIn(ctx, s, fetch)
}

func (c *Client) openA2A(ctx context.Context, s connectors.Server) (connectors.Session, probeKind, connectors.Failure, error) {
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, probeFailed, connectors.Failure{}, fmt.Errorf("parse A2A server URL: %w", err)
	}
	httpClient := &http.Client{
		Transport: &a2aRoundTripper{base: c.transport, headers: s.Headers, origin: u, body: c.Body},
	}
	openCtx, cancel := c.withTimeout(ctx)
	defer cancel()
	openCtx, note := withNote(openCtx)

	card, kind, err := resolveCard(openCtx, httpClient, u, s.URL)
	if err != nil {
		return nil, kind, classifyError(note, err), nil
	}
	if err := normalizeInterfaces(card, u); err != nil {
		return nil, probeFailed, connectors.Failure{Cause: err}, nil
	}
	a2aCli, err := newA2AClient(openCtx, card, httpClient)
	if err != nil {
		return nil, probeFailed, connectors.Failure{Cause: err}, nil
	}
	card, err = verifyCardAuth(openCtx, a2aCli, card, u)
	if err != nil {
		if destroyErr := a2aCli.Destroy(); destroyErr != nil && c.log != nil {
			c.log.Error("a2a client destroy", "error", destroyErr)
		}
		failed := classifyError(note, err)
		if failed.Refused {
			return nil, probeRefused, failed, nil
		}
		return nil, probeFailed, failed, nil
	}
	return newSession(c, card, a2aCli), probeOK, connectors.Failure{}, nil
}

func (c *Client) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.Timeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, c.Timeout)
}

func newA2AClient(ctx context.Context, card *a2a.AgentCard, httpClient *http.Client) (*a2aclient.Client, error) {
	return a2aclient.NewFromCard(ctx, card,
		a2aclient.WithDefaultsDisabled(),
		a2aclient.WithJSONRPCTransport(httpClient),
		a2aclient.WithRESTTransport(httpClient),
	)
}

func resolveCard(ctx context.Context, httpClient *http.Client, u *url.URL, rawURL string) (*a2a.AgentCard, probeKind, error) {
	resolver := &agentcard.Resolver{Client: httpClient, CardParser: parseAgentCard}
	card, err := fetchCandidateCard(ctx, resolver, u, rawURL)
	if err == nil {
		return card, probeOK, nil
	}
	var statusErr *agentcard.ErrStatusNotOK
	if errors.As(err, &statusErr) && shouldFallbackOrigin(u.Path, statusErr.StatusCode) {
		originURL := u.Scheme + "://" + u.Host
		if originCard, originErr := resolver.Resolve(ctx, originURL, agentcard.WithPath(wellKnownCardPath)); originErr == nil {
			return originCard, probeOK, nil
		} else if isRefusedError(originErr) || isTooLargeError(originErr) {
			err = originErr
		}
	}
	return nil, classifyProbeFailure(err), err
}

func fetchCandidateCard(ctx context.Context, resolver *agentcard.Resolver, u *url.URL, rawURL string) (*a2a.AgentCard, error) {
	if isWellKnownCardPath(u.Path) {
		return resolver.Resolve(ctx, rawURL)
	}
	return resolver.Resolve(ctx, rawURL, agentcard.WithPath(wellKnownCardPath))
}

func isWellKnownCardPath(path string) bool {
	return strings.HasSuffix(path, wellKnownCardPath) || strings.HasSuffix(path, "/.well-known/agent.json")
}

func shouldFallbackOrigin(path string, code int) bool {
	if path == "" || path == "/" || isWellKnownCardPath(path) {
		return false
	}
	return code == http.StatusNotFound || code == http.StatusMethodNotAllowed
}

func classifyProbeFailure(err error) probeKind {
	switch {
	case isRefusedError(err):
		return probeRefused
	case isTooLargeError(err):
		return probeFailed
	case errors.Is(err, errNotAgentCard):
		return probeNotA2A
	}
	var statusErr *agentcard.ErrStatusNotOK
	if errors.As(err, &statusErr) {
		return probeNotA2A
	}
	if strings.Contains(err.Error(), "card parsing failed") {
		return probeNotA2A
	}
	return probeFailed
}

func parseAgentCard(body []byte) (*a2a.AgentCard, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil || raw == nil {
		return nil, errNotAgentCard
	}
	card, err := agentcard.DefaultCardParser(body)
	if err != nil || card == nil || strings.TrimSpace(card.Name) == "" {
		return nil, errNotAgentCard
	}
	if len(card.SupportedInterfaces) == 0 {
		applyTopLevelURLInterface(card, raw)
	}
	if len(card.SupportedInterfaces) == 0 {
		return nil, errNotAgentCard
	}
	return card, nil
}

func applyTopLevelURLInterface(card *a2a.AgentCard, raw map[string]json.RawMessage) {
	var endpoint string
	if rawURL, ok := raw["url"]; !ok || json.Unmarshal(rawURL, &endpoint) != nil || strings.TrimSpace(endpoint) == "" {
		return
	}
	_, hasVer := raw["protocolVersion"]
	_, hasPref := raw["preferredTransport"]
	_, hasCap := raw["capabilities"]
	_, hasSkills := raw["skills"]
	if !hasVer && !hasPref && !hasCap && !hasSkills {
		return
	}
	var pref string
	if hasPref {
		if err := json.Unmarshal(raw["preferredTransport"], &pref); err != nil {
			pref = ""
		}
	}
	card.SupportedInterfaces = []*a2a.AgentInterface{{
		URL:             endpoint,
		ProtocolBinding: cmp.Or(a2a.TransportProtocol(pref), a2a.TransportProtocolJSONRPC),
		ProtocolVersion: a2a.Version,
	}}
}

func normalizeInterfaces(card *a2a.AgentCard, origin *url.URL) error {
	for _, iface := range card.SupportedInterfaces {
		if iface == nil || strings.TrimSpace(iface.URL) == "" {
			return errNotAgentCard
		}
		iu, err := url.Parse(iface.URL)
		if err != nil {
			return errNotAgentCard
		}
		if iu.Scheme == "" && iu.Host == "" {
			iu = origin.ResolveReference(iu)
			iface.URL = iu.String()
		}
		if iu.Scheme != origin.Scheme || iu.Host != origin.Host {
			return fmt.Errorf("the server sent Duq to another address: %s", iu.Host)
		}
	}
	return nil
}

func verifyCardAuth(ctx context.Context, cli *a2aclient.Client, card *a2a.AgentCard, origin *url.URL) (*a2a.AgentCard, error) {
	if card.Capabilities.ExtendedAgentCard {
		return fetchExtendedCard(ctx, cli, card, origin)
	}
	if !requiresAuth(card) {
		return card, nil
	}
	if _, err := cli.GetTask(ctx, &a2a.GetTaskRequest{ID: "__duq_auth_probe__"}); err != nil &&
		!errors.Is(err, a2a.ErrTaskNotFound) && !isIgnorableProbeErr(err) {
		return nil, err
	}
	return card, nil
}

func fetchExtendedCard(ctx context.Context, cli *a2aclient.Client, card *a2a.AgentCard, origin *url.URL) (*a2a.AgentCard, error) {
	ext, err := cli.GetExtendedAgentCard(ctx, &a2a.GetExtendedAgentCardRequest{})
	if err != nil {
		if isIgnorableProbeErr(err) {
			return card, nil
		}
		return nil, err
	}
	if ext == nil || strings.TrimSpace(ext.Name) == "" {
		return card, nil
	}
	if normErr := normalizeInterfaces(ext, origin); normErr != nil {
		return nil, normErr
	}
	if updErr := cli.UpdateCard(ext); updErr != nil {
		return nil, updErr
	}
	return ext, nil
}

func requiresAuth(card *a2a.AgentCard) bool {
	if len(card.SecurityRequirements) == 0 {
		return false
	}
	for _, req := range card.SecurityRequirements {
		if len(req) == 0 {
			return false
		}
	}
	return true
}

func isIgnorableProbeErr(err error) bool {
	return errors.Is(err, a2a.ErrUnsupportedOperation) ||
		errors.Is(err, a2a.ErrMethodNotFound) ||
		errors.Is(err, a2a.ErrExtendedCardNotConfigured)
}

func isRefusedError(err error) bool {
	if errors.Is(err, a2a.ErrUnauthenticated) || errors.Is(err, a2a.ErrUnauthorized) {
		return true
	}
	var statusErr *agentcard.ErrStatusNotOK
	if errors.As(err, &statusErr) {
		return statusErr.StatusCode == http.StatusUnauthorized || statusErr.StatusCode == http.StatusForbidden
	}
	return false
}

func isTooLargeError(err error) bool {
	_, ok := errors.AsType[connectors.TooLargeError](err)
	return ok
}

type exchangeNote struct {
	last atomic.Pointer[connectors.Failure]
}

type noteKey struct{}

func withNote(ctx context.Context) (context.Context, *exchangeNote) {
	n := &exchangeNote{}
	return context.WithValue(ctx, noteKey{}, n), n
}

func noteFrom(ctx context.Context) *exchangeNote {
	if n, ok := ctx.Value(noteKey{}).(*exchangeNote); ok {
		return n
	}
	return &exchangeNote{}
}

func (n *exchangeNote) record(refused bool, cause error) {
	if prev := n.last.Load(); cause != nil || prev == nil || prev.Cause == nil {
		n.last.Store(&connectors.Failure{Refused: refused, Cause: cause})
	}
}

func classifyError(n *exchangeNote, err error) connectors.Failure {
	if prev := n.last.Load(); prev != nil {
		return connectors.Failure{Refused: prev.Refused || isRefusedError(err), Cause: cmp.Or(prev.Cause, err)}
	}
	return connectors.Failure{Refused: isRefusedError(err), Cause: err}
}

type a2aRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
	origin  *url.URL
	body    int64
}

func (rt *a2aRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	note := noteFrom(req.Context())
	if req.URL.Scheme != rt.origin.Scheme || req.URL.Host != rt.origin.Host {
		err := fmt.Errorf("the server sent Duq to another address: %s", req.URL.Host)
		note.record(false, err)
		return nil, err
	}
	cloned := req.Clone(req.Context())
	for k, v := range rt.headers {
		cloned.Header.Set(k, v)
	}
	resp, err := rt.base.RoundTrip(cloned)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		note.record(true, fmt.Errorf("the server answered %s", resp.Status))
	}
	var mediaType string
	if parsed, _, parseErr := mime.ParseMediaType(resp.Header.Get("Content-Type")); parseErr == nil {
		mediaType = parsed
	}
	if rt.body > 0 && mediaType != "text/event-stream" {
		resp.Body = boundedBody{ReadCloser: connectors.Bounded(resp.Body, rt.body), note: note}
	}
	return resp, nil
}

type boundedBody struct {
	io.ReadCloser
	note *exchangeNote
}

func (b boundedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if isTooLargeError(err) {
		b.note.record(false, err)
	}
	return n, err
}

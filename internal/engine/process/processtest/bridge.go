package processtest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Bridge is the listener of an mcpbridge.Bridge in the test's process: it keeps the handler the bridge serves, which
// a runtime of the test reaches through it as through an http.RoundTripper.
type Bridge struct {
	mu      sync.Mutex
	handler http.Handler
}

// Listen is the bridge's mcpbridge.Listen: it keeps handler and answers at an address no network serves.
func (b *Bridge) Listen(_ context.Context, handler http.Handler) (string, func() error, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handler = handler
	return "http://bridge.test/mcp", func() error { return nil }, nil
}

// RoundTrip serves req by the kept handler.
func (b *Bridge) RoundTrip(req *http.Request) (*http.Response, error) {
	b.mu.Lock()
	handler := b.handler
	b.mu.Unlock()
	if handler == nil {
		return nil, errors.New("the bridge does not listen")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

// Connect returns the MCP session of a runtime that reaches the bridge at url and presents authorization to it.
func (b *Bridge) Connect(ctx context.Context, url, authorization string) (*mcp.ClientSession, error) {
	return mcp.NewClient(&mcp.Implementation{Name: "runtime"}, nil).Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             url,
		HTTPClient:           &http.Client{Transport: presenting{bridge: b, authorization: authorization}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
}

// Call calls the tool named name, without arguments, as a runtime that reaches the bridge at url and presents
// authorization to it, and returns the error of the call.
func (b *Bridge) Call(ctx context.Context, url, authorization, name string) error {
	session, err := b.Connect(ctx, url, authorization)
	if err != nil {
		return err
	}
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: name})
	return errors.Join(err, session.Close())
}

// presenting is the transport of a runtime that presents authorization to the bridge.
type presenting struct {
	bridge        *Bridge
	authorization string
}

func (p presenting) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", p.authorization)
	return p.bridge.RoundTrip(req)
}

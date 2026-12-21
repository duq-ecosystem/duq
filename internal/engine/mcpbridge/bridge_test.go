package mcpbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// served is a bridge whose listener is the test's process: it keeps the handler the bridge serves.
type served struct {
	*Bridge
	handler http.Handler
}

func serve(log *slog.Logger) *served {
	s := &served{}
	s.Bridge = newBridge(log, func(_ context.Context, handler http.Handler) (string, func() error, error) {
		s.handler = handler
		return "http://bridge.test/mcp", func() error { return nil }, nil
	})
	return s
}

// runtime is the transport of a runtime that presents authorization to the handler.
type runtime struct {
	handler       http.Handler
	authorization string
}

func (r runtime) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", r.authorization)
	rec := httptest.NewRecorder()
	r.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

// connect connects a runtime to the tools of the offer.
func (s *served) connect(t *testing.T, offer Offer) *mcp.ClientSession {
	t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "runtime"}, nil).Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             offer.URL,
		HTTPClient:           &http.Client{Transport: runtime{handler: s.handler, authorization: offer.Authorization}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close session: %v", err)
		}
	})
	return session
}

// offered serves the provider's tools and connects a runtime to them.
func offered(t *testing.T, log *slog.Logger, provider tools.Provider) (*served, *mcp.ClientSession) {
	t.Helper()
	s := serve(log)
	offer, err := s.Offer(t.Context(), provider)
	if err != nil {
		t.Fatal(err)
	}
	return s, s.connect(t, offer)
}

func answering(content string, isError bool) toolstest.Handler {
	return func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: content + string(args), IsError: isError}, nil
	}
}

func TestTheBridgeRefusesARequestWithoutItsBearerToken(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, nil)
	s := serve(slog.New(slog.DiscardHandler))
	offer, err := s.Offer(t.Context(), provider)
	if err != nil {
		t.Fatal(err)
	}
	token, _ := strings.CutPrefix(offer.Authorization, "Bearer ")
	for _, authorization := range []string{"", "Basic " + token, "Bearer deadbeef"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, offer.URL, nil)
		req.Header.Set("Authorization", authorization)
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("the status with %q is %d, want %d", authorization, rec.Code, http.StatusUnauthorized)
		}
	}
}

func TestTheRuntimeIsOfferedTheToolsWithTheirSchemas(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note", Description: "Read a note", InputSchema: json.RawMessage(`{"type":"object","required":["path"]}`)}, nil)
	provider.Add(tools.Tool{Name: "list_notes"}, nil)
	_, session := offered(t, slog.New(slog.DiscardHandler), provider)

	res, err := session.ListTools(t.Context(), nil)

	want := []*mcp.Tool{
		{Name: "list_notes", InputSchema: map[string]any{"type": "object"}},
		{Name: "read_note", Description: "Read a note", InputSchema: map[string]any{"type": "object", "required": []any{"path"}}},
	}
	if err != nil || !reflect.DeepEqual(res.Tools, want) {
		t.Fatalf("the runtime is offered %+v, %v; want %+v", res.Tools, err, want)
	}
}

func TestAToolWhoseSchemaIsNotAnObjectIsNotOffered(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "bad", InputSchema: json.RawMessage(`{"type":"string"}`)}, nil)
	if _, err := New(slog.New(slog.DiscardHandler)).Offer(t.Context(), provider); err == nil {
		t.Fatal("a tool whose schema is a string was offered")
	}
}

func TestTheRuntimeIsAnsweredWhatTheToolReturned(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "fail_soft"}, answering("not found ", true))
	_, session := offered(t, slog.New(slog.DiscardHandler), provider)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "fail_soft"})

	want := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "not found {}"}}, IsError: true}
	if err != nil || !reflect.DeepEqual(res, want) {
		t.Fatalf("the runtime is answered %+v, %v; want %+v", res, err, want)
	}
}

func TestTakenGivesEveryCallFollowedByItsResponse(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, answering("body:", false))
	s, session := offered(t, slog.New(slog.DiscardHandler), provider)
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_note", Arguments: map[string]any{"path": "a.md"}}); err != nil {
		t.Fatal(err)
	}

	parts, err := s.Taken()

	// The identifier of a call is the runtime's identifier of its request.
	id := "a request's identifier"
	if len(parts) > 0 && parts[0].ID != "" {
		id = parts[0].ID
	}
	want := []dialog.Part{
		{Type: dialog.ToolCall, ID: id, Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)},
		{Type: dialog.ToolResponse, ID: id, Name: "read_note", Content: `body:{"path":"a.md"}`},
	}
	if err != nil || !reflect.DeepEqual(parts, want) {
		t.Fatalf("Taken returned %+v, %v; want %+v", parts, err, want)
	}
}

func TestACallAfterTheStepIsTakenIsRefused(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, answering("", false))
	s, session := offered(t, slog.New(slog.DiscardHandler), provider)
	if _, err := s.Taken(); err != nil {
		t.Fatal(err)
	}

	_, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_note"})

	if err == nil || len(provider.Calls()) != 0 {
		t.Fatalf("a call after Taken returned %v and reached the provider %d times", err, len(provider.Calls()))
	}
}

func TestTheProvidersErrorFailsTheStepAndTheRuntimeGetsAToolError(t *testing.T) {
	t.Parallel()
	failed := errors.New("boom failed")
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "boom"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{}, failed
	})
	s, session := offered(t, slog.New(slog.DiscardHandler), provider)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "boom"})
	if err != nil || !res.IsError {
		t.Fatalf("CallTool returned %+v, %v; want a tool error", res, err)
	}
	if parts, err := s.Taken(); !errors.Is(err, failed) || parts[1].Content != "boom failed" {
		t.Fatalf("Taken returned %+v, %v; want the response %q and %v", parts, err, "boom failed", failed)
	}
}

func TestANewOfferReplacesTheTools(t *testing.T) {
	t.Parallel()
	first := toolstest.New()
	first.Add(tools.Tool{Name: "old_tool"}, nil)
	s, session := offered(t, slog.New(slog.DiscardHandler), first)
	second := toolstest.New()
	second.Add(tools.Tool{Name: "new_tool"}, nil)
	if _, err := s.Offer(t.Context(), second); err != nil {
		t.Fatal(err)
	}

	listed, err := session.ListTools(t.Context(), nil)

	if err != nil || len(listed.Tools) != 1 || listed.Tools[0].Name != "new_tool" {
		t.Fatalf("the tools after a new offer are %+v, %v; want new_tool", listed.Tools, err)
	}
}

func TestAnOfferOfNoToolsIsTheZeroOfferAndRemovesTheTools(t *testing.T) {
	t.Parallel()
	first := toolstest.New()
	first.Add(tools.Tool{Name: "old_tool"}, nil)
	s, session := offered(t, slog.New(slog.DiscardHandler), first)

	for _, provider := range []tools.Provider{nil, toolstest.New()} {
		offer, err := s.Offer(t.Context(), provider)
		if err != nil || !reflect.DeepEqual(offer, Offer{}) {
			t.Fatalf("Offer of %v returned %+v, %v; want the zero Offer", provider, offer, err)
		}
	}
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil || len(listed.Tools) != 0 {
		t.Fatalf("the tools after an offer of none are %+v, %v; want none", listed.Tools, err)
	}
}

func TestPipelineALateErrorOfAToolDoesNotFailTheNextStep(t *testing.T) {
	t.Parallel()
	var logged bytes.Buffer
	failed := errors.New("late failure")
	called, release := make(chan struct{}), make(chan struct{})
	first := toolstest.New()
	first.Add(tools.Tool{Name: "slow"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		close(called)
		<-release
		return tools.Result{}, failed
	})
	s, session := offered(t, slog.New(slog.NewTextHandler(&logged, nil)), first)
	done := make(chan error, 1)
	go func() {
		_, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "slow"})
		done <- err
	}()
	<-called
	if _, err := s.Offer(t.Context(), toolstest.New()); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	parts, err := s.Taken()

	if err != nil || parts != nil || !strings.Contains(logged.String(), "late failure") {
		t.Fatalf("the next step took %+v, %v and the log holds %q; want nothing and the late error logged", parts, err, logged.String())
	}
}

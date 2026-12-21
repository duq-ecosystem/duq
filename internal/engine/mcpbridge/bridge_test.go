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

type handlerRoundTripper struct {
	handler       http.Handler
	authorization string
}

func (rt handlerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", rt.authorization)
	rec := httptest.NewRecorder()
	rt.handler.ServeHTTP(rec, clone)
	return rec.Result(), nil
}

func connectClient(t *testing.T, b *Bridge) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint: "http://127.0.0.1/mcp",
		HTTPClient: &http.Client{
			Transport: handlerRoundTripper{handler: b.handler(), authorization: b.authorization},
		},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}
	session, err := client.Connect(t.Context(), transport, nil)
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

func TestHandlerRequiresMatchingBearerToken(t *testing.T) {
	t.Parallel()
	b := New(slog.New(slog.DiscardHandler))
	token, ok := strings.CutPrefix(b.authorization, "Bearer ")
	if !ok || len(token) != 64 {
		t.Fatalf("authorization = %q, want Bearer and 64 hex chars", b.authorization)
	}

	cases := []struct {
		name string
		auth string
	}{
		{name: "missing"},
		{name: "wrong scheme", auth: "Basic " + token},
		{name: "wrong token", auth: "Bearer deadbeef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1/mcp", nil)
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			rec := httptest.NewRecorder()
			b.handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestSetStepListsOfferedToolsAndNormalizesEmptySchema(t *testing.T) {
	t.Parallel()
	b := New(slog.New(slog.DiscardHandler))
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:        "read_note",
		Description: "Read a note",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
	}, nil)
	mem.Add(tools.Tool{
		Name:        "list_notes",
		Description: "List notes",
	}, nil)

	listed, err := b.setStep(t.Context(), mem)
	if err != nil {
		t.Fatalf("SetStep: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("listed len = %d, want 2", len(listed))
	}

	session := connectClient(t, b)
	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(res.Tools) != 2 {
		t.Fatalf("tools len = %d, want 2", len(res.Tools))
	}
	got := map[string]*mcp.Tool{}
	for _, tl := range res.Tools {
		got[tl.Name] = tl
	}
	if got["read_note"] == nil || got["read_note"].Description != "Read a note" {
		t.Fatalf("read_note = %+v", got["read_note"])
	}
	wantSchema := map[string]any{
		"type":       "object",
		"properties": map[string]any{"path": map[string]any{"type": "string"}},
		"required":   []any{"path"},
	}
	if !reflect.DeepEqual(got["read_note"].InputSchema, wantSchema) {
		t.Fatalf("read_note schema = %#v, want %#v", got["read_note"].InputSchema, wantSchema)
	}
	if !reflect.DeepEqual(got["list_notes"].InputSchema, map[string]any{"type": "object"}) {
		t.Fatalf("list_notes schema = %#v, want object schema", got["list_notes"].InputSchema)
	}
}

func TestSetStepRejectsInvalidInputSchema(t *testing.T) {
	t.Parallel()
	b := New(slog.New(slog.DiscardHandler))
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:        "bad",
		InputSchema: json.RawMessage(`{"type":"string"}`),
	}, nil)
	if _, err := b.setStep(t.Context(), mem); err == nil {
		t.Fatal("SetStep returned nil error for non-object schema")
	}
}

func TestCallToolRunsProviderRecordsPartsAndClearsStep(t *testing.T) {
	t.Parallel()
	b := New(slog.New(slog.DiscardHandler))
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:        "read_note",
		Description: "Read a note",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`),
	}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "body:" + string(args)}, nil
	})
	mem.Add(tools.Tool{
		Name:        "fail_soft",
		Description: "Return error result",
	}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "not found", IsError: true}, nil
	})
	if _, err := b.setStep(t.Context(), mem); err != nil {
		t.Fatal(err)
	}

	session := connectClient(t, b)
	res1, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "read_note",
		Arguments: map[string]any{"path": "a.md"},
	})
	if err != nil {
		t.Fatalf("CallTool read_note: %v", err)
	}
	if res1.IsError || len(res1.Content) != 1 {
		t.Fatalf("res1 = %+v", res1)
	}
	txt1, ok := res1.Content[0].(*mcp.TextContent)
	if !ok || txt1.Text != `body:{"path":"a.md"}` {
		t.Fatalf("res1 content = %#v", res1.Content)
	}

	res2, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "fail_soft"})
	if err != nil {
		t.Fatalf("CallTool fail_soft: %v", err)
	}
	if !res2.IsError || len(res2.Content) != 1 {
		t.Fatalf("res2 = %+v", res2)
	}
	txt2, ok := res2.Content[0].(*mcp.TextContent)
	if !ok || txt2.Text != "not found" {
		t.Fatalf("res2 content = %#v", res2.Content)
	}

	parts, err := b.Taken()
	if err != nil || len(parts) != 4 {
		t.Fatalf("parts len = %d, want 4: %+v", len(parts), parts)
	}
	if parts[0].Type != dialog.ToolCall || parts[0].Name != "read_note" || string(parts[0].Arguments) != `{"path":"a.md"}` || parts[0].ID == "" {
		t.Fatalf("parts[0] = %+v", parts[0])
	}
	if parts[1].Type != dialog.ToolResponse || parts[1].Name != "read_note" || parts[1].ID != parts[0].ID || parts[1].Content != `body:{"path":"a.md"}` || parts[1].IsError {
		t.Fatalf("parts[1] = %+v", parts[1])
	}
	if parts[2].Type != dialog.ToolCall || parts[2].Name != "fail_soft" || string(parts[2].Arguments) != `{}` || parts[2].ID == "" {
		t.Fatalf("parts[2] = %+v", parts[2])
	}
	if parts[3].Type != dialog.ToolResponse || parts[3].Name != "fail_soft" || parts[3].ID != parts[2].ID || parts[3].Content != "not found" || !parts[3].IsError {
		t.Fatalf("parts[3] = %+v", parts[3])
	}

	if extra, err := b.Taken(); extra != nil || err != nil {
		t.Fatalf("second Taken = %+v, %v; want nil", extra, err)
	}

	// Stray call after Taken must be refused without calling provider.
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "fail_soft"}); err == nil {
		t.Fatal("stray CallTool after Taken succeeded")
	}
	if got := len(mem.Calls()); got != 2 {
		t.Fatalf("provider calls = %d, want 2", got)
	}
}

func TestCallToolKeepsTheProvidersErrorAndGivesTheRuntimeAToolError(t *testing.T) {
	t.Parallel()
	b := New(slog.New(slog.DiscardHandler))
	failed := errors.New("boom failed")
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "boom"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{}, failed
	})
	if _, err := b.setStep(t.Context(), mem); err != nil {
		t.Fatal(err)
	}
	session := connectClient(t, b)
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "boom"})
	if err != nil || !res.IsError {
		t.Fatalf("CallTool returned %+v, %v, want a tool error", res, err)
	}
	parts, taken := b.Taken()
	if !errors.Is(taken, failed) {
		t.Fatalf("Taken returned %v, want %v", taken, failed)
	}
	if len(parts) != 2 || parts[0].Type != dialog.ToolCall || parts[1].Type != dialog.ToolResponse || !parts[1].IsError || parts[1].Content != "boom failed" {
		t.Fatalf("parts = %+v", parts)
	}
	if _, err := b.setStep(t.Context(), mem); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Taken(); err != nil {
		t.Fatalf("Taken returned %v after the next step's offer, want nil", err)
	}
}

func TestSetStepReplacesToolsAndResetsParts(t *testing.T) {
	t.Parallel()
	b := New(slog.New(slog.DiscardHandler))
	first := toolstest.New()
	first.Add(tools.Tool{Name: "old_tool"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "old"}, nil
	})
	if _, err := b.setStep(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	session := connectClient(t, b)
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "old_tool"}); err != nil {
		t.Fatal(err)
	}

	second := toolstest.New()
	second.Add(tools.Tool{Name: "new_tool"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "new"}, nil
	})
	if _, err := b.setStep(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 1 || listed.Tools[0].Name != "new_tool" {
		t.Fatalf("tools = %+v, want [new_tool]", listed.Tools)
	}
	if got, err := b.Taken(); got != nil || err != nil {
		t.Fatalf("parts after SetStep = %+v, %v; want nil", got, err)
	}

	if _, err := b.setStep(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	listed, err = session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 0 {
		t.Fatalf("tools after SetStep(nil) = %+v, want empty", listed.Tools)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close without Listen: %v", err)
	}
}

func TestOfferOfNoToolsIsTheZeroOffer(t *testing.T) {
	t.Parallel()
	b := New(slog.New(slog.DiscardHandler))
	first := toolstest.New()
	first.Add(tools.Tool{Name: "old_tool"}, nil)
	if _, err := b.setStep(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	session := connectClient(t, b)

	for _, provider := range []tools.Provider{nil, toolstest.New()} {
		offer, err := b.Offer(t.Context(), provider)
		if err != nil || !reflect.DeepEqual(offer, Offer{}) {
			t.Fatalf("Offer of %v returned %+v, %v; want the zero Offer", provider, offer, err)
		}
	}
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 0 {
		t.Fatalf("tools after an offer of none = %+v, want empty", listed.Tools)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close without an offer of tools: %v", err)
	}
}

func TestPipelineALateErrorOfAToolDoesNotFailTheNextStep(t *testing.T) {
	t.Parallel()
	var logged bytes.Buffer
	b := New(slog.New(slog.NewTextHandler(&logged, nil)))
	failed := errors.New("late failure")
	called, release := make(chan struct{}), make(chan struct{})
	first := toolstest.New()
	first.Add(tools.Tool{Name: "slow"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		close(called)
		<-release
		return tools.Result{}, failed
	})
	if _, err := b.setStep(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	session := connectClient(t, b)
	done := make(chan error, 1)
	go func() {
		_, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "slow"})
		done <- err
	}()
	<-called
	if _, err := b.setStep(t.Context(), toolstest.New()); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	parts, err := b.Taken()

	if err != nil || parts != nil {
		t.Fatalf("the next step took %+v, %v; want no parts and no error", parts, err)
	}
	if !strings.Contains(logged.String(), "late failure") {
		t.Fatalf("the log holds %q, want the late error", logged.String())
	}
}

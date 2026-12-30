package mcpbridge_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestTheLoopbackFailsWithTheErrorOfItsListen(t *testing.T) {
	t.Parallel()
	refused := errors.New("address in use")
	listen := mcpbridge.Loopback(func(context.Context, string) (net.Listener, error) { return nil, refused })
	if _, _, err := listen(t.Context(), http.NotFoundHandler()); !errors.Is(err, refused) {
		t.Errorf("Loopback(listen)(ctx, handler) = %v; want %v", err, refused)
	}
}

// resultBytes is the most bytes of a result the runtime of these tests gives the model whole.
const resultBytes = 400

// served is a bridge whose listener is the test's process.
type served struct {
	*mcpbridge.Bridge
	listener *processtest.Bridge
}

func serve(log *slog.Logger) *served {
	listener := &processtest.Bridge{}
	return &served{Bridge: mcpbridge.New(log, listener.Listen, resultBytes), listener: listener}
}

// connect connects a runtime to the tools of the offer.
func (s *served) connect(t *testing.T, offer mcpbridge.Offer) *mcp.ClientSession {
	t.Helper()
	session, err := s.listener.Connect(t.Context(), offer.URL, offer.Authorization)
	if err != nil {
		t.Fatalf("connecting the runtime to %s: %v", offer.URL, err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("closing the runtime's session: %v", err)
		}
	})
	return session
}

// taken ends the step of s, no tool of which is expected to have failed in the core, and returns its tool parts.
func taken(t *testing.T, s *served) []dialog.Part {
	t.Helper()
	parts, err := s.Taken()
	if err != nil {
		t.Fatalf("Taken() = _, %v; want no failure of the step", err)
	}
	return parts
}

// unfailed is the stop of a step no tool of which is expected to fail in the core.
func unfailed(t *testing.T) func() {
	t.Helper()
	return func() { t.Error("the step was stopped; want no failure") }
}

// offered serves the provider's tools and connects a runtime to them.
func offered(t *testing.T, log *slog.Logger, provider tools.Provider) (*served, *mcp.ClientSession) {
	t.Helper()
	return offeredTo(t, log, provider, unfailed(t))
}

// offeredTo is offered whose step stop stops.
func offeredTo(t *testing.T, log *slog.Logger, provider tools.Provider, stop func()) (*served, *mcp.ClientSession) {
	t.Helper()
	s := serve(log)
	offer, err := s.Offer(t.Context(), provider, stop)
	if err != nil {
		t.Fatalf("Offer(provider) = %v; want nil", err)
	}
	return s, s.connect(t, offer)
}

func answering(content string, isError bool) toolstest.Handler {
	return func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: content + string(args), IsError: isError}, nil
	}
}

// Pipeline: The bridge refuses a request without its bearer value.
// Pipeline: A request without the bridge's bearer value is refused.
func TestTheBridgeRefusesARequestWithoutItsBearerToken(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, nil)
	s := serve(slog.New(slog.DiscardHandler))
	offer, err := s.Offer(t.Context(), provider, unfailed(t))
	if err != nil {
		t.Fatalf("Offer(provider) = %v; want nil", err)
	}
	token, _ := strings.CutPrefix(offer.Authorization, "Bearer ")
	for _, authorization := range []string{"", "Basic " + token, "Bearer deadbeef"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, offer.URL, nil)
		req.Header.Set("Authorization", authorization)
		resp, err := s.listener.RoundTrip(req)
		if err != nil {
			t.Fatalf("RoundTrip with Authorization %q: %v", authorization, err)
		}
		if err := resp.Body.Close(); err != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("RoundTrip with Authorization %q = status %d, closing the body %v; want %d, nil", authorization, resp.StatusCode, err, http.StatusUnauthorized)
		}
	}
	if calls := provider.Calls(); len(calls) != 0 {
		t.Errorf("the refused requests called the tools %+v; want none", calls)
	}
}

// ofTheProvider returns the listed tools without the bridge's own, which must be among them once.
func ofTheProvider(t *testing.T, listed []*mcp.Tool) []*mcp.Tool {
	t.Helper()
	provided := slices.DeleteFunc(slices.Clone(listed), func(tool *mcp.Tool) bool { return tool.Name == "result_part" })
	if len(listed) != len(provided)+1 {
		t.Errorf("the listed tools hold result_part %d times; want once", len(listed)-len(provided))
	}
	return provided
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
	if err != nil {
		t.Fatalf("ListTools() = %v; want nil", err)
	}
	if got := ofTheProvider(t, res.Tools); !reflect.DeepEqual(got, want) {
		t.Errorf("ListTools() = %+v besides the bridge's own tool; want %+v", got, want)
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
		t.Errorf("CallTool(fail_soft) = %+v, %v; want %+v, nil", res, err, want)
	}
}

// Pipeline: Two tool calls never share an identifier.
func TestTakenGivesEveryCallFollowedByItsResponseUnderAnIdentifierOfItsOwn(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, answering("body:", false))
	s, session := offered(t, slog.New(slog.DiscardHandler), provider)
	for _, path := range []string{"a.md", "b.md"} {
		if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_note", Arguments: map[string]any{"path": path}}); err != nil {
			t.Fatalf("CallTool(read_note %s) = %v; want nil", path, err)
		}
	}
	first := taken(t, s)
	offer, err := s.Offer(t.Context(), provider, unfailed(t))
	if err != nil {
		t.Fatalf("Offer(provider) = %v; want nil", err)
	}
	if _, err := s.connect(t, offer).CallTool(t.Context(), &mcp.CallToolParams{Name: "read_note", Arguments: map[string]any{"path": "c.md"}}); err != nil {
		t.Fatalf("CallTool(read_note c.md) from a new session = %v; want nil", err)
	}
	second := taken(t, s)
	parts := slices.Concat(first, second)
	ids := map[string]bool{}
	for i := 0; i+1 < len(parts); i += 2 {
		call, response := parts[i], parts[i+1]
		path := []string{"a.md", "b.md", "c.md"}[i/2]
		want := []dialog.Part{
			{Type: dialog.ToolCall, ID: call.ID, Name: "read_note", Arguments: json.RawMessage(`{"path":"` + path + `"}`)},
			{Type: dialog.ToolResponse, ID: call.ID, Name: "read_note", Content: `body:{"path":"` + path + `"}`},
		}
		if call.ID == "" || ids[call.ID] || !reflect.DeepEqual([]dialog.Part{call, response}, want) {
			t.Errorf("the call %d is %+v; want %+v under an identifier of its own", i/2, []dialog.Part{call, response}, want)
		}
		ids[call.ID] = true
	}
	if len(parts) != 6 {
		t.Errorf("Taken() of the two steps = %+v; want three calls, each followed by its response", parts)
	}
}

// Pipeline: A step's tool calls run concurrently and keep call order.
func TestTwoCallsTheRuntimeMakesAtOnceRunConcurrentlyAndKeepArrivalOrder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		firstEntered := make(chan struct{})
		secondDone := make(chan struct{})
		var running, peak atomic.Int32
		provider := toolstest.New()
		provider.Add(tools.Tool{Name: "read_note"}, func(ctx context.Context, args json.RawMessage) (tools.Result, error) {
			cur := running.Add(1)
			defer running.Add(-1)
			if cur > peak.Load() {
				peak.Store(cur)
			}
			idx, ok := tools.CallIndex(ctx)
			if !ok {
				t.Error("CallIndex missing on bridge tool context")
			}
			if string(args) == `{"path":"a.md"}` {
				if idx != 0 {
					t.Errorf("a.md CallIndex = %d; want 0", idx)
				}
				close(firstEntered)
				<-secondDone
				return tools.Result{Content: "alpha"}, nil
			}
			if idx != 1 {
				t.Errorf("b.md CallIndex = %d; want 1", idx)
			}
			close(secondDone)
			return tools.Result{Content: "beta"}, nil
		})
		s, session := offered(t, slog.New(slog.DiscardHandler), provider)

		var calls sync.WaitGroup
		calls.Go(func() {
			if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_note", Arguments: map[string]any{"path": "a.md"}}); err != nil {
				t.Errorf("CallTool(a.md) = %v; want nil", err)
			}
		})
		<-firstEntered
		calls.Go(func() {
			if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_note", Arguments: map[string]any{"path": "b.md"}}); err != nil {
				t.Errorf("CallTool(b.md) = %v; want nil", err)
			}
		})
		calls.Wait()

		if peak.Load() < 2 {
			t.Errorf("peak concurrent bridge calls = %d; want at least 2", peak.Load())
		}
		parts := taken(t, s)
		if len(parts) != 4 || parts[1].Content != "alpha" || parts[3].Content != "beta" {
			t.Errorf("Taken() = %+v; want a.md (alpha) before b.md (beta)", parts)
		}
	})
}

func TestConcurrentLongResultsPaginateWithoutRace(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "big"}, func(_ context.Context, args json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: strings.Repeat(string(args)+"\n", 60)}, nil
	})
	_, session := offered(t, slog.New(slog.DiscardHandler), provider)

	var wg sync.WaitGroup
	for _, tag := range []string{"alpha", "bravo"} {
		wg.Add(1)
		go func(tag string) {
			defer wg.Done()
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "big", Arguments: map[string]any{"k": tag}})
			if err != nil || len(res.Content) == 0 {
				t.Errorf("CallTool(big %s) = %+v, %v; want paginated first part", tag, res, err)
			}
		}(tag)
	}
	wg.Wait()

	for idx := 1; idx <= 2; idx++ {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: "result_part", Arguments: map[string]any{"result": idx, "part": 2},
		})
		if err != nil || res.IsError {
			t.Errorf("CallTool(result_part %d) = %+v, %v; want second part", idx, res, err)
		}
	}
}

// Pipeline: A tool called outside a step is refused.
func TestACallAfterTheStepIsTakenIsRefused(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note"}, answering("", false))
	s, session := offered(t, slog.New(slog.DiscardHandler), provider)
	taken(t, s)

	_, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_note"})

	if err == nil || !strings.Contains(err.Error(), "no active step") || len(provider.Calls()) != 0 {
		t.Errorf("CallTool(read_note) after Taken() = %v and reached the provider %d times; want no active step and no call", err, len(provider.Calls()))
	}
}

// Pipeline: The bridge fails the step on a core error.
// Pipeline: A tool that fails in the core fails its step at once.
func TestTheProvidersErrorFailsTheStepAtOnce(t *testing.T) {
	t.Parallel()
	failed := errors.New("boom failed")
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "boom"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{}, failed
	})
	var stopped atomic.Bool
	s, session := offeredTo(t, slog.New(slog.DiscardHandler), provider, func() { stopped.Store(true) })

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "boom"})

	if err == nil || !stopped.Load() {
		t.Errorf("CallTool(boom) = %+v, %v and the step was stopped: %v; want an error of the call and the step stopped", res, err, stopped.Load())
	}
	if parts, cause := s.Taken(); parts != nil || !errors.Is(cause, failed) {
		t.Errorf("Taken() = %+v, %v; want no part of the failed call, and %v", parts, cause, failed)
	}
}

func TestANewOfferReplacesTheTools(t *testing.T) {
	t.Parallel()
	first := toolstest.New()
	first.Add(tools.Tool{Name: "old_tool"}, nil)
	s, session := offered(t, slog.New(slog.DiscardHandler), first)
	second := toolstest.New()
	second.Add(tools.Tool{Name: "new_tool"}, nil)
	if _, err := s.Offer(t.Context(), second, unfailed(t)); err != nil {
		t.Fatalf("Offer(second) = %v; want nil", err)
	}

	listed, err := session.ListTools(t.Context(), nil)

	if err != nil {
		t.Fatalf("ListTools() after a new offer = %v; want nil", err)
	}
	if want := []*mcp.Tool{{Name: "new_tool", InputSchema: map[string]any{"type": "object"}}}; !reflect.DeepEqual(ofTheProvider(t, listed.Tools), want) {
		t.Errorf("ListTools() after a new offer = %+v; want %+v and the bridge's own tool", listed.Tools, want)
	}
}

func TestAnOfferOfNoToolsIsTheZeroOfferAndRemovesTheTools(t *testing.T) {
	t.Parallel()
	first := toolstest.New()
	first.Add(tools.Tool{Name: "old_tool"}, nil)
	s, session := offered(t, slog.New(slog.DiscardHandler), first)

	for _, provider := range []tools.Provider{nil, toolstest.New()} {
		offer, err := s.Offer(t.Context(), provider, unfailed(t))
		if err != nil || !reflect.DeepEqual(offer, mcpbridge.Offer{}) {
			t.Errorf("Offer(%v) = %+v, %v; want the zero Offer, nil", provider, offer, err)
		}
	}
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("ListTools() after an offer of none = %v; want nil", err)
	}
	if len(listed.Tools) != 0 {
		t.Errorf("ListTools() after an offer of none = %+v; want none", listed.Tools)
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
	if _, err := s.Offer(t.Context(), toolstest.New(), unfailed(t)); err != nil {
		t.Fatalf("Offer(no tools) = %v; want nil", err)
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("CallTool(slow) = nil; want the error of the call")
	}

	if parts, cause := s.Taken(); parts != nil || cause != nil || !strings.Contains(logged.String(), "late failure") {
		t.Errorf("Taken() after a new offer = %+v, %v and the log holds %q; want nil, nil and the late error logged", parts, cause, logged.String())
	}
}

func TestOfferOmitsResultPartWhenAllToolsBounded(t *testing.T) {
	t.Parallel()
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "ask_agent", Bounded: true}, answering("delegated", false))
	provider.Add(tools.Tool{Name: "end_call", Bounded: true}, answering("bye", false))

	s := serve(slog.New(slog.DiscardHandler))
	offer, err := s.Offer(t.Context(), provider, unfailed(t))
	if err != nil {
		t.Fatalf("Offer() = %v; want nil", err)
	}
	if slices.ContainsFunc(offer.Tools, func(tl tools.Tool) bool { return tl.Name == "result_part" }) {
		t.Fatalf("Offer().Tools unexpectedly contains result_part: %+v", offer.Tools)
	}
	session := s.connect(t, offer)
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("ListTools() = %v; want nil", err)
	}
	for _, tl := range listed.Tools {
		if tl.Name == "result_part" {
			t.Fatalf("MCP ListTools unexpectedly contains result_part: %+v", listed.Tools)
		}
	}
}

// Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs
func TestBridgeDeliversImageBlobsToRuntimeWhileKeepingTakenCompact(t *testing.T) {
	t.Parallel()
	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0}
	pngBytes := []byte{0x89, 0x50, 0x4e}
	longText := strings.Repeat("line\n", 100)

	cases := []struct {
		name           string
		result         tools.Result
		wantMCP        []mcp.Content
		wantTakenExact string
		wantPaginated  bool
	}{
		{
			name:           "builtin_text_and_blob",
			result:         tools.Result{Content: "@e1 [button] \"Sign in\"", Blobs: []tools.Blob{{Name: "snap.jpg", MimeType: "image/jpeg", Data: jpegBytes}}},
			wantMCP:        []mcp.Content{&mcp.TextContent{Text: "@e1 [button] \"Sign in\""}, &mcp.ImageContent{MIMEType: "image/jpeg", Data: jpegBytes}},
			wantTakenExact: "@e1 [button] \"Sign in\"\n[image: image/jpeg, 4 bytes]",
		},
		{
			name:           "mcp_forwarded_already_noted",
			result:         tools.Result{Content: "hello\n[image: image/jpeg, 4 bytes]", Blobs: []tools.Blob{{MimeType: "image/jpeg", Data: jpegBytes}}},
			wantMCP:        []mcp.Content{&mcp.TextContent{Text: "hello\n[image: image/jpeg, 4 bytes]"}, &mcp.ImageContent{MIMEType: "image/jpeg", Data: jpegBytes}},
			wantTakenExact: "hello\n[image: image/jpeg, 4 bytes]",
		},
		{
			name:           "image_only_omits_empty_text",
			result:         tools.Result{Content: "", Blobs: []tools.Blob{{MimeType: "image/png", Data: pngBytes}}},
			wantMCP:        []mcp.Content{&mcp.ImageContent{MIMEType: "image/png", Data: pngBytes}},
			wantTakenExact: "[image: image/png, 3 bytes]",
		},
		{
			name:          "paginated_text_preserves_blobs",
			result:        tools.Result{Content: longText, Blobs: []tools.Blob{{MimeType: "image/jpeg", Data: jpegBytes}}},
			wantPaginated: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			provider := toolstest.New()
			provider.Add(tools.Tool{Name: "snap"}, func(context.Context, json.RawMessage) (tools.Result, error) {
				return tc.result, nil
			})
			s, session := offered(t, slog.New(slog.DiscardHandler), provider)
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "snap"})
			if err != nil {
				t.Fatalf("CallTool(snap) = %v; want nil", err)
			}
			if tc.wantPaginated {
				assertPaginatedImageResult(t, res, taken(t, s), jpegBytes)
				return
			}
			if !reflect.DeepEqual(res.Content, tc.wantMCP) {
				t.Errorf("CallTool().Content = %#v; want %#v", res.Content, tc.wantMCP)
			}
			assertCompactTakenResponse(t, taken(t, s), tc.wantTakenExact)
		})
	}
}

func assertCompactTakenResponse(t *testing.T, parts []dialog.Part, wantContent string) {
	t.Helper()
	if len(parts) != 2 || parts[1].Type != dialog.ToolResponse {
		t.Fatalf("Taken() = %+v; want [ToolCall, ToolResponse]", parts)
	}
	resp := parts[1]
	if resp.Content != wantContent || len(resp.Data) != 0 || resp.MimeType != "" {
		t.Errorf("Taken()[1] = %+v; want Content=%q with empty Data and MimeType", resp, wantContent)
	}
}

func assertPaginatedImageResult(t *testing.T, res *mcp.CallToolResult, parts []dialog.Part, jpegBytes []byte) {
	t.Helper()
	if len(res.Content) != 2 {
		t.Fatalf("CallTool().Content len = %d; want 2", len(res.Content))
	}
	txt, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(txt.Text, "[part 1 of ") {
		t.Errorf("CallTool().Content[0] = %#v; want paginated *mcp.TextContent", res.Content[0])
	}
	if !reflect.DeepEqual(res.Content[1], &mcp.ImageContent{MIMEType: "image/jpeg", Data: jpegBytes}) {
		t.Errorf("CallTool().Content[1] = %#v; want jpeg ImageContent", res.Content[1])
	}
	assertCompactTakenResponse(t, parts, txt.Text+"\n[image: image/jpeg, 4 bytes]")
}

func TestWithImageSteererDeliversBlobsOutOfBandAndFallsBackWhenDeclined(t *testing.T) {
	t.Parallel()
	jpegBytes := bytes.Repeat([]byte{0xff, 0xd8, 0xff, 0xe0}, 4096) // 16 KiB > 10,240 bytes
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "browser_snapshot"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{
			Content: "snapshot_id: s1",
			Blobs: []tools.Blob{
				{Name: "snap.jpg", MimeType: "IMAGE/JPEG; charset=binary", Data: jpegBytes},
				{Name: "notes.bin", MimeType: "application/octet-stream", Data: []byte{1, 2}},
			},
		}, nil
	})

	if got := mcpbridge.WithImageSteerer(nil, func(context.Context, string, []tools.Blob) bool { return true }); got != nil {
		t.Fatalf("WithImageSteerer(nil, fn) = %v; want nil", got)
	}
	if got := mcpbridge.WithImageSteerer(provider, nil); got != provider {
		t.Fatalf("WithImageSteerer(provider, nil) = %v; want original provider", got)
	}

	t.Run("steered_omits_mcp_image_content", func(t *testing.T) {
		t.Parallel()
		var steeredTool string
		var steeredBlobs []tools.Blob
		wrapped := mcpbridge.WithImageSteerer(provider, func(_ context.Context, tool string, blobs []tools.Blob) bool {
			steeredTool = tool
			steeredBlobs = blobs
			return true
		})
		s, session := offered(t, slog.New(slog.DiscardHandler), wrapped)
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "browser_snapshot"})
		if err != nil {
			t.Fatalf("CallTool() = %v; want nil", err)
		}
		wantJournal := "snapshot_id: s1\n[image: IMAGE/JPEG; charset=binary, 16384 bytes]\n[image: application/octet-stream, 2 bytes]"
		wantMCP := []mcp.Content{&mcp.TextContent{Text: wantJournal}}
		if !reflect.DeepEqual(res.Content, wantMCP) {
			t.Errorf("CallTool().Content = %#v; want %#v", res.Content, wantMCP)
		}
		if steeredTool != "browser_snapshot" || len(steeredBlobs) != 1 || steeredBlobs[0].MimeType != "image/jpeg" || !bytes.Equal(steeredBlobs[0].Data, jpegBytes) {
			t.Errorf("steered (%q, %+v); want browser_snapshot with 1 image/jpeg blob", steeredTool, steeredBlobs)
		}
		assertCompactTakenResponse(t, taken(t, s), wantJournal)
	})

	t.Run("declined_falls_back_to_mcp_image_content", func(t *testing.T) {
		t.Parallel()
		wrapped := mcpbridge.WithImageSteerer(provider, func(context.Context, string, []tools.Blob) bool {
			return false
		})
		s, session := offered(t, slog.New(slog.DiscardHandler), wrapped)
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "browser_snapshot"})
		if err != nil {
			t.Fatalf("CallTool() = %v; want nil", err)
		}
		if len(res.Content) != 2 {
			t.Fatalf("CallTool().Content len = %d; want 2 (TextContent + ImageContent)", len(res.Content))
		}
		if img, ok := res.Content[1].(*mcp.ImageContent); !ok || img.MIMEType != "image/jpeg" || !bytes.Equal(img.Data, jpegBytes) {
			t.Errorf("CallTool().Content[1] = %#v; want fallback *mcp.ImageContent", res.Content[1])
		}
		_ = taken(t, s)
	})
}

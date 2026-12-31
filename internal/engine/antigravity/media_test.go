package antigravity

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// Pipeline: Antigravity engine sends ACP image and resource blocks
func TestPipelineAntigravityEngineSendsACPImageAndResourceBlocks(t *testing.T) {
	t.Parallel()

	img := []byte{0x89, 0x50, 0x4e, 0x47}
	pdf := []byte("%PDF-1.7")
	aud := []byte("OggS")
	vid := []byte("ftyp")
	rt := &acpAgent{
		updates: []acp.SessionUpdate{
			acp.UpdateAgentMessageText("analyzed"),
		},
		response: acp.PromptResponse{
			StopReason: acp.StopReasonEndTurn,
			Usage:      promptUsage,
		},
	}
	eng, _ := served(t, rt)
	reply, err := eng.Step(t.Context(), engine.Request{
		System: "sys",
		Messages: []dialog.Message{{
			Role: dialog.User,
			Parts: []dialog.Part{
				{Type: dialog.Text, Content: "inspect"},
				{Type: dialog.Blob, Name: "img.png", MimeType: "image/png", Data: img},
				{Type: dialog.Blob, Name: "doc.pdf", MimeType: "application/pdf", Data: pdf},
				{Type: dialog.Blob, Name: "clip.ogg", MimeType: "audio/ogg", Data: aud},
				{Type: dialog.Blob, Name: "clip.mp4", MimeType: "video/mp4", Data: vid},
			},
		}},
	})
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	if reply.Message.Text() != "analyzed" {
		t.Fatalf("reply = %q, want analyzed", reply.Message.Text())
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if len(rt.prompts) != 1 || len(rt.prompts[0]) != 5 {
		t.Fatalf("prompts = %+v, want 1 prompt with 5 blocks", rt.prompts)
	}
	if rt.prompts[0][0].Text == nil || !strings.HasPrefix(rt.prompts[0][0].Text.Text, "inspect") {
		t.Fatalf("block[0] = %+v, want text starting with 'inspect'", rt.prompts[0][0])
	}
	if rt.prompts[0][1].Image == nil || rt.prompts[0][1].Image.Data != base64.StdEncoding.EncodeToString(img) {
		t.Fatalf("block[1] = %+v, want image block", rt.prompts[0][1])
	}
	if rt.prompts[0][2].Resource == nil || rt.prompts[0][2].Resource.Resource.BlobResourceContents == nil ||
		rt.prompts[0][2].Resource.Resource.BlobResourceContents.Blob != base64.StdEncoding.EncodeToString(pdf) {
		t.Fatalf("block[2] = %+v, want PDF resource block", rt.prompts[0][2])
	}
	if rt.prompts[0][3].Resource == nil || rt.prompts[0][3].Resource.Resource.BlobResourceContents == nil ||
		rt.prompts[0][3].Resource.Resource.BlobResourceContents.Blob != base64.StdEncoding.EncodeToString(aud) {
		t.Fatalf("block[3] = %+v, want audio resource block", rt.prompts[0][3])
	}
	if rt.prompts[0][4].Resource == nil || rt.prompts[0][4].Resource.Resource.BlobResourceContents == nil ||
		rt.prompts[0][4].Resource.Resource.BlobResourceContents.Blob != base64.StdEncoding.EncodeToString(vid) {
		t.Fatalf("block[4] = %+v, want video resource block", rt.prompts[0][4])
	}
}

func TestAntigravitySteersToolResultImageBlobsAndPreservesJoinedAndUsage(t *testing.T) {
	t.Parallel()

	jpegBytes := bytes.Repeat([]byte{0xff, 0xd8, 0xff, 0xe0}, 8192) // 32 KiB > resultBytes (10,240)
	firstUsage := acp.Usage{InputTokens: 1500, OutputTokens: 40, CachedReadTokens: acp.Ptr[int64](500)}
	finalUsage := acp.Usage{InputTokens: 2100, OutputTokens: 65, CachedReadTokens: acp.Ptr[int64](1800)}

	firstMeta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": firstUsage}})
	if err != nil {
		t.Fatal(err)
	}
	finalMeta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": finalUsage}})
	if err != nil {
		t.Fatal(err)
	}

	prompt1Done := make(chan struct{})
	prompt2Arrived := make(chan struct{})
	toolErrCh := make(chan error, 1)
	var gotMCPResult *mcp.CallToolResult

	var a *acpAgent
	a = &acpAgent{prompt: func(ctx context.Context, n int, req acp.PromptRequest) (acp.PromptResponse, error) {
		uCtx := context.WithoutCancel(ctx)
		switch n {
		case 0:
			if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
				SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("Let me inspect."),
			}); err != nil {
				return acp.PromptResponse{}, err
			}
			if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
				SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: firstMeta}},
			}); err != nil {
				return acp.PromptResponse{}, err
			}
			allowed, err := a.ask(uCtx, req.SessionId, "mcp_duq_browser_snapshot")
			if err != nil || !allowed {
				return acp.PromptResponse{}, fmt.Errorf("permission = (%t, %w)", allowed, err)
			}
			go func() {
				res, callErr := callAgentMCPTool(uCtx, a, "browser_snapshot", map[string]any{"vision": true})
				gotMCPResult = res
				toolErrCh <- callErr
			}()
			// Wait for prompt 1 (steered tool image) to arrive, then replace prompt 0 immediately while MCP tool is in flight.
			<-prompt1Done
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &firstUsage}, nil
		case 1:
			close(prompt1Done)
			<-prompt2Arrived
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &firstUsage}, nil
		case 2:
			close(prompt2Arrived)
			if err := <-toolErrCh; err != nil {
				return acp.PromptResponse{}, err
			}
			if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
				SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("Red, Green, Blue."),
			}); err != nil {
				return acp.PromptResponse{}, err
			}
			if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
				SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: finalMeta}},
			}); err != nil {
				return acp.PromptResponse{}, err
			}
			return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &finalUsage}, nil
		default:
			return acp.PromptResponse{}, fmt.Errorf("unexpected prompt %d", n)
		}
	}}

	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "browser_snapshot", Description: "Capture browser snapshot"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{
			Content: "snapshot_id: s1",
			Blobs:   []tools.Blob{{Name: "snapshot.jpg", MimeType: "image/jpeg", Data: jpegBytes}},
		}, nil
	})

	eng, _ := served(t, a)
	joining := make(chan dialog.Message, 1)
	go func() {
		<-prompt1Done
		joining <- dialog.TextMessage(dialog.User, "owner follow-up")
	}()

	req := conversation
	req.Tools = provider
	req.Joining = joining
	reply, err := eng.Step(t.Context(), req)
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}

	if reply.Joined != 1 {
		t.Errorf("reply.Joined = %d; want 1 (only owner joining message counted, not steered tool image)", reply.Joined)
	}
	wantUsage := dialog.Usage{InputTokens: 7900, OutputTokens: 145, CacheReadInputTokens: 2800}
	if reply.Usage != wantUsage {
		t.Errorf("reply.Usage = %+v; want %+v", reply.Usage, wantUsage)
	}
	if reply.Message.Text() != "Red, Green, Blue." {
		t.Errorf("reply.Message.Text() = %q; want %q", reply.Message.Text(), "Red, Green, Blue.")
	}
	wantNote := "snapshot_id: s1\n[image: image/jpeg, 32768 bytes]"
	if len(reply.Message.Parts) != 3 || reply.Message.Parts[1].Type != dialog.ToolResponse || reply.Message.Parts[1].Content != wantNote {
		t.Errorf("reply.Message.Parts = %+v; want [ToolCall, ToolResponse(%q), Text]", reply.Message.Parts, wantNote)
	}
	if gotMCPResult == nil || !reflect.DeepEqual(gotMCPResult.Content, []mcp.Content{&mcp.TextContent{Text: wantNote}}) {
		t.Errorf("MCP CallToolResult = %#v; want text-only %q without offloaded ImageContent", gotMCPResult, wantNote)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.prompts) != 3 {
		t.Fatalf("len(a.prompts) = %d; want 3 (initial, steered tool image, owner joining)", len(a.prompts))
	}
	wantSteered := []acp.ContentBlock{
		acp.TextBlock("[tool image from browser_snapshot]"),
		acp.ImageBlock(base64.StdEncoding.EncodeToString(jpegBytes), "image/jpeg"),
	}
	if !reflect.DeepEqual(a.prompts[1], wantSteered) {
		t.Errorf("steered prompt[1] = %+v; want [TextBlock, ImageBlock]", a.prompts[1])
	}
	if !reflect.DeepEqual(a.prompts[2], []acp.ContentBlock{acp.TextBlock("owner follow-up")}) {
		t.Errorf("joining prompt[2] = %+v; want owner follow-up", a.prompts[2])
	}
}

func TestAntigravityToolResultImageBlobsFallBackWhenUnsteeredOrRefused(t *testing.T) {
	t.Parallel()

	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x01, 0x02}
	turnMeta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": *promptUsage}})
	if err != nil {
		t.Fatal(err)
	}

	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "browser_snapshot"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{
			Content: "snapshot_id: s1",
			Blobs:   []tools.Blob{{Name: "snapshot.jpg", MimeType: "image/jpeg", Data: jpegBytes}},
		}, nil
	})

	t.Run("unsteered_runtime_version", func(t *testing.T) {
		t.Parallel()
		var gotMCP *mcp.CallToolResult
		var a *acpAgent
		a = &acpAgent{
			version: "1.5.30",
			prompt: func(ctx context.Context, _ int, req acp.PromptRequest) (acp.PromptResponse, error) {
				allowed, err := a.ask(ctx, req.SessionId, "mcp_duq_browser_snapshot")
				if err != nil || !allowed {
					return acp.PromptResponse{}, fmt.Errorf("ask = (%t, %w)", allowed, err)
				}
				gotMCP, err = callAgentMCPTool(ctx, a, "browser_snapshot", nil)
				if err != nil {
					return acp.PromptResponse{}, err
				}
				if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("fallback ok"),
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: turnMeta}},
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}, nil
			},
		}
		eng, _ := served(t, a)
		req := conversation
		req.Tools = provider
		reply, err := eng.Step(t.Context(), req)
		if err != nil || reply.Message.Text() != "fallback ok" || reply.Joined != 0 {
			t.Fatalf("Step() = (%+v, %v); want fallback ok, Joined=0", reply, err)
		}
		if gotMCP == nil || len(gotMCP.Content) != 2 {
			t.Fatalf("MCP CallToolResult = %#v; want fallback [TextContent, ImageContent]", gotMCP)
		}
	})

	t.Run("steered_prompt_refused", func(t *testing.T) {
		t.Parallel()
		var gotMCP *mcp.CallToolResult
		var a *acpAgent
		a = &acpAgent{
			prompt: func(ctx context.Context, n int, req acp.PromptRequest) (acp.PromptResponse, error) {
				uCtx := context.WithoutCancel(ctx)
				if n == 1 {
					return acp.PromptResponse{}, acp.NewRequestError(-32603, "waiting for permission answer", nil)
				}
				allowed, err := a.ask(uCtx, req.SessionId, "mcp_duq_browser_snapshot")
				if err != nil || !allowed {
					return acp.PromptResponse{}, fmt.Errorf("ask = (%t, %w)", allowed, err)
				}
				gotMCP, err = callAgentMCPTool(uCtx, a, "browser_snapshot", nil)
				if err != nil {
					return acp.PromptResponse{}, err
				}
				if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.UpdateAgentMessageText("recovered after refusal"),
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				if err := a.conn.SessionUpdate(uCtx, acp.SessionNotification{
					SessionId: req.SessionId, Update: acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: turnMeta}},
				}); err != nil {
					return acp.PromptResponse{}, err
				}
				return acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}, nil
			},
		}
		eng, _ := served(t, a)
		req := conversation
		req.Tools = provider
		reply, err := eng.Step(t.Context(), req)
		if err != nil || reply.Message.Text() != "recovered after refusal" || reply.Joined != 0 {
			t.Fatalf("Step() = (%+v, %v); want recovered after refusal, Joined=0", reply, err)
		}
		if gotMCP == nil || len(gotMCP.Content) != 2 {
			t.Fatalf("MCP CallToolResult = %#v; want fallback [TextContent, ImageContent]", gotMCP)
		}
	})
}

func callAgentMCPTool(ctx context.Context, a *acpAgent, name string, args map[string]any) (*mcp.CallToolResult, error) {
	a.mu.Lock()
	servers := a.servers[len(a.servers)-1]
	a.mu.Unlock()
	server := servers[0].Http
	session, err := a.bridge.Connect(ctx, server.Url, server.Headers[0].Value)
	if err != nil {
		return nil, err
	}
	res, callErr := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	return res, errors.Join(callErr, session.Close())
}

package native_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// Pipeline: Native engine encodes image and text file parts
func TestPipelineNativeEngineEncodesImageAndTextFileParts(t *testing.T) {
	t.Parallel()

	p := &provider{
		bodies: []string{
			"data: {\"choices\":[{\"delta\":{\"content\":\"seen\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2}}\n\ndata: [DONE]\n\n",
		},
	}
	imgBytes := []byte{0x89, 0x50, 0x4e, 0x47}
	reply, err := step(t, p, engine.Request{
		System: "sys",
		Messages: []dialog.Message{{
			Role: dialog.User,
			Parts: []dialog.Part{
				{Type: dialog.Text, Content: "check these"},
				{Type: dialog.Blob, Name: "pic.png", MimeType: "image/png", Data: imgBytes},
				{Type: dialog.Blob, Name: "main.go", MimeType: "text/plain", Data: []byte("package main")},
			},
		}},
	})
	if err != nil {
		t.Fatalf("step() error = %v", err)
	}
	if reply.Message.Text() != "seen" {
		t.Fatalf("reply = %q, want seen", reply.Message.Text())
	}
	body := string(p.requests[0])
	wantURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imgBytes)
	if !strings.Contains(body, `"type":"image_url"`) || !strings.Contains(body, wantURI) {
		t.Fatalf("request body missing image_url: %s", body)
	}
	if !strings.Contains(body, "[attached file: main.go (text/plain, 12 bytes)]") || !strings.Contains(body, "package main") {
		t.Fatalf("request body missing inline text file: %s", body)
	}
}

// Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs
func TestNativeEngineAppendsEphemeralUserImageMessageAfterToolResults(t *testing.T) {
	t.Parallel()

	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0}
	wantB64 := base64.StdEncoding.EncodeToString(jpegBytes)
	wantURI := "data:image/jpeg;base64," + wantB64

	p := &provider{
		bodies: []string{
			stream(
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_snap","type":"function","function":{"name":"browser_snapshot","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
				used,
			),
			stream(answered("clicked", "stop"), used),
			stream(answered("done", "stop"), used),
		},
	}
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "browser_snapshot"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{
			Content: `@e1 [button] "Sign in"`,
			Blobs: []tools.Blob{
				{Name: "snap.jpg", MimeType: "image/jpeg", Data: jpegBytes},
				{Name: "raw.bin", MimeType: "application/octet-stream", Data: []byte{1, 2}},
			},
		}, nil
	})

	turn1User := dialog.TextMessage(dialog.User, "snap the page")
	reply, err := step(t, p, engine.Request{
		System:   "sys",
		Messages: []dialog.Message{turn1User},
		Tools:    mem,
	})
	if err != nil {
		t.Fatalf("Turn 1 Step() error = %v", err)
	}
	if len(p.requests) != 2 {
		t.Fatalf("Turn 1 sent %d requests; want 2", len(p.requests))
	}

	assertToolResultAndEphemeralUserImage(t, p.requests[1], wantURI)
	assertSnapshotReplyMessage(t, reply.Message, wantB64)

	_, err = step(t, p, engine.Request{
		System:   "sys",
		Messages: []dialog.Message{turn1User, reply.Message, dialog.TextMessage(dialog.User, "next")},
		Tools:    mem,
	})
	if err != nil {
		t.Fatalf("Turn 2 Step() error = %v", err)
	}
	if len(p.requests) != 3 {
		t.Fatalf("Turn 2 sent %d requests; want 3", len(p.requests))
	}
	turn2Body := string(p.requests[2])
	if strings.Contains(turn2Body, `"image_url"`) || strings.Contains(turn2Body, wantB64) {
		t.Fatalf("Turn 2 replayed ephemeral screenshot in request: %s", turn2Body)
	}
}

func assertToolResultAndEphemeralUserImage(t *testing.T, rawReq []byte, wantURI string) {
	t.Helper()
	msgs := sentMessages(t, rawReq)
	if len(msgs) != 5 {
		t.Fatalf("Round 2 messages len = %d, want 5: %#v", len(msgs), msgs)
	}
	toolMsg := msgs[3]
	if toolMsg["role"] != "tool" || toolMsg["tool_call_id"] != "call_snap" {
		t.Fatalf("msgs[3] = %#v; want tool call_snap", toolMsg)
	}
	toolContent, ok := toolMsg["content"].(string)
	if !ok {
		t.Fatalf("tool message content type = %T, want string: %#v", toolMsg["content"], toolMsg["content"])
	}
	if toolContent != `@e1 [button] "Sign in"` {
		t.Fatalf("tool message content = %q, want %q", toolContent, `@e1 [button] "Sign in"`)
	}
	if strings.Contains(toolContent, "data:image/jpeg;base64") {
		t.Fatalf("tool message content unexpectedly contains base64 image: %q", toolContent)
	}

	userMsg := msgs[4]
	if userMsg["role"] != "user" {
		t.Fatalf("msgs[4] role = %v, want user: %#v", userMsg["role"], userMsg)
	}
	wantParts := []any{
		map[string]any{"type": "text", "text": "[tool image from browser_snapshot (call call_snap)]"},
		map[string]any{"type": "image_url", "image_url": map[string]any{"url": wantURI}},
	}
	if !reflect.DeepEqual(userMsg["content"], wantParts) {
		t.Fatalf("ephemeral user message content = %#v; want %#v", userMsg["content"], wantParts)
	}
}

func assertSnapshotReplyMessage(t *testing.T, msg dialog.Message, wantB64 string) {
	t.Helper()
	wantParts := []dialog.Part{
		{Type: dialog.ToolCall, ID: "call_snap", Name: "browser_snapshot", Arguments: json.RawMessage("{}")},
		{
			Type:    dialog.ToolResponse,
			ID:      "call_snap",
			Name:    "browser_snapshot",
			Content: "@e1 [button] \"Sign in\"\n[image: image/jpeg, 4 bytes]\n[image: application/octet-stream, 2 bytes]",
		},
		{Type: dialog.Text, Content: "clicked"},
	}
	if !reflect.DeepEqual(msg.Parts, wantParts) {
		t.Fatalf("reply.Message.Parts = %#v; want %#v", msg.Parts, wantParts)
	}
	for _, part := range msg.Parts {
		if len(part.Data) != 0 {
			t.Fatalf("reply.Message part %+v has non-empty Data (%d bytes)", part, len(part.Data))
		}
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("json.Marshal(reply.Message) error = %v", err)
	}
	if strings.Contains(string(raw), wantB64) || strings.Contains(string(raw), "data:image/jpeg;base64") {
		t.Fatalf("reply.Message JSON unexpectedly contains base64 image data: %s", raw)
	}
}

// Pipeline: Native engine marks HTTP 400 or 422 media rejections as ErrMediaUnsupported
func TestPipelineNativeEngineMarksHTTP400Or422MediaRejectionsAsErrMediaUnsupported(t *testing.T) {
	t.Parallel()

	imgPart := dialog.Part{Type: dialog.Blob, Name: "snap.jpg", MimeType: "image/jpeg", Data: []byte{0xff, 0xd8, 0xff}}
	pdfPart := dialog.Part{Type: dialog.Blob, Name: "doc.pdf", MimeType: "application/pdf", Data: []byte("%PDF-1.4")}

	for _, tc := range []struct {
		name      string
		status    int
		msg       dialog.Message
		body      string
		wantMedia bool
		wantText  string
	}{
		{
			name:      "image_400",
			status:    http.StatusBadRequest,
			msg:       dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "look"}, imgPart}},
			body:      `{"error":{"message":"unknown variant image_url"}}`,
			wantMedia: true,
			wantText:  "the model provider answered 400: unknown variant image_url",
		},
		{
			name:      "pdf_415",
			status:    http.StatusUnsupportedMediaType,
			msg:       dialog.Message{Role: dialog.User, Parts: []dialog.Part{pdfPart}},
			body:      `{"error":{"message":"unsupported media type"}}`,
			wantMedia: true,
			wantText:  "the model provider answered 415: unsupported media type",
		},
		{
			name:      "text_only_400",
			status:    http.StatusBadRequest,
			msg:       dialog.TextMessage(dialog.User, "plain text"),
			body:      `{"error":{"message":"invalid parameter"}}`,
			wantMedia: false,
			wantText:  "the model provider answered 400: invalid parameter",
		},
		{
			name:      "image_500",
			status:    http.StatusInternalServerError,
			msg:       dialog.Message{Role: dialog.User, Parts: []dialog.Part{imgPart}},
			body:      `{"error":{"message":"internal error"}}`,
			wantMedia: false,
			wantText:  "the model provider answered 500: internal error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := step(t, &provider{status: tc.status, bodies: []string{tc.body}}, engine.Request{
				System:   "sys",
				Messages: []dialog.Message{tc.msg},
			})
			if err == nil || err.Error() != tc.wantText {
				t.Fatalf("Step() error = %v, want %q", err, tc.wantText)
			}
			if got := errors.Is(err, engine.ErrMediaUnsupported); got != tc.wantMedia {
				t.Fatalf("errors.Is(%v, ErrMediaUnsupported) = %t, want %t", err, got, tc.wantMedia)
			}
		})
	}

	// Tool-returned JPEG blob rejected on round 2 with HTTP 422 also matches ErrMediaUnsupported.
	mem := toolstest.New()
	mem.Add(tools.Tool{Name: "browser_snapshot"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{
			Content: `@e1 [button] "Go"`,
			Blobs:   []tools.Blob{{Name: "snap.jpg", MimeType: "image/jpeg", Data: []byte{0xff, 0xd8, 0xff}}},
		}, nil
	})
	p := &provider{
		statuses: []int{http.StatusOK, http.StatusUnprocessableEntity},
		bodies: []string{
			stream(
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"browser_snapshot","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
				used,
			),
			`{"error":{"message":"multimodal input is not supported"}}`,
		},
	}
	_, err := step(t, p, engine.Request{
		System:   "sys",
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "snap")},
		Tools:    mem,
	})
	if !errors.Is(err, engine.ErrMediaUnsupported) {
		t.Fatalf("round-2 tool image 422 error = %v, want errors.Is(_, ErrMediaUnsupported)", err)
	}
	if want := "the model provider answered 422: multimodal input is not supported"; err.Error() != want {
		t.Fatalf("round-2 error text = %q, want %q", err.Error(), want)
	}
}

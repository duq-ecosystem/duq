package native_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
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

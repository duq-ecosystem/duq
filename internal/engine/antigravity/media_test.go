package antigravity

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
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

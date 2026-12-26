package transcript_test

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
)

func TestPromptAndBlobsWithAttachments(t *testing.T) {
	t.Parallel()

	req := engine.Request{
		Messages: []dialog.Message{
			{
				Role: dialog.User,
				Parts: []dialog.Part{
					{Type: dialog.Text, Content: "old photo"},
					{Type: dialog.Blob, Name: "old.jpg", MimeType: "image/jpeg", Data: []byte("old-bytes")},
				},
			},
			dialog.TextMessage(dialog.Assistant, "got it"),
			{
				Role: dialog.User,
				Parts: []dialog.Part{
					{Type: dialog.Text, Content: "new files"},
					{Type: dialog.Blob, Name: "new.png", MimeType: "image/png", Data: []byte("png")},
					{Type: dialog.Blob, Name: "code.txt", MimeType: "text/plain", Data: []byte("hello")},
				},
			},
		},
	}

	got := transcript.Prompt(req, true)
	if !strings.Contains(got, `<attachment name="old.jpg" mime_type="image/jpeg" bytes="9"/>`) {
		t.Fatalf("history missing compact attachment tag: %s", got)
	}
	if strings.Contains(got, "old-bytes") {
		t.Fatalf("history leaked raw blob bytes: %s", got)
	}
	if !strings.Contains(got, "[attached file: code.txt (text/plain, 5 bytes)]\nhello") {
		t.Fatalf("current prompt missing inline text file: %s", got)
	}
	blobs := transcript.Blobs(req)
	if len(blobs) != 1 || blobs[0].Name != "new.png" {
		t.Fatalf("Blobs() = %+v, want only new.png", blobs)
	}
}

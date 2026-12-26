package dialog_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

func TestBlobHelpers(t *testing.T) {
	t.Parallel()

	img := dialog.Part{Type: dialog.Blob, Name: "photo.jpg", MimeType: "image/jpeg", Data: []byte{0xff, 0xd8}}
	pdf := dialog.Part{Type: dialog.Blob, Name: "doc.pdf", MimeType: "application/pdf", Data: []byte("%PDF")}
	txt := dialog.Part{Type: dialog.Blob, Name: "a.json", MimeType: "application/json", Data: []byte(`{"a":1}`)}
	bin := dialog.Part{Type: dialog.Blob, Name: "a.bin", MimeType: "application/octet-stream", Data: []byte{0, 1, 2}}

	if !img.IsImage() || img.IsPDF() || img.IsTextFile() {
		t.Fatalf("unexpected classification for img: %+v", img)
	}
	if !pdf.IsPDF() || pdf.IsImage() || pdf.IsTextFile() {
		t.Fatalf("unexpected classification for pdf: %+v", pdf)
	}
	if !txt.IsTextFile() || txt.IsImage() || txt.IsPDF() {
		t.Fatalf("unexpected classification for txt: %+v", txt)
	}
	if bin.IsTextFile() || bin.IsImage() || bin.IsPDF() {
		t.Fatalf("unexpected classification for bin: %+v", bin)
	}

	msg := dialog.Message{Role: dialog.User, Parts: []dialog.Part{img, txt}}
	if !msg.HasBlobs() || len(msg.Blobs()) != 2 {
		t.Fatalf("HasBlobs/Blobs mismatch")
	}
	if got := msg.BlobSummary(); got != "[photo] [file: a.json]" {
		t.Fatalf("BlobSummary() = %q", got)
	}
}

package dialog

import "testing"

func TestBlobHelpers(t *testing.T) {
	t.Parallel()

	img := Part{Type: Blob, Name: "photo.jpg", MimeType: "image/jpeg", Data: []byte{0xff, 0xd8}}
	pdf := Part{Type: Blob, Name: "doc.pdf", MimeType: "application/pdf", Data: []byte("%PDF")}
	txt := Part{Type: Blob, Name: "a.json", MimeType: "application/json", Data: []byte(`{"a":1}`)}
	aud := Part{Type: Blob, Name: "clip.ogg", MimeType: "audio/ogg", Data: []byte("ogg")}
	vid := Part{Type: Blob, Name: "clip.mp4", MimeType: "video/mp4", Data: []byte("mp4")}
	bin := Part{Type: Blob, Name: "a.bin", MimeType: "application/octet-stream", Data: []byte{0, 1, 2}}

	if !img.IsImage() || img.IsPDF() || img.IsTextFile() || img.IsAudio() || img.IsVideo() {
		t.Fatalf("unexpected classification for img: %+v", img)
	}
	if !pdf.IsPDF() || pdf.IsImage() || pdf.IsTextFile() {
		t.Fatalf("unexpected classification for pdf: %+v", pdf)
	}
	if !aud.IsAudio() || aud.IsVideo() || aud.IsImage() {
		t.Fatalf("unexpected classification for aud: %+v", aud)
	}
	if !vid.IsVideo() || vid.IsAudio() || vid.IsImage() {
		t.Fatalf("unexpected classification for vid: %+v", vid)
	}
	if !txt.IsTextFile() || txt.IsImage() || txt.IsPDF() {
		t.Fatalf("unexpected classification for txt: %+v", txt)
	}
	if bin.IsTextFile() || bin.IsImage() || bin.IsPDF() {
		t.Fatalf("unexpected classification for bin: %+v", bin)
	}

	msg := Message{Role: User, Parts: []Part{img, txt}}
	if !msg.HasBlobs() || len(msg.Blobs()) != 2 {
		t.Fatalf("HasBlobs/Blobs mismatch")
	}
	if got := msg.BlobSummary(); got != "[photo] [file: a.json]" {
		t.Fatalf("BlobSummary() = %q", got)
	}
}

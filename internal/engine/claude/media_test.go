package claude

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Pipeline: Claude engine sends image and document blocks
func TestPipelineClaudeEngineSendsImageAndDocumentBlocks(t *testing.T) {
	t.Parallel()

	var stdin safeBuffer
	e := newEngine(adapter.Config{
		Model: "model", Timeout: time.Minute, Log: slog.New(slog.DiscardHandler), Credentials: enginetest.Kept("tok"),
		Place: adapter.Place{Command: "/runtime/claude", Dir: t.TempDir()},
	}, (&processtest.Bridge{}).Listen)
	e.Start = processtest.Spawn(func(_, _ []string) *process.Process {
		proc, out := processtest.Awaiting(e.Config.Log, &stdin)
		go writeLines(out, []string{
			`{"type":"user","isReplay":true,"message":{"role":"user","content":[{"type":"text","text":"x"},{"type":"image"},{"type":"document"}]}}`,
			begun, done, counted, ended,
		})
		return proc
	})
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	img := []byte{0xff, 0xd8, 0xff}
	pdf := []byte("%PDF-1.4")
	reply, err := e.Step(t.Context(), engine.Request{
		System: "sys",
		Messages: []dialog.Message{{
			Role: dialog.User,
			Parts: []dialog.Part{
				{Type: dialog.Text, Content: "read these"},
				{Type: dialog.Blob, Name: "a.jpg", MimeType: "image/jpeg", Data: img},
				{Type: dialog.Blob, Name: "b.pdf", MimeType: "application/pdf", Data: pdf},
			},
		}},
	})
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	if reply.Message.Text() != "done" {
		t.Fatalf("reply = %q, want done", reply.Message.Text())
	}
	if err := e.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	sent := stdin.String()
	if !strings.Contains(sent, `"type":"image"`) || !strings.Contains(sent, base64.StdEncoding.EncodeToString(img)) {
		t.Fatalf("stdin missing image block: %s", sent)
	}
	if !strings.Contains(sent, `"type":"document"`) || !strings.Contains(sent, base64.StdEncoding.EncodeToString(pdf)) {
		t.Fatalf("stdin missing document block: %s", sent)
	}
}

package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Pipeline: Remote engine round-trips blob parts
func TestPipelineRemoteEngineRoundTripsBlobParts(t *testing.T) {
	t.Parallel()
	var received dialog.Part
	srv := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		for _, p := range req.Messages[0].Parts {
			if p.Type == dialog.Blob {
				received = p
			}
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
	})

	c := client(t, srv)
	want := []byte{0xff, 0xd8, 0xff, 0xe0, 0x01, 0x02}
	_, err := c.Step(t.Context(), engine.Request{
		System: "sys",
		Messages: []dialog.Message{{
			Role: dialog.User,
			Parts: []dialog.Part{
				{Type: dialog.Text, Content: "describe"},
				{Type: dialog.Blob, Name: "photo.jpg", MimeType: "image/jpeg", Data: want},
			},
		}},
	})
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	if received.Type != dialog.Blob || received.Name != "photo.jpg" || received.MimeType != "image/jpeg" || !bytes.Equal(received.Data, want) {
		t.Fatalf("received blob = %+v", received)
	}
}

// Pipeline: MCP client, remote engine, mcpbridge, and native engine deliver tool result image blobs
func TestRemoteEngineRoundTripsToolResultImageBlobs(t *testing.T) {
	t.Parallel()
	wantRes := tools.Result{
		Content: "snapshot",
		Blobs: []tools.Blob{{
			Name:     "snap.jpg",
			MimeType: "image/jpeg",
			Data:     []byte{0xff, 0xd8, 0xff, 0xd9},
		}},
	}
	var gotRes tools.Result
	var callErr error
	srv := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		gotRes, callErr = req.Tools.Call(ctx, "snap", json.RawMessage("{}"))
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
	})

	c := client(t, srv)
	_, err := c.Step(t.Context(), engine.Request{
		System:   "sys",
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "take snap")},
		Tools: tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
			return []tools.Tool{{
				Name: "snap",
				Call: func(context.Context, json.RawMessage) (tools.Result, error) {
					return wantRes, nil
				},
			}}, nil
		}),
	})
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	if callErr != nil {
		t.Fatalf("Tools.Call() error = %v", callErr)
	}
	if !gotRes.Equal(wantRes) {
		t.Fatalf("Tools.Call() = %+v; want %+v", gotRes, wantRes)
	}
}

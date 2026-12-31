package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestTraceSlogHandler(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	h := traceSlogHandler{next: base}
	if h.Enabled(t.Context(), slog.LevelDebug) || !h.Enabled(t.Context(), slog.LevelInfo) {
		t.Fatal("Enabled did not delegate to wrapped handler")
	}

	log := slog.New(h)
	log.InfoContext(t.Context(), "plain")
	var plain map[string]any
	if err := json.Unmarshal(buf.Bytes(), &plain); err != nil {
		t.Fatal(err)
	}
	if _, ok := plain["trace_id"]; ok {
		t.Fatalf("plain log unexpectedly included trace_id: %v", plain)
	}

	buf.Reset()
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10},
		SpanID:     trace.SpanID{0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18},
		TraceFlags: trace.FlagsSampled,
	})
	ctx := trace.ContextWithSpanContext(t.Context(), sc)
	log.With("k", "v").InfoContext(ctx, "traced")
	var traced map[string]any
	if err := json.Unmarshal(buf.Bytes(), &traced); err != nil {
		t.Fatal(err)
	}
	if traced["trace_id"] != sc.TraceID().String() || traced["span_id"] != sc.SpanID().String() || traced["k"] != "v" {
		t.Fatalf("traced log = %v, want trace_id=%s span_id=%s k=v", traced, sc.TraceID(), sc.SpanID())
	}

	buf.Reset()
	slog.New(h.WithGroup("g")).InfoContext(ctx, "grouped", "x", 1)
	var grouped map[string]any
	if err := json.Unmarshal(buf.Bytes(), &grouped); err != nil {
		t.Fatal(err)
	}
	gMap, ok := grouped["g"].(map[string]any)
	if !ok || gMap["trace_id"] != sc.TraceID().String() || gMap["span_id"] != sc.SpanID().String() {
		t.Fatalf("grouped log = %v, want g.trace_id/span_id", grouped)
	}
}

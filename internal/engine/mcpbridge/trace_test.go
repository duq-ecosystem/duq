package mcpbridge_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

type spanCaptureHandler struct {
	got trace.SpanContext
}

func (h *spanCaptureHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *spanCaptureHandler) Handle(ctx context.Context, _ slog.Record) error {
	h.got = trace.SpanContextFromContext(ctx)
	return nil
}
func (h *spanCaptureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *spanCaptureHandler) WithGroup(string) slog.Handler      { return h }

// Pipeline: W3C traceparent correlates core, gRPC peers, mcpbridge tools, and slog records
func TestBridgePropagatesMetaTraceparentAndFallsBackToStepSpan(t *testing.T) {
	t.Parallel()
	stepSC := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x01},
		SpanID:     trace.SpanID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08},
		TraceFlags: trace.FlagsSampled,
	})
	metaTraceID := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	metaSpanID := "bbbbbbbbbbbbbbbb"
	metaTP := "00-" + metaTraceID + "-" + metaSpanID + "-01"

	cases := []struct {
		name      string
		stepSC    trace.SpanContext
		meta      mcp.Meta
		wantValid bool
		wantTID   string
		wantSID   string
	}{
		{
			name:      "meta_traceparent_takes_precedence",
			stepSC:    stepSC,
			meta:      mcp.Meta{"traceparent": metaTP},
			wantValid: true,
			wantTID:   metaTraceID,
			wantSID:   metaSpanID,
		},
		{
			name:      "missing_meta_falls_back_to_step_span",
			stepSC:    stepSC,
			wantValid: true,
			wantTID:   stepSC.TraceID().String(),
			wantSID:   stepSC.SpanID().String(),
		},
		{
			name:      "invalid_meta_falls_back_to_step_span",
			stepSC:    stepSC,
			meta:      mcp.Meta{"traceparent": "invalid"},
			wantValid: true,
			wantTID:   stepSC.TraceID().String(),
			wantSID:   stepSC.SpanID().String(),
		},
		{
			name:      "non_string_meta_falls_back_to_step_span",
			stepSC:    stepSC,
			meta:      mcp.Meta{"traceparent": 123},
			wantValid: true,
			wantTID:   stepSC.TraceID().String(),
			wantSID:   stepSC.SpanID().String(),
		},
		{
			name:      "no_meta_and_no_step_span",
			wantValid: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var gotSC trace.SpanContext
			provider := toolstest.New()
			provider.Add(tools.Tool{Name: "probe"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
				gotSC = trace.SpanContextFromContext(ctx)
				return tools.Result{Content: "ok"}, nil
			})
			s := serve(slog.New(slog.DiscardHandler))
			stepCtx := t.Context()
			if tc.stepSC.IsValid() {
				stepCtx = trace.ContextWithSpanContext(stepCtx, tc.stepSC)
			}
			offer, err := s.Offer(stepCtx, provider, unfailed(t))
			if err != nil {
				t.Fatalf("Offer() = %v", err)
			}
			session := s.connect(t, offer)
			if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "probe", Meta: tc.meta}); err != nil {
				t.Fatalf("CallTool() = %v", err)
			}
			if gotSC.IsValid() != tc.wantValid {
				t.Fatalf("gotSC.IsValid() = %v, want %v (%v)", gotSC.IsValid(), tc.wantValid, gotSC)
			}
			if tc.wantValid && (gotSC.TraceID().String() != tc.wantTID || gotSC.SpanID().String() != tc.wantSID) {
				t.Fatalf("got trace=%s span=%s, want trace=%s span=%s", gotSC.TraceID(), gotSC.SpanID(), tc.wantTID, tc.wantSID)
			}
			_ = taken(t, s)
		})
	}
}

func TestBridgeLogsLateToolErrorWithTraceContext(t *testing.T) {
	t.Parallel()
	stepSC := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0xaa, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f},
		SpanID:     trace.SpanID{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80},
		TraceFlags: trace.FlagsSampled,
	})
	handler := &spanCaptureHandler{}
	called, release := make(chan struct{}), make(chan struct{})
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "slow"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		close(called)
		<-release
		return tools.Result{}, errors.New("late failure")
	})
	s := serve(slog.New(handler))
	offer, err := s.Offer(trace.ContextWithSpanContext(t.Context(), stepSC), provider, unfailed(t))
	if err != nil {
		t.Fatalf("Offer() = %v", err)
	}
	session := s.connect(t, offer)
	done := make(chan error, 1)
	go func() {
		_, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "slow"})
		done <- err
	}()
	<-called
	if _, err := s.Offer(t.Context(), toolstest.New(), unfailed(t)); err != nil {
		t.Fatalf("Offer(empty) = %v", err)
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("expected late call error")
	}
	if !handler.got.IsValid() || handler.got.TraceID() != stepSC.TraceID() || handler.got.SpanID() != stepSC.SpanID() {
		t.Fatalf("late error log span context = %+v, want %+v", handler.got, stepSC)
	}
}

func TestBridgePassesTraceContextToImageSteerer(t *testing.T) {
	t.Parallel()
	stepSC := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x33, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f},
		SpanID:     trace.SpanID{0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28},
		TraceFlags: trace.FlagsSampled,
	})
	metaTID := "cccccccccccccccccccccccccccccccc"
	metaSID := "dddddddddddddddd"
	var steeredSC trace.SpanContext
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "snap"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{
			Content: "ok",
			Blobs:   []tools.Blob{{Name: "s.png", MimeType: "image/png", Data: []byte{0x89, 0x50, 0x4e}}},
		}, nil
	})
	steered := mcpbridge.WithImageSteerer(provider, func(ctx context.Context, _ string, _ []tools.Blob) bool {
		steeredSC = trace.SpanContextFromContext(ctx)
		return true
	})
	s := serve(slog.New(slog.DiscardHandler))
	offer, err := s.Offer(trace.ContextWithSpanContext(t.Context(), stepSC), steered, unfailed(t))
	if err != nil {
		t.Fatalf("Offer() = %v", err)
	}
	session := s.connect(t, offer)
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "snap",
		Meta: mcp.Meta{"traceparent": "00-" + metaTID + "-" + metaSID + "-01"},
	}); err != nil {
		t.Fatalf("CallTool() = %v", err)
	}
	if !steeredSC.IsValid() || steeredSC.TraceID().String() != metaTID || steeredSC.SpanID().String() != metaSID {
		t.Fatalf("steered span context = %+v, want trace=%s span=%s", steeredSC, metaTID, metaSID)
	}
	_ = taken(t, s)
}

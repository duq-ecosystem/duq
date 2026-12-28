package telemetry

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// WrapSlogHandler wraps h so log records emitted under an active OpenTelemetry span include trace_id and span_id.
func WrapSlogHandler(h slog.Handler) slog.Handler {
	if h == nil {
		return nil
	}
	return traceSlogHandler{next: h}
}

type traceSlogHandler struct {
	next slog.Handler
}

func (h traceSlogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h traceSlogHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r = r.Clone()
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.next.Handle(ctx, r)
}

func (h traceSlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return traceSlogHandler{next: h.next.WithAttrs(attrs)}
}

func (h traceSlogHandler) WithGroup(name string) slog.Handler {
	return traceSlogHandler{next: h.next.WithGroup(name)}
}

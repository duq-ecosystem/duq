package telemetry

import (
	"context"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	opInvokeAgent = "invoke_agent"
	opChat        = "chat"
	opExecuteTool = "execute_tool"
)

type taskContextKey struct{}
type turnContextKey struct{}

// WithTask returns a context tagged with the model invocation task label (for example: "turn", "compaction", "ui_task",
// "talk", "approval_notice", or "eval"). Blank values leave ctx unchanged.
func WithTask(ctx context.Context, task string) context.Context {
	task = strings.TrimSpace(task)
	if task == "" {
		return ctx
	}
	return context.WithValue(ctx, taskContextKey{}, task)
}

func taskFromContext(ctx context.Context) string {
	v, ok := ctx.Value(taskContextKey{}).(string)
	if !ok {
		return ""
	}
	return v
}

// WithTurn returns a context tagged with the durable journal turn sequence number. Non-positive values leave ctx unchanged.
func WithTurn(ctx context.Context, turn int64) context.Context {
	if turn <= 0 {
		return ctx
	}
	return context.WithValue(ctx, turnContextKey{}, turn)
}

func turnFromContext(ctx context.Context) int64 {
	v, ok := ctx.Value(turnContextKey{}).(int64)
	if !ok || v <= 0 {
		return 0
	}
	return v
}

// StartTurn starts a root duq.turn span carrying gen_ai.operation.name="invoke_agent" and turn metadata, returning the
// child context (also carrying WithTurn) and a completion callback.
func (c *Collector) StartTurn(ctx context.Context, turn int64, kind, ch string) (context.Context, func(error)) {
	if c == nil {
		return ctx, func(error) {}
	}
	ctx = WithTurn(ctx, turn)
	attrs := make([]attribute.KeyValue, 0, 4)
	attrs = append(attrs, attribute.String("gen_ai.operation.name", opInvokeAgent))
	if turn > 0 {
		attrs = append(attrs, attribute.Int64("duq.turn", turn))
	}
	if kind = strings.TrimSpace(kind); kind != "" {
		attrs = append(attrs, attribute.String("duq.turn.kind", kind))
	}
	if ch = strings.TrimSpace(ch); ch != "" {
		attrs = append(attrs, attribute.String("duq.channel", ch))
	}
	spanCtx, span := c.tracer.Start(ctx, "duq.turn", trace.WithAttributes(attrs...))
	return spanCtx, func(err error) {
		if err != nil {
			if ctx.Err() != nil {
				span.SetAttributes(attribute.Bool("duq.canceled", true))
			} else {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
			}
		}
		span.End()
	}
}

// TraceparentFromContext serializes the active span context in W3C traceparent format, or returns "" if none is valid.
func TraceparentFromContext(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	return carrier.Get("traceparent")
}

// ContextWithTraceparent extracts a W3C traceparent header into ctx. Blank or invalid headers leave ctx unchanged.
func ContextWithTraceparent(ctx context.Context, traceparent string) context.Context {
	tp := strings.TrimSpace(traceparent)
	if tp == "" {
		return ctx
	}
	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": tp})
}

func appendTurnAttr(ctx context.Context, attrs []attribute.KeyValue) []attribute.KeyValue {
	if turn := turnFromContext(ctx); turn > 0 {
		return append(attrs, attribute.Int64("duq.turn", turn))
	}
	return attrs
}

// isShellTool reports whether name is a shell execution tool whose leading line carries exit_code=<n>.
func isShellTool(name string) bool {
	switch name {
	case "bash", "node_exec", "host_exec":
		return true
	default:
		return false
	}
}

// parseExitCode extracts the integer code from a leading "exit_code=<n>" header line produced by shell tools.
func parseExitCode(content string) (int, bool) {
	first, _, _ := strings.Cut(content, "\n")
	first = strings.TrimSpace(first)
	rest, ok := strings.CutPrefix(first, "exit_code=")
	if !ok {
		return 0, false
	}
	tok, _, _ := strings.Cut(rest, " ")
	code, err := strconv.Atoi(tok)
	if err != nil {
		return 0, false
	}
	return code, true
}

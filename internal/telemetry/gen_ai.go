package telemetry

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/tools"
)

const (
	// TaskTurn tags primary conversation turns in telemetry_usage.
	TaskTurn = "turn"
	// TaskCompaction tags context compaction model calls in telemetry_usage.
	TaskCompaction = "compaction"
	// TaskUITask tags delegated browser/desktop UI executor model calls in telemetry_usage.
	TaskUITask = "ui_task"
	// TaskTalk tags live voice talker model calls in telemetry_usage.
	TaskTalk = "talk"
	// TaskApprovalNotice tags spoken approval announcement calls in telemetry_usage.
	TaskApprovalNotice = "approval_notice"

	opInvokeAgent = "invoke_agent"
	opChat        = "chat"
	opExecuteTool = "execute_tool"
)

// VoiceStageEvent describes one voice pipeline stage timing or outcome reported by duq-voice.
type VoiceStageEvent struct {
	Name       string
	DurationMs int64
	OK         bool
	UnixMs     int64
	Attributes map[string]string
}

type taskContextKey struct{}
type turnContextKey struct{}
type turnKindContextKey struct{}
type activeToolSpanKey struct{}

type activeToolSpan struct {
	name string
	span trace.Span
}

func withTurnKind(ctx context.Context, kind string) context.Context {
	if kind == "" {
		return ctx
	}
	return context.WithValue(ctx, turnKindContextKey{}, kind)
}

func turnKindFromContext(ctx context.Context) string {
	v, ok := ctx.Value(turnKindContextKey{}).(string)
	if !ok {
		return ""
	}
	return v
}

func withActiveToolSpan(ctx context.Context, name string, span trace.Span) context.Context {
	return context.WithValue(ctx, activeToolSpanKey{}, activeToolSpan{name: name, span: span})
}

func activeToolSpanFromContext(ctx context.Context) (activeToolSpan, bool) {
	v, ok := ctx.Value(activeToolSpanKey{}).(activeToolSpan)
	return v, ok
}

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
	kind = strings.TrimSpace(kind)
	ctx = withTurnKind(WithTurn(ctx, turn), kind)
	attrs := make([]attribute.KeyValue, 0, 4)
	attrs = append(attrs, attribute.String("gen_ai.operation.name", opInvokeAgent))
	if turn > 0 {
		attrs = append(attrs, attribute.Int64("duq.turn", turn))
	}
	if kind != "" {
		attrs = append(attrs, attribute.String("duq.turn.kind", kind))
	}
	if ch = strings.TrimSpace(ch); ch != "" {
		attrs = append(attrs, attribute.String("duq.channel", ch))
	}
	spanCtx, span := c.tracer.Start(ctx, "duq.turn", trace.WithAttributes(attrs...))
	return spanCtx, func(err error) {
		finishSpan(ctx, span, err)
	}
}

// StartVoiceTurn extracts traceparent when valid (continuing its trace_id) or starts a new root voice turn span.
func (c *Collector) StartVoiceTurn(ctx context.Context, node, turnID, traceparent string) (context.Context, func(error)) {
	if c == nil {
		return ctx, func(error) {}
	}
	ctx = ContextWithTraceparent(ctx, traceparent)
	attrs := appendTurnAttr(ctx, []attribute.KeyValue{
		attribute.String("gen_ai.operation.name", opInvokeAgent),
	})
	if node = strings.TrimSpace(node); node != "" {
		attrs = append(attrs, attribute.String("duq.node.name", node))
	}
	if turnID = strings.TrimSpace(turnID); turnID != "" {
		attrs = append(attrs, attribute.String("duq.voice.turn_id", turnID))
	}
	spanCtx, span := c.tracer.Start(ctx, "duq.voice.turn", trace.WithAttributes(attrs...))
	return spanCtx, func(err error) {
		finishSpan(ctx, span, err)
	}
}

func finishSpan(ctx context.Context, span trace.Span, err error) {
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			span.SetAttributes(attribute.Bool("duq.canceled", true))
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
	}
	span.End()
}

// RecordUIStep enriches an active matching duq.tool.call span with bounded duq.ui.args and duq.ui.result attributes, or
// emits one completed duq.tool.call span ending at now with start = now - dur when no matching tool span is active.
// MaskingSpanProcessor redacts secrets, base64 payloads, and oversized attribute values before export.
func (c *Collector) RecordUIStep(ctx context.Context, action, argsSummary, resultSummary string, dur time.Duration, ok bool) {
	if c == nil {
		return
	}
	if active, hasActive := activeToolSpanFromContext(ctx); hasActive &&
		active.name == action &&
		active.span.SpanContext().SpanID() == trace.SpanFromContext(ctx).SpanContext().SpanID() {
		active.span.SetAttributes(
			attribute.String("duq.ui.args", argsSummary),
			attribute.String("duq.ui.result", resultSummary),
		)
		return
	}
	dur = max(dur, 0)
	end := c.now().UTC()
	start := end.Add(-dur)
	durMs := dur.Milliseconds()
	group, hasGroup := tools.GroupOf(action)
	if !hasGroup {
		group = "core"
	}
	metricAttrs := appendTurnAttr(ctx, []attribute.KeyValue{
		attribute.String("gen_ai.operation.name", opExecuteTool),
		attribute.String("gen_ai.tool.name", action),
		attribute.String("duq.tool.group", group),
	})
	spanAttrs := append(slices.Clone(metricAttrs),
		attribute.String("duq.ui.args", argsSummary),
		attribute.String("duq.ui.result", resultSummary),
	)
	spanCtx, span := c.tracer.Start(ctx, "duq.tool.call", trace.WithTimestamp(start), trace.WithAttributes(spanAttrs...))
	incCounter(spanCtx, c.toolCalls, metric.WithAttributes(metricAttrs...))
	recordHistogram(spanCtx, c.toolDuration, durMs, metric.WithAttributes(metricAttrs...))
	if ok {
		span.SetStatus(codes.Ok, "")
	} else {
		msg := cmp.Or(strings.TrimSpace(resultSummary), "ui step failed")
		span.SetStatus(codes.Error, msg)
		incCounter(spanCtx, c.toolErrors, metric.WithAttributes(metricAttrs...))
	}
	c.recordToolLive(action, durMs, !ok)
	span.End(trace.WithTimestamp(end))
}

// RecordVoiceEvents emits one completed child duq.voice.<name> span per reported voice pipeline stage.
func (c *Collector) RecordVoiceEvents(ctx context.Context, node, turnID string, events []VoiceStageEvent) {
	if c == nil || len(events) == 0 {
		return
	}
	node = strings.TrimSpace(node)
	turnID = strings.TrimSpace(turnID)
	for _, ev := range events {
		c.recordVoiceEvent(ctx, node, turnID, ev)
	}
}

func (c *Collector) recordVoiceEvent(ctx context.Context, node, turnID string, ev VoiceStageEvent) {
	name := strings.TrimSpace(ev.Name)
	if name == "" {
		return
	}
	end := c.now().UTC()
	if ev.UnixMs > 0 {
		end = time.UnixMilli(ev.UnixMs).UTC()
	}
	dur := time.Duration(max(ev.DurationMs, 0)) * time.Millisecond
	start := end.Add(-dur)
	if epoch := time.UnixMilli(0).UTC(); start.Before(epoch) {
		start = epoch
	}
	attrs := make([]attribute.KeyValue, 0, len(ev.Attributes)+2)
	if node != "" {
		attrs = append(attrs, attribute.String("duq.node.name", node))
	}
	if turnID != "" {
		attrs = append(attrs, attribute.String("duq.voice.turn_id", turnID))
	}
	for _, k := range slices.Sorted(maps.Keys(ev.Attributes)) {
		if k == "" || k == "duq.node.name" || k == "duq.voice.turn_id" {
			continue
		}
		attrs = append(attrs, attribute.String(k, ev.Attributes[k]))
	}
	_, span := c.tracer.Start(ctx, "duq.voice."+name, trace.WithTimestamp(start), trace.WithAttributes(attrs...))
	if ev.OK {
		span.SetStatus(codes.Ok, "")
	} else {
		span.SetStatus(codes.Error, cmp.Or(strings.TrimSpace(ev.Attributes["error"]), name+" failed"))
	}
	span.End(trace.WithTimestamp(end))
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

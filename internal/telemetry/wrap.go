package telemetry

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/felixge/httpsnoop"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// WrapEngine wraps inner so every Step records an OpenTelemetry span, exact usage row, optional metrics, and latency.
func (c *Collector) WrapEngine(engineName, modelName, level string, inner engine.Engine) engine.Engine {
	if c == nil || inner == nil {
		return inner
	}
	return &tracedEngine{
		collector:  c,
		engineName: engineName,
		modelName:  modelName,
		level:      cmp.Or(level, "default"),
		inner:      inner,
	}
}

type tracedEngine struct {
	collector  *Collector
	engineName string
	modelName  string
	level      string
	inner      engine.Engine
}

func (e *tracedEngine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	if isObservationSuppressed(ctx) || isObservationRequest(req) {
		ctx = withObservationSuppressed(ctx)
	}
	if isTokenWatchdogSuppressed(ctx, req) {
		ctx = withTurnKind(ctx, "notice")
	}
	task := cmp.Or(taskFromContext(ctx), TaskTurn)
	turn := turnFromContext(ctx)
	attrs := appendTurnAttr(ctx, []attribute.KeyValue{
		attribute.String("gen_ai.operation.name", opChat),
		attribute.String("gen_ai.system", e.engineName),
		attribute.String("gen_ai.request.model", e.modelName),
		attribute.String("duq.model.level", e.level),
		attribute.String("duq.task", task),
	})
	spanCtx, span := e.collector.tracer.Start(ctx, "duq.engine.step", trace.WithAttributes(attrs...))
	defer span.End()

	start := e.collector.now().UTC()
	reply, err := e.inner.Step(spanCtx, req)
	durMs := max(e.collector.now().UTC().Sub(start).Milliseconds(), 0)

	u := normalizeRecordedUsage(reply.Usage, err)
	status, errMsg, isOpErr := e.recordEngineOutcome(spanCtx, ctx, span, attrs, u, durMs, err)
	e.collector.recordEngineLive(e.engineName, e.level, durMs, isOpErr)
	e.collector.enqueueEngineUsage(span, start, turn, task, e.engineName, e.modelName, e.level, u, durMs, status, errMsg)
	return reply, err
}

func normalizeRecordedUsage(u dialog.Usage, err error) dialog.Usage {
	if err != nil && u.UsageState == "" &&
		u.InputTokens == 0 && u.OutputTokens == 0 &&
		u.CacheReadInputTokens == 0 && u.CacheCreationInputTokens == 0 &&
		u.ReasoningOutputTokens == 0 {
		u.UsageState = dialog.UsageUnavailable
	}
	return u
}

func (e *tracedEngine) recordEngineOutcome(spanCtx, callerCtx context.Context, span trace.Span, attrs []attribute.KeyValue, u dialog.Usage, durMs int64, err error) (status, errMsg string, isOpErr bool) {
	incCounter(spanCtx, e.collector.engineSteps, metric.WithAttributes(attrs...))
	recordHistogram(spanCtx, e.collector.engineDuration, durMs, metric.WithAttributes(attrs...))
	if u.Reported() {
		e.collector.addTokensMetric(spanCtx, e.engineName, e.level, u.InputTokens, u.OutputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens, u.ReasoningOutputTokens)
	}
	var spanAttrs []attribute.KeyValue
	if u.Reported() {
		spanAttrs = []attribute.KeyValue{
			attribute.Int64("gen_ai.usage.input_tokens", u.InputTokens),
			attribute.Int64("gen_ai.usage.output_tokens", u.OutputTokens),
			attribute.Int64("duq.usage.cache_read_input_tokens", u.CacheReadInputTokens),
			attribute.Int64("duq.usage.cache_creation_input_tokens", u.CacheCreationInputTokens),
			attribute.Int64("duq.usage.reasoning_output_tokens", u.ReasoningOutputTokens),
		}
	} else {
		spanAttrs = []attribute.KeyValue{attribute.String("duq.usage.state", u.UsageState)}
	}
	span.SetAttributes(spanAttrs...)
	if u.Reported() && turnKindFromContext(spanCtx) != "notice" {
		if alert, fn, fired := e.collector.observeStepTokens(spanCtx, e.engineName, e.level, u.InputTokens, u.OutputTokens, u.CacheReadInputTokens); fired {
			span.SetAttributes(attribute.Int64("duq.token_alert.multiplier", alert.Multiplier))
			if fn != nil {
				fn(spanCtx, alert)
			}
		}
	}
	if err == nil {
		return "ok", "", false
	}
	errMsg = truncateUTF8(scrubString(err.Error()), maxAttrValueBytes)
	if callerCtx.Err() != nil {
		span.SetAttributes(attribute.Bool("duq.canceled", true))
		return "canceled", errMsg, false
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	incCounter(spanCtx, e.collector.engineErrors, metric.WithAttributes(attrs...))
	if e.level != "default" {
		e.collector.emitFailureAlert(spanCtx, span, "engine", e.engineName+"/"+e.level, 1, err.Error())
	}
	return "error", errMsg, true
}

func (c *Collector) enqueueEngineUsage(span trace.Span, at time.Time, turn int64, task, engineName, modelName, level string, u dialog.Usage, durMs int64, status, errMsg string) {
	if c.batch == nil {
		return
	}
	if !u.Reported() {
		u = dialog.Usage{UsageState: dialog.UsageUnavailable}
	}
	sc := span.SpanContext()
	c.batch.EnqueueUsage(UsageRecord{
		At:                  at,
		TraceID:             sc.TraceID().String(),
		SpanID:              sc.SpanID().String(),
		Turn:                turn,
		Task:                task,
		Engine:              engineName,
		Model:               modelName,
		Level:               level,
		InputTokens:         u.InputTokens,
		OutputTokens:        u.OutputTokens,
		CacheReadTokens:     u.CacheReadInputTokens,
		CacheCreationTokens: u.CacheCreationInputTokens,
		ReasoningTokens:     u.ReasoningOutputTokens,
		UsageState:          u.UsageState,
		DurationMs:          durMs,
		Status:              status,
		Error:               errMsg,
	})
}

func (e *tracedEngine) Close() error { return e.inner.Close() }

// WrapSource wraps inner so every tool Call records an OpenTelemetry span and execution metrics.
func (c *Collector) WrapSource(inner tools.Source) tools.Source {
	if c == nil || inner == nil {
		return inner
	}
	return &tracedSource{collector: c, inner: inner}
}

// WrapTool wraps a single tool so its Call records an OpenTelemetry span and execution metrics.
func (c *Collector) WrapTool(t tools.Tool) tools.Tool {
	if c == nil || t.Call == nil {
		return t
	}
	group, ok := tools.GroupOf(t.Name)
	if !ok {
		group = "core"
	}
	t.Call = c.wrapToolCall(t.Name, group, false, t.Call)
	return t
}

// WrapDiscoveryTool wraps a discovery meta-tool (such as "tool_call") so it emits a duq.tool.call span while
// suppressing duplicate failureWatchdog alerts and tool error counters already emitted by delegated wrapped tools.
func (c *Collector) WrapDiscoveryTool(name string, t tools.Tool) tools.Tool {
	if c == nil || t.Call == nil {
		return t
	}
	group, ok := tools.GroupOf(name)
	if !ok {
		group = "core"
	}
	t.Call = c.wrapToolCall(name, group, true, t.Call)
	return t
}

type tracedSource struct {
	collector *Collector
	inner     tools.Source
}

func (s *tracedSource) List(ctx context.Context) ([]tools.Tool, error) {
	list, err := s.inner.List(ctx)
	if err != nil {
		return nil, err
	}
	return s.wrapTools(list), nil
}

func (s *tracedSource) Groups(ctx context.Context) ([]tools.Group, error) {
	groups, err := s.inner.Groups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]tools.Group, len(groups))
	for i, g := range groups {
		if g.Held != nil {
			g.Held = s.wrapTools(g.Held)
		}
		if g.Read != nil {
			read := g.Read
			g.Read = func(ctx context.Context) ([]tools.Tool, string, error) {
				list, refused, err := read(ctx)
				if err != nil || refused != "" {
					return list, refused, err
				}
				return s.wrapTools(list), "", nil
			}
		}
		out[i] = g
	}
	return out, nil
}

func (s *tracedSource) wrapTools(list []tools.Tool) []tools.Tool {
	out := make([]tools.Tool, len(list))
	for i, t := range list {
		out[i] = s.collector.WrapTool(t)
	}
	return out
}

func (c *Collector) wrapToolCall(name, group string, isDiscoveryWrapper bool, fn func(context.Context, json.RawMessage) (tools.Result, error)) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, args json.RawMessage) (tools.Result, error) {
		attrs := appendTurnAttr(ctx, []attribute.KeyValue{
			attribute.String("gen_ai.operation.name", opExecuteTool),
			attribute.String("gen_ai.tool.name", name),
			attribute.String("duq.tool.group", group),
		})
		if isDiscoveryWrapper {
			attrs = append(attrs, attribute.String("duq.discovery_wrapper", "true"))
		}
		spanCtx, span := c.tracer.Start(ctx, "duq.tool.call", trace.WithAttributes(attrs...))
		defer span.End()
		if !isDiscoveryWrapper {
			spanCtx = withActiveToolSpan(spanCtx, name, span)
		}

		start := c.now()
		res, err := fn(spanCtx, args)
		durMs := max(c.now().Sub(start).Milliseconds(), 0)

		if !isDiscoveryWrapper && isShellTool(name) {
			if code, ok := parseExitCode(res.Content); ok {
				span.SetAttributes(attribute.Int("duq.tool.exit_code", code))
			}
		}
		incCounter(spanCtx, c.toolCalls, metric.WithAttributes(attrs...))
		recordHistogram(spanCtx, c.toolDuration, durMs, metric.WithAttributes(attrs...))
		isOpErr := c.recordToolOutcome(spanCtx, ctx, span, attrs, name, isDiscoveryWrapper, res, err)
		// Keep latency visible for discovery wrappers without double-counting delegated tool errors.
		c.recordToolLive(name, durMs, isOpErr && !isDiscoveryWrapper)
		return res, err
	}
}

func (c *Collector) recordToolOutcome(spanCtx, callerCtx context.Context, span trace.Span, attrs []attribute.KeyValue, name string, isDiscoveryWrapper bool, res tools.Result, err error) bool {
	isOpErr := (err != nil && callerCtx.Err() == nil) || res.IsError
	if isOpErr {
		msg := res.Content
		if err != nil {
			span.RecordError(err)
			msg = err.Error()
		}
		span.SetStatus(codes.Error, msg)
		if !isDiscoveryWrapper {
			incCounter(spanCtx, c.toolErrors, metric.WithAttributes(attrs...))
			c.emitFailureAlert(spanCtx, span, "tool", name, 0, msg)
		}
		return true
	}
	if err != nil && callerCtx.Err() != nil {
		span.SetAttributes(attribute.Bool("duq.canceled", true))
	}
	return false
}

// WrapSpeech wraps inner so speech operations record OpenTelemetry spans and metrics.
func (c *Collector) WrapSpeech(inner speech.Speech) speech.Speech {
	if c == nil || inner == nil {
		return inner
	}
	return &tracedSpeech{collector: c, inner: inner}
}

type tracedSpeech struct {
	collector *Collector
	inner     speech.Speech
}

func (s *tracedSpeech) Transcribe(ctx context.Context, audio []byte, mimeType string) (string, error) {
	return traceSpeechCall(ctx, s.collector, "transcribe", attribute.String("duq.speech.mime", mimeType), func(c context.Context) (string, error) {
		return s.inner.Transcribe(c, audio, mimeType)
	})
}

func (s *tracedSpeech) Synthesize(ctx context.Context, text, format string) ([]byte, error) {
	return traceSpeechCall(ctx, s.collector, "synthesize", attribute.String("duq.speech.format", format), func(c context.Context) ([]byte, error) {
		return s.inner.Synthesize(c, text, format)
	})
}

func (s *tracedSpeech) Converse(ctx context.Context, node, prompt string) (bool, error) {
	return traceSpeechCall(ctx, s.collector, "converse", attribute.String("duq.node.name", node), func(c context.Context) (bool, error) {
		return s.inner.Converse(c, node, prompt)
	})
}

func (s *tracedSpeech) Call(ctx context.Context, node, prompt, reason string, timeout time.Duration) (speech.CallResult, error) {
	return traceSpeechCall(ctx, s.collector, "call", attribute.String("duq.node.name", node), func(c context.Context) (speech.CallResult, error) {
		return s.inner.Call(c, node, prompt, reason, timeout)
	})
}

func (s *tracedSpeech) ExtractVoiceprint(ctx context.Context, audio []byte, mimeType, node string) ([]float32, uint32, error) {
	type res struct {
		emb []float32
		dur uint32
	}
	out, err := traceSpeechCall(ctx, s.collector, "extract_voiceprint", attribute.String("duq.node.name", node), func(c context.Context) (res, error) {
		emb, dur, err := s.inner.ExtractVoiceprint(c, audio, mimeType, node)
		return res{emb: emb, dur: dur}, err
	})
	return out.emb, out.dur, err
}

func (s *tracedSpeech) SetOwnerVoiceprint(ctx context.Context, embedding []float32, threshold float32) (bool, error) {
	return traceSpeechCall(ctx, s.collector, "set_owner_voiceprint", attribute.Int("duq.voiceprint.dim", len(embedding)), func(c context.Context) (bool, error) {
		return s.inner.SetOwnerVoiceprint(c, embedding, threshold)
	})
}

func traceSpeechCall[T any](ctx context.Context, c *Collector, op string, extra attribute.KeyValue, fn func(context.Context) (T, error)) (T, error) {
	attrs := appendTurnAttr(ctx, []attribute.KeyValue{attribute.String("duq.speech.op", op), extra})
	spanCtx, span := c.tracer.Start(ctx, "duq.speech."+op, trace.WithAttributes(attrs...))
	defer span.End()

	start := c.now()
	out, err := fn(spanCtx)
	durMs := max(c.now().Sub(start).Milliseconds(), 0)

	incCounter(spanCtx, c.speechCalls, metric.WithAttributes(attrs...))
	recordHistogram(spanCtx, c.speechDuration, durMs, metric.WithAttributes(attrs...))
	if err != nil {
		if ctx.Err() != nil {
			span.SetAttributes(attribute.Bool("duq.canceled", true))
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			incCounter(spanCtx, c.speechErrors, metric.WithAttributes(attrs...))
			c.emitFailureAlert(spanCtx, span, "speech", op, 1, err.Error())
		}
	}
	return out, err
}

// RecordTriggerFire starts a span for an incoming trigger wake and returns a completion callback.
func (c *Collector) RecordTriggerFire(ctx context.Context, kind, id, name string) (context.Context, func(error)) {
	if c == nil {
		return ctx, func(error) {}
	}
	attrs := appendTurnAttr(ctx, []attribute.KeyValue{
		attribute.String("duq.trigger.kind", kind),
		attribute.String("duq.trigger.id", id),
		attribute.String("duq.trigger.name", name),
	})
	spanCtx, span := c.tracer.Start(ctx, "duq.trigger.fire", trace.WithAttributes(attrs...))
	incCounter(spanCtx, c.triggerFires, metric.WithAttributes(attrs...))
	return spanCtx, func(err error) {
		if err != nil && ctx.Err() == nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			c.emitFailureAlert(spanCtx, span, "trigger", cmp.Or(strings.TrimSpace(name), strings.TrimSpace(id), "unknown"), 1, err.Error())
		}
		span.End()
	}
}

// RecordNodeError records a client-side error reported by a paired node as an OpenTelemetry error span
// and returns the span's context for correlated slog logging.
func (c *Collector) RecordNodeError(ctx context.Context, nodeName, message string) context.Context {
	msg := strings.TrimSpace(message)
	if c == nil || msg == "" {
		return ctx
	}
	node := cmp.Or(strings.TrimSpace(nodeName), "unknown")
	attrs := appendTurnAttr(ctx, []attribute.KeyValue{
		attribute.String("duq.node.name", node),
		attribute.String("duq.error.message", msg),
	})
	spanCtx, span := c.tracer.Start(ctx, "duq.node.error", trace.WithAttributes(attrs...))
	span.RecordError(errors.New(msg))
	span.SetStatus(codes.Error, msg)
	incCounter(spanCtx, c.nodeErrors, metric.WithAttributes(attribute.String("duq.node.name", node)))
	c.emitFailureAlert(spanCtx, span, "node", node, 1, msg)
	span.End()
	return spanCtx
}

// WrapHTTP wraps next so unary ClientService RPCs record OpenTelemetry spans and metrics.
func (c *Collector) WrapHTTP(next http.Handler) http.Handler {
	if c == nil || next == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path
		if i := strings.LastIndexByte(method, '/'); i >= 0 {
			method = method[i+1:]
		}
		if method == "" || method == "WatchActivity" {
			next.ServeHTTP(w, r)
			return
		}
		attrs := []attribute.KeyValue{attribute.String("rpc.method", method)}
		spanCtx, span := c.tracer.Start(r.Context(), "duq.client.rpc", trace.WithAttributes(attrs...))
		defer span.End()

		m := httpsnoop.CaptureMetrics(next, w, r.WithContext(spanCtx))
		durMs := max(m.Duration.Milliseconds(), 0)
		span.SetAttributes(attribute.Int("http.status_code", m.Code))
		incCounter(spanCtx, c.clientRPCs, metric.WithAttributes(attrs...))
		recordHistogram(spanCtx, c.clientDuration, durMs, metric.WithAttributes(attrs...))
		if m.Code >= 500 && r.Context().Err() == nil {
			span.SetStatus(codes.Error, http.StatusText(m.Code))
			incCounter(spanCtx, c.clientErrors, metric.WithAttributes(attrs...))
		}
	})
}

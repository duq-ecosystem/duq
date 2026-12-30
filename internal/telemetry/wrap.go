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

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// WrapEngine wraps inner so every Step records an OpenTelemetry span, token metrics, and step latency.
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
	attrs := []attribute.KeyValue{
		attribute.String("gen_ai.system", e.engineName),
		attribute.String("gen_ai.request.model", e.modelName),
		attribute.String("duq.model.level", e.level),
	}
	spanCtx, span := e.collector.tracer.Start(ctx, "duq.engine.step", trace.WithAttributes(attrs...))
	defer span.End()

	start := e.collector.now()
	reply, err := e.inner.Step(spanCtx, req)
	durMs := max(e.collector.now().Sub(start).Milliseconds(), 0)

	e.collector.engineSteps.Add(spanCtx, 1, metric.WithAttributes(attrs...))
	e.collector.engineDuration.Record(spanCtx, durMs, metric.WithAttributes(attrs...))
	e.collector.addTokensMetric(spanCtx, e.engineName, e.level, reply.Usage.InputTokens, reply.Usage.OutputTokens, reply.Usage.CacheReadInputTokens)
	span.SetAttributes(
		attribute.Int64("gen_ai.usage.input_tokens", reply.Usage.InputTokens),
		attribute.Int64("gen_ai.usage.output_tokens", reply.Usage.OutputTokens),
		attribute.Int64("duq.usage.cache_read_input_tokens", reply.Usage.CacheReadInputTokens),
	)
	if alert, fn, fired := e.collector.observeStepTokens(spanCtx, e.engineName, e.level, reply.Usage.InputTokens, reply.Usage.OutputTokens, reply.Usage.CacheReadInputTokens); fired {
		span.SetAttributes(attribute.Int64("duq.token_alert.multiplier", alert.Multiplier))
		if fn != nil {
			fn(spanCtx, alert)
		}
	}

	isOpErr := err != nil && ctx.Err() == nil
	if err != nil {
		if ctx.Err() != nil {
			span.SetAttributes(attribute.Bool("duq.canceled", true))
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			e.collector.engineErrors.Add(spanCtx, 1, metric.WithAttributes(attrs...))
			if e.level != "default" {
				e.collector.emitFailureAlert(spanCtx, span, "engine", e.engineName+"/"+e.level, 1, err.Error())
			}
		}
	}
	e.collector.recordEngineLive(e.engineName, e.level, durMs, isOpErr)
	return reply, err
}

func (e *tracedEngine) Close() error { return e.inner.Close() }

// WrapSource wraps inner so every tool Call records an OpenTelemetry span and execution metrics.
func (c *Collector) WrapSource(inner tools.Source) tools.Source {
	if c == nil || inner == nil {
		return inner
	}
	return &tracedSource{collector: c, inner: inner}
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
		if t.Call != nil {
			t.Call = s.wrapCall(t.Name, t.Call)
		}
		out[i] = t
	}
	return out
}

func (s *tracedSource) wrapCall(name string, fn func(context.Context, json.RawMessage) (tools.Result, error)) func(context.Context, json.RawMessage) (tools.Result, error) {
	group, ok := tools.GroupOf(name)
	if !ok {
		group = "core"
	}
	return func(ctx context.Context, args json.RawMessage) (tools.Result, error) {
		attrs := []attribute.KeyValue{
			attribute.String("gen_ai.tool.name", name),
			attribute.String("duq.tool.group", group),
		}
		spanCtx, span := s.collector.tracer.Start(ctx, "duq.tool.call", trace.WithAttributes(attrs...))
		defer span.End()

		start := s.collector.now()
		res, err := fn(spanCtx, args)
		durMs := max(s.collector.now().Sub(start).Milliseconds(), 0)

		s.collector.toolCalls.Add(spanCtx, 1, metric.WithAttributes(attrs...))
		s.collector.toolDuration.Record(spanCtx, durMs, metric.WithAttributes(attrs...))
		isOpErr := (err != nil && ctx.Err() == nil) || res.IsError
		if isOpErr {
			msg := res.Content
			if err != nil {
				span.RecordError(err)
				msg = err.Error()
			}
			span.SetStatus(codes.Error, msg)
			s.collector.toolErrors.Add(spanCtx, 1, metric.WithAttributes(attrs...))
			s.collector.emitFailureAlert(spanCtx, span, "tool", name, 0, msg)
		} else if err != nil && ctx.Err() != nil {
			span.SetAttributes(attribute.Bool("duq.canceled", true))
		}
		s.collector.recordToolLive(name, durMs, isOpErr)
		return res, err
	}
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
	attrs := []attribute.KeyValue{attribute.String("duq.speech.op", op), extra}
	spanCtx, span := c.tracer.Start(ctx, "duq.speech."+op, trace.WithAttributes(attrs...))
	defer span.End()

	start := c.now()
	out, err := fn(spanCtx)
	durMs := max(c.now().Sub(start).Milliseconds(), 0)

	c.speechCalls.Add(spanCtx, 1, metric.WithAttributes(attrs...))
	c.speechDuration.Record(spanCtx, durMs, metric.WithAttributes(attrs...))
	if err != nil {
		if ctx.Err() != nil {
			span.SetAttributes(attribute.Bool("duq.canceled", true))
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			c.speechErrors.Add(spanCtx, 1, metric.WithAttributes(attrs...))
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
	attrs := []attribute.KeyValue{
		attribute.String("duq.trigger.kind", kind),
		attribute.String("duq.trigger.id", id),
		attribute.String("duq.trigger.name", name),
	}
	spanCtx, span := c.tracer.Start(ctx, "duq.trigger.fire", trace.WithAttributes(attrs...))
	c.triggerFires.Add(spanCtx, 1, metric.WithAttributes(attrs...))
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
	attrs := []attribute.KeyValue{
		attribute.String("duq.node.name", node),
		attribute.String("duq.error.message", msg),
	}
	spanCtx, span := c.tracer.Start(ctx, "duq.node.error", trace.WithAttributes(attrs...))
	span.RecordError(errors.New(msg))
	span.SetStatus(codes.Error, msg)
	c.nodeErrors.Add(spanCtx, 1, metric.WithAttributes(attribute.String("duq.node.name", node)))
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
		c.clientRPCs.Add(spanCtx, 1, metric.WithAttributes(attrs...))
		c.clientDuration.Record(spanCtx, durMs, metric.WithAttributes(attrs...))
		if m.Code >= 500 && r.Context().Err() == nil {
			span.SetStatus(codes.Error, http.StatusText(m.Code))
			c.clientErrors.Add(spanCtx, 1, metric.WithAttributes(attrs...))
		}
	})
}

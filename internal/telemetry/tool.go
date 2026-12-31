package telemetry

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	toolName        = "telemetry"
	toolDescription = "Inspect Duq's operational telemetry in three modes: summary (default: turns, tokens, tasks, engines, " +
		"tools with p95 latencies, drop counts, failures, and recent spans), failures (recent error spans and categorized " +
		"turn failures), and trace (ordered spans and usage rows for a trace_id or turn)."
	truncatedFloor = `{"truncated":true}`
)

type toolArgs struct {
	Mode       string `json:"mode,omitempty" jsonschema:"Query mode: summary (default), failures, or trace"`
	Window     string `json:"window,omitempty" jsonschema:"Time window for summary and failures: 1h, 24h (default), or 7d"`
	TraceID    string `json:"trace_id,omitempty" jsonschema:"Trace ID selector for mode=trace"`
	Turn       int64  `json:"turn,omitempty" jsonschema:"Journal turn sequence selector for mode=trace"`
	Limit      int    `json:"limit,omitempty" jsonschema:"Primary list cap (1..200, default 30; values above 200 are clamped to 200)"`
	SpanLimit  int    `json:"span_limit,omitempty" jsonschema:"Span list cap (1..200, default 30; values above 200 are clamped to 200); governs summary spans when both limit and span_limit are set"`
	ErrorsOnly bool   `json:"errors_only,omitempty" jsonschema:"When true, filter summary spans to errors only"`
}

// Tool returns the read-only telemetry tool supporting summary, failures, and trace modes with progressive JSON compaction.
func (c *Collector) Tool() (tools.Tool, error) {
	if c == nil {
		return tools.Tool{}, errors.New("telemetry: nil collector")
	}
	schema, err := toolschema.For[toolArgs](
		toolschema.AtLeast("limit", 1),
		toolschema.AtLeast("span_limit", 1),
	)
	if err != nil {
		return tools.Tool{}, err
	}
	return tools.Tool{
		Name:        toolName,
		Description: toolDescription,
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			return c.callTool(ctx, schema, raw)
		},
	}, nil
}

func (c *Collector) callTool(ctx context.Context, schema, raw json.RawMessage) (tools.Result, error) {
	reason, err := toolschema.Check(schema, raw)
	if err != nil {
		return tools.Result{}, err
	}
	if reason != "" {
		return tools.Result{Content: toolName + ": " + reason, IsError: true}, nil
	}
	var args toolArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return tools.Result{Content: toolName + ": " + err.Error(), IsError: true}, nil //nolint:nilerr // bad arguments from the model are an error result.
	}
	mode := cmp.Or(args.Mode, "summary")
	switch mode {
	case "summary":
		return c.callSummaryTool(ctx, args)
	case "failures":
		return c.callFailuresTool(ctx, args)
	case "trace":
		if args.Turn < 0 {
			return tools.Result{Content: ErrInvalidTraceSelector.Error(), IsError: true}, nil
		}
		return c.callTraceTool(ctx, args)
	default:
		return tools.Result{Content: ErrInvalidMode.Error(), IsError: true}, nil
	}
}

func (c *Collector) callSummaryTool(ctx context.Context, args toolArgs) (tools.Result, error) {
	spanLim := cmp.Or(args.SpanLimit, args.Limit)
	failLim := cmp.Or(args.Limit, args.SpanLimit)
	snap, err := c.Snapshot(ctx, Query{
		Window:       args.Window,
		ErrorsOnly:   args.ErrorsOnly,
		SpanLimit:    spanLim,
		FailureLimit: failLim,
	})
	if errors.Is(err, ErrInvalidWindow) {
		return tools.Result{Content: err.Error(), IsError: true}, nil
	}
	if err != nil {
		return tools.Result{}, err
	}
	return compactSnapshot(snap, c.resultLimit)
}

func (c *Collector) callFailuresTool(ctx context.Context, args toolArgs) (tools.Result, error) {
	lim := cmp.Or(args.Limit, args.SpanLimit)
	res, err := c.Failures(ctx, FailuresQuery{
		Window: args.Window,
		Limit:  lim,
	})
	if errors.Is(err, ErrInvalidWindow) {
		return tools.Result{Content: err.Error(), IsError: true}, nil
	}
	if err != nil {
		return tools.Result{}, err
	}
	return compactFailures(res, c.resultLimit)
}

func (c *Collector) callTraceTool(ctx context.Context, args toolArgs) (tools.Result, error) {
	if args.Window != "" {
		if _, _, err := ParseWindow(args.Window); err != nil {
			return tools.Result{Content: err.Error(), IsError: true}, nil //nolint:nilerr // bad window argument from the model is an error result.
		}
	}
	lim := cmp.Or(args.Limit, args.SpanLimit)
	res, err := c.Trace(ctx, args.TraceID, args.Turn, lim)
	if errors.Is(err, ErrInvalidTraceSelector) {
		return tools.Result{Content: err.Error(), IsError: true}, nil
	}
	if err != nil {
		return tools.Result{}, err
	}
	return compactTrace(res, c.resultLimit)
}

func compactSnapshot(s Snapshot, limit int) (tools.Result, error) {
	if out, ok, err := marshalIfFits(s, limit); err != nil || ok {
		return tools.Result{Content: out}, err
	}
	s.Truncated = true
	s.Spans = cloneSpanItems(s.Spans)
	s.Failures = append([]FailureItem(nil), s.Failures...)
	if s.OmittedCounts == nil {
		s.OmittedCounts = &OmittedCounts{}
	}
	return compactLoop(limit,
		func(maxStr int, dropAttrs bool) any {
			shrinkSpanStrings(s.Spans, maxStr, dropAttrs)
			shrinkFailureStrings(s.Failures, maxStr)
			return s
		},
		func() (any, bool) {
			shrunk := shrinkSnapshotTail(&s)
			return s, shrunk
		},
	)
}

func shrinkSnapshotTail(s *Snapshot) bool {
	switch {
	case len(s.Spans) > 0:
		s.Spans = s.Spans[:len(s.Spans)-1]
		s.OmittedCounts.Spans++
	case len(s.Failures) > 0:
		s.Failures = s.Failures[:len(s.Failures)-1]
		s.OmittedCounts.Failures++
	case len(s.Tools) > 0:
		s.Tools = s.Tools[:len(s.Tools)-1]
		s.OmittedCounts.Tools++
	case len(s.Tasks) > 0:
		s.Tasks = s.Tasks[:len(s.Tasks)-1]
		s.OmittedCounts.Tasks++
	case len(s.Engines) > 0:
		s.Engines = s.Engines[:len(s.Engines)-1]
		s.OmittedCounts.Engines++
	default:
		return false
	}
	return true
}

func compactFailures(r FailuresResult, limit int) (tools.Result, error) {
	if out, ok, err := marshalIfFits(r, limit); err != nil || ok {
		return tools.Result{Content: out}, err
	}
	r.Truncated = true
	r.ErrorSpans = cloneSpanItems(r.ErrorSpans)
	r.Failures = append([]FailureItem(nil), r.Failures...)
	if r.OmittedCounts == nil {
		r.OmittedCounts = &OmittedCounts{}
	}
	return compactLoop(limit,
		func(maxStr int, dropAttrs bool) any {
			shrinkSpanStrings(r.ErrorSpans, maxStr, dropAttrs)
			shrinkFailureStrings(r.Failures, maxStr)
			return r
		},
		func() (any, bool) {
			switch {
			case len(r.ErrorSpans) > 0:
				r.ErrorSpans = r.ErrorSpans[:len(r.ErrorSpans)-1]
				r.OmittedCounts.ErrorSpans++
			case len(r.Failures) > 0:
				r.Failures = r.Failures[:len(r.Failures)-1]
				r.OmittedCounts.Failures++
			default:
				return r, false
			}
			return r, true
		},
	)
}

func compactTrace(r TraceResult, limit int) (tools.Result, error) {
	if out, ok, err := marshalIfFits(r, limit); err != nil || ok {
		return tools.Result{Content: out}, err
	}
	r.Truncated = true
	r.Spans = cloneSpanItems(r.Spans)
	r.Usage = append([]UsageItem(nil), r.Usage...)
	if r.OmittedCounts == nil {
		r.OmittedCounts = &OmittedCounts{}
	}
	return compactLoop(limit,
		func(maxStr int, dropAttrs bool) any {
			shrinkSpanStrings(r.Spans, maxStr, dropAttrs)
			for i := range r.Usage {
				r.Usage[i].Error = truncateUTF8(r.Usage[i].Error, maxStr)
			}
			return r
		},
		func() (any, bool) {
			switch {
			case len(r.Spans) > 0:
				r.Spans = r.Spans[:len(r.Spans)-1]
				r.OmittedCounts.Spans++
			case len(r.Usage) > 0:
				r.Usage = r.Usage[:len(r.Usage)-1]
				r.OmittedCounts.Usage++
			default:
				return r, false
			}
			return r, true
		},
	)
}

func compactLoop(limit int, shrinkStrings func(maxStr int, dropAttrs bool) any, shrinkTail func() (any, bool)) (tools.Result, error) {
	for _, step := range []struct {
		maxStr    int
		dropAttrs bool
	}{{256, false}, {96, false}, {32, true}} {
		if out, ok, err := marshalIfFits(shrinkStrings(step.maxStr, step.dropAttrs), limit); err != nil || ok {
			return tools.Result{Content: out}, err
		}
	}
	for {
		val, shrunk := shrinkTail()
		if !shrunk {
			return tools.Result{Content: floorForLimit(limit)}, nil
		}
		if out, ok, err := marshalIfFits(val, limit); err != nil || ok {
			return tools.Result{Content: out}, err
		}
	}
}

func floorForLimit(limit int) string {
	switch {
	case limit >= len(truncatedFloor):
		return truncatedFloor
	case limit >= 2:
		return "{}"
	case limit == 1:
		return " "
	default:
		return ""
	}
}

func cloneSpanItems(in []SpanItem) []SpanItem {
	if len(in) == 0 {
		return in
	}
	out := make([]SpanItem, len(in))
	for i, item := range in {
		out[i] = cloneSpanItem(item)
	}
	return out
}

func shrinkSpanStrings(spans []SpanItem, maxStr int, dropAttrs bool) {
	for i := range spans {
		spans[i].Error = truncateUTF8(spans[i].Error, maxStr)
		if dropAttrs {
			spans[i].Attributes = nil
			spans[i].Events = nil
			continue
		}
		for k, v := range spans[i].Attributes {
			spans[i].Attributes[k] = truncateUTF8(v, maxStr)
		}
		for j := range spans[i].Events {
			spans[i].Events[j].Name = truncateUTF8(spans[i].Events[j].Name, maxStr)
			for k, v := range spans[i].Events[j].Attributes {
				spans[i].Events[j].Attributes[k] = truncateUTF8(v, maxStr)
			}
		}
	}
}

func shrinkFailureStrings(failures []FailureItem, maxStr int) {
	for i := range failures {
		failures[i].Message = truncateUTF8(failures[i].Message, maxStr)
	}
}

func marshalIfFits(v any, limit int) (string, bool, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", false, err
	}
	if len(b) <= limit {
		return string(b), true, nil
	}
	return "", false, nil
}

package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	toolName        = "telemetry"
	toolDescription = "Inspect Duq's operational telemetry: turn outcomes and latencies, token and cache usage, " +
		"per-engine and per-tool call/error stats, categorized journal failures, and recent OpenTelemetry spans."
)

type toolArgs struct {
	Window     string `json:"window,omitempty" jsonschema:"Time window for durable journal aggregation: 1h, 24h (default), or 7d"`
	ErrorsOnly bool   `json:"errors_only,omitempty" jsonschema:"When true, return only error spans"`
	SpanLimit  int    `json:"span_limit,omitempty" jsonschema:"Maximum number of recent OpenTelemetry spans to return (default 30)"`
}

// Tool returns the read-only telemetry tool backed by Collector.Snapshot.
func (c *Collector) Tool() (tools.Tool, error) {
	if c == nil {
		return tools.Tool{}, errors.New("telemetry: nil collector")
	}
	schema, err := toolschema.For[toolArgs](toolschema.AtLeast("span_limit", 1))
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
	snap, err := c.Snapshot(ctx, Query{
		Window:       args.Window,
		ErrorsOnly:   args.ErrorsOnly,
		SpanLimit:    args.SpanLimit,
		FailureLimit: defaultFailLimit,
	})
	if errors.Is(err, ErrInvalidWindow) {
		return tools.Result{Content: err.Error(), IsError: true}, nil
	}
	if err != nil {
		return tools.Result{}, err
	}
	return encodeBounded(snap, c.resultLimit)
}

func encodeBounded(v any, limit int) (tools.Result, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return tools.Result{}, err
	}
	content := string(b)
	if len(content) > limit {
		bound := limit
		for bound > 0 && !utf8.RuneStart(content[bound]) {
			bound--
		}
		content = fmt.Sprintf("%s… (cut: the result was %d bytes)", content[:bound], len(content))
	}
	return tools.Result{Content: content}, nil
}

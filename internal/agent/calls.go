package agent

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// runCall executes a tool call and turns any non-cancellation error into an error result for the model.
// An error after ctx has ended is returned as-is because the step was stopped rather than failed.
func runCall(ctx context.Context, log *slog.Logger, name string, run func() (tools.Result, error)) (tools.Result, error) {
	res, err := run()
	if err == nil {
		return recordTurnBlobs(ctx, res), nil
	}
	if ctx.Err() != nil {
		return res, err
	}
	log.ErrorContext(ctx, "tool call failed", "tool", name, "error", err)
	return tools.Result{Content: err.Error(), IsError: true}, nil
}

// wrapCalls wraps inner so every tool call error while ctx lives becomes a tool error result.
// List errors are returned as-is.
func wrapCalls(log *slog.Logger, inner tools.Provider) tools.Provider {
	return &callProvider{log: log, inner: inner}
}

type callProvider struct {
	log   *slog.Logger
	inner tools.Provider
}

func (p *callProvider) List(ctx context.Context) ([]tools.Tool, error) {
	list, err := p.inner.List(ctx)
	if err != nil {
		return nil, err
	}
	wrapped := make([]tools.Tool, len(list))
	for i, t := range list {
		if t.Call != nil {
			call := t.Call
			name := t.Name
			t.Call = func(ctx context.Context, args json.RawMessage) (tools.Result, error) {
				return runCall(ctx, p.log, name, func() (tools.Result, error) {
					return call(ctx, args)
				})
			}
		}
		wrapped[i] = t
	}
	return wrapped, nil
}

func (p *callProvider) Call(ctx context.Context, name string, args json.RawMessage) (tools.Result, error) {
	return runCall(ctx, p.log, name, func() (tools.Result, error) {
		return p.inner.Call(ctx, name, args)
	})
}

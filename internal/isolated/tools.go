package isolated

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// toolCollector builds a tools.Provider from client-supplied ToolSpecs after checking the agent's allowlist,
// and captures every model tool invocation without running side effects inside P-1.
type toolCollector struct {
	mu    sync.Mutex
	calls []ToolCall
	seq   int
}

func buildToolProvider(allowed []string, specs []ToolSpec) (tools.Provider, *toolCollector, error) {
	if len(specs) == 0 {
		return nil, nil, nil
	}
	collector := &toolCollector{}
	list := make([]tools.Tool, 0, len(specs))
	for _, spec := range specs {
		if spec.Name == "" {
			return nil, nil, invalidRequest("tool name is required")
		}
		if !slices.Contains(allowed, spec.Name) {
			return nil, nil, forbiddenError(fmt.Sprintf("tool %q is not allowed for this agent", spec.Name))
		}
		if len(spec.Parameters) > 0 && !json.Valid(spec.Parameters) {
			return nil, nil, invalidRequest(fmt.Sprintf("tool %q parameters must be valid JSON", spec.Name))
		}
		name := spec.Name
		list = append(list, tools.Tool{
			Name:        name,
			Description: spec.Description,
			InputSchema: spec.Parameters,
			Call: func(_ context.Context, args json.RawMessage) (tools.Result, error) {
				collector.record(name, args)
				return tools.Result{Content: "ok"}, nil
			},
		})
	}
	provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
		return list, nil
	})
	return provider, collector, nil
}

func (c *toolCollector) record(name string, args json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	c.calls = append(c.calls, ToolCall{
		ID:        fmt.Sprintf("call_%d", c.seq),
		Name:      name,
		Arguments: slices.Clone(args),
	})
}

func (c *toolCollector) collected() []ToolCall {
	if c == nil {
		return []ToolCall{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.calls) == 0 {
		return []ToolCall{}
	}
	return slices.Clone(c.calls)
}

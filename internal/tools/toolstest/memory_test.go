package toolstest_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	toolstest.Run(t, func(*testing.T) tools.Provider {
		mem := toolstest.NewMemory()
		mem.Add(tools.Tool{
			Name:         "read_note",
			Description:  "Read a note",
			InputSchema:  json.RawMessage(`{"type":"object"}`),
			Consequences: false,
		}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "hello"}, nil
		})
		return mem
	})
}

func TestMemoryRecordsCallsAndArguments(t *testing.T) {
	t.Parallel()
	mem := toolstest.NewMemory()
	mem.Add(tools.Tool{
		Name:         "delete_note",
		Description:  "Delete a note",
		Consequences: true,
		InputSchema:  json.RawMessage(`{"type":"object"}`),
	}, func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "deleted"}, nil
	})

	args := json.RawMessage(`{"path":"secret.md"}`)
	res, err := mem.Call(t.Context(), "delete_note", args)
	if err != nil {
		t.Fatalf("Call returned error %v", err)
	}
	if res.Content != "deleted" || res.IsError {
		t.Fatalf("Call returned %+v, want Content=deleted IsError=false", res)
	}
	args[0] = 'X'

	calls := mem.Calls()
	if len(calls) != 1 || calls[0].Name != "delete_note" || string(calls[0].Arguments) != `{"path":"secret.md"}` {
		t.Fatalf("Calls returned %+v, want one delete_note call with frozen arguments", calls)
	}
	listed, err := mem.List(t.Context())
	if err != nil || len(listed) != 1 || !listed[0].Consequences {
		t.Fatalf("List returned %+v, %v; want one tool with Consequences=true", listed, err)
	}
}

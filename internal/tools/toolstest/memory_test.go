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
	toolstest.Contract(t, func(*testing.T) tools.Provider {
		mem := toolstest.New()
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

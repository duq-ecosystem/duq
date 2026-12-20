package mcpbridge

import (
	"encoding/json"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
)

func TestEverySchemaAConnectorKeepsIsTakenByTheBridge(t *testing.T) {
	t.Parallel()
	for _, schema := range []string{
		``, `null`, `[]`, `{}`, `{"type":"string"}`, `{"type":["object"]}`, `{"type":`, `{"type":"object"}`,
		`{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`,
	} {
		if !tools.ObjectSchema(json.RawMessage(schema)) {
			continue
		}
		if _, err := normalizeSchema("x", json.RawMessage(schema)); err != nil {
			t.Errorf("the bridge refuses the schema %s a connector keeps: %v", schema, err)
		}
	}
}

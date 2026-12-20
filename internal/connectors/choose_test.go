package connectors

import (
	"encoding/json"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
)

func TestASchemaThatIsNotAnObjectIsLeftOut(t *testing.T) {
	t.Parallel()
	var definitions []mcp.Definition
	for name, schema := range map[string]string{
		"empty": ``, "null": `null`, "list": `[]`, "string": `{"type":"string"}`, "untyped": `{}`, "broken": `{"type":`,
	} {
		definitions = append(definitions, mcp.Definition{Name: name, InputSchema: json.RawMessage(schema)})
	}
	definitions = append(definitions, mcp.Definition{Name: "good", InputSchema: json.RawMessage(`{"type":"object"}`)})

	kept, left := choose(Connector{Name: "srv"}, definitions, Limits{Tools: 10, Text: 100})

	if len(kept) != 1 || kept[0].Name != "good" || len(left) != 6 {
		t.Fatalf("choose kept %+v and left out %v; want good kept and the six others left out", kept, left)
	}
}

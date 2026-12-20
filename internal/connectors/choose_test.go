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

	kept, left := choose(Connector{Name: "srv"}, mcp.Listing{Definitions: definitions}, Limits{Tools: 10, Text: 100, Definitions: 1000})

	if len(kept) != 1 || kept[0].Name != "good" || len(left.names) != 6 {
		t.Fatalf("choose kept %+v and left out %v; want good kept and the six others left out", kept, left)
	}
}

func TestTheDefinitionsOfAServerAreBoundedTogether(t *testing.T) {
	t.Parallel()
	schema := json.RawMessage(`{"type":"object"}`)
	definitions := []mcp.Definition{
		{Name: "a", Description: "0123456789", InputSchema: schema},
		{Name: "b", Description: "0123456789", InputSchema: schema},
		{Name: "c", InputSchema: schema},
	}

	kept, left := choose(Connector{Name: "srv"}, mcp.Listing{Definitions: definitions}, Limits{Tools: 10, Text: 100, Definitions: 50})

	if len(kept) != 2 || kept[0].Name != "a" || kept[1].Name != "c" || len(left.names) != 1 || left.names[0] != "b" {
		t.Fatalf("choose kept %+v and left out %v; want a and c kept within 50 bytes and b left out", kept, left)
	}
}

func TestAToolNameWithAControlCharacterIsLeftOut(t *testing.T) {
	t.Parallel()
	schema := json.RawMessage(`{"type":"object"}`)
	definitions := []mcp.Definition{
		{Name: "a\nLeft out: b", InputSchema: schema}, {Name: "c\u200b", InputSchema: schema}, {Name: "d", InputSchema: schema},
		{Name: "e\u2028", InputSchema: schema}, {Name: "f\u2029", InputSchema: schema},
	}

	kept, left := choose(Connector{Name: "srv"}, mcp.Listing{Definitions: definitions}, Limits{Tools: 10, Text: 100, Definitions: 1000})

	if len(kept) != 1 || kept[0].Name != "d" || len(left.names) != 4 {
		t.Fatalf("choose kept %+v and left out %q; want d kept and the four others left out", kept, left.names)
	}
	if got := leftOutLines(left); len(got) != 1 || got[0] != "Left out: a, c, e, f" {
		t.Fatalf("the lines of the tools left out are %q, want %q", got, "Left out: a, c, e, f")
	}
}

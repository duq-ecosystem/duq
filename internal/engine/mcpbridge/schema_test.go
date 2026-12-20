package mcpbridge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// hostile are input schemas the bridge's SDK, go-sdk v1.9.1, panics on in Server.AddTool, or that are no JSON Schema.
var hostile = map[string]string{
	"null, no schema (mcp/server.go:347)":                         `null`,
	"not an object (mcp/server.go:359)":                           `[]`,
	"a string (mcp/server.go:359)":                                `"object"`,
	"no type (mcp/server.go:362)":                                 `{}`,
	"another type (mcp/server.go:362)":                            `{"type":"string"}`,
	"a list of types (mcp/server.go:362)":                         `{"type":["object"]}`,
	"x-mcp-header at the root (mcp/streamable_headers.go:316)":    `{"type":"object","x-mcp-header":"X"}`,
	"an escaped x-mcp-header (mcp/streamable_headers.go:316)":     `{"type":"object","x-mcp-head\u0065r":"X"}`,
	"x-mcp-header off a property (mcp/streamable_headers.go:392)": `{"type":"object","items":{"x-mcp-header":"X"}}`,
	"x-mcp-header on an object (mcp/streamable_headers.go:343)":   `{"type":"object","properties":{"a":{"type":"object","x-mcp-header":"X"}}}`,
	"an empty x-mcp-header (mcp/streamable_headers.go:347)":       `{"type":"object","properties":{"a":{"type":"string","x-mcp-header":""}}}`,
	"a bad x-mcp-header (mcp/streamable_headers.go:349)":          `{"type":"object","properties":{"a":{"type":"string","x-mcp-header":"X Y"}}}`,
	"a twice x-mcp-header (mcp/streamable_headers.go:354)": `{"type":"object","properties":{"a":{"type":"string","x-mcp-header":"X"},` +
		`"b":{"type":"string","x-mcp-header":"x"}}}`,
	"deeper than the SDK parses (internal/json/json.go:21, mcp/util.go:26)": nested(1001),
	"not JSON": `{"type":`,
}

// nested returns an object schema whose JSON nests levels deep, the object counted.
func nested(levels int) string {
	return `{"type":"object","a":` + strings.Repeat("[", levels-1) + strings.Repeat("]", levels-1) + `}`
}

func TestEveryHostileSchemaIsRefused(t *testing.T) {
	t.Parallel()
	for name, schema := range hostile {
		if tools.ValidateSchema(json.RawMessage(schema)) == nil {
			t.Errorf("ValidateSchema accepts %s: %s", name, schema)
		}
	}
}

func TestEverySchemaAConnectorKeepsRegistersInTheBridge(t *testing.T) {
	t.Parallel()
	provider := toolstest.NewMemory()
	for i, schema := range []string{
		`{"type":"object"}`,
		`{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`,
		`{"type":"object","properties":{"a":{"$ref":"#/$defs/a"}},"$defs":{"a":{"type":"integer"}}}`,
		`{"type":"object","x-other":{"x":[[[1]]]}}`,
		`{"type":"object","properties":{"email":{"type":"string","pattern":"^(?!\\.)(?!.*\\.\\.)([A-Za-z0-9_'+\\-\\.]*)[A-Za-z0-9_+-]@([A-Za-z0-9][A-Za-z0-9\\-]*\\.)+[A-Za-z]{2,}$"}}}`,
		`{"$schema":"http://json-schema.org/draft-04/schema#","type":"object","properties":{"n":{"type":"number","minimum":0,"exclusiveMinimum":true}}}`,
		`{"type":"object","properties":5}`,
		`{"type":"object","properties":{"a":{"$ref":"#/$defs/missing"}}}`,
		`{"type":"object","description":"Maps nothing by x-mcp-header."}`,
		nested(1000),
	} {
		if err := tools.ValidateSchema(json.RawMessage(schema)); err != nil {
			t.Fatalf("ValidateSchema refuses %s: %v", schema, err)
		}
		provider.Add(tools.Tool{Name: string(rune('a' + i)), InputSchema: json.RawMessage(schema)}, nil)
	}
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := b.SetStep(t.Context(), provider); err != nil {
		t.Fatalf("SetStep returned %v", err)
	}
}

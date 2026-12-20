package tools_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
)

func TestASchemaNoEngineTakesIsRefusedWithWhatIsWrong(t *testing.T) {
	t.Parallel()
	for schema, want := range map[string]string{
		`{"type":`:                             "it is not JSON",
		`[]`:                                   "it is not a JSON object",
		`{"type":"string"}`:                    `its type is not "object"`,
		`{"type":"object","x-mcp-header":"X"}`: "it holds x-mcp-header",
		`{"type":"object","a":` + strings.Repeat("[", 1000) + strings.Repeat("]", 1000) + `}`: "it nests deeper than 1000 levels",
	} {
		err := tools.ValidateSchema(json.RawMessage(schema))
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("ValidateSchema(%.40s) returned %v, want %q", schema, err, want)
		}
	}
}

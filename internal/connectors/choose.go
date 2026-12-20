package connectors

import (
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Limits are the bounds of what is kept of a server: its tools, and the bytes of a tool's description and of its
// schema.
type Limits struct {
	Tools int
	Text  int
	// Definitions is the most bytes of the names, descriptions and schemas of all the kept tools of one server.
	Definitions int
}

// choose returns the tools of the definitions of the server of c, in the server's order, each asking the owner, at
// most limits.Tools of them. It leaves out, and names, a tool whose name given to the model is longer than
// toolNameLength or equals an earlier one's, whose description or schema is longer than limits.Text bytes, a tool
// the store cannot keep or whose schema an engine does not take, a tool that would pass limits.Definitions bytes of
// all the kept tools, and every tool past the bound.
func choose(c Connector, definitions []mcp.Definition, limits Limits) ([]Tool, []string) {
	var kept []Tool
	var left []string
	seen := map[string]bool{}
	total := 0
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		size := len(d.Name) + len(d.Description) + len(d.InputSchema)
		if seen[model] || len(kept) == limits.Tools || total+size > limits.Definitions || !keepable(model, d, limits) {
			left = append(left, d.Name)
			continue
		}
		seen[model] = true
		total += size
		kept = append(kept, Tool{
			Position: len(kept), Name: d.Name, Description: d.Description, InputSchema: d.InputSchema, State: Asks,
		})
	}
	return kept, left
}

// keepable reports whether the definition d, given to the model as model, can be kept: its name given to the model
// is at most toolNameLength long, its description and schema at most limits.Text bytes, the store can keep it, its
// name is plain, and its schema is one every engine takes.
func keepable(model string, d mcp.Definition, limits Limits) bool {
	return len(model) <= toolNameLength && len(d.Description) <= limits.Text && len(d.InputSchema) <= limits.Text &&
		Keepable(d.Name, d.Description, string(d.InputSchema)) && plain(d.Name) &&
		tools.ObjectSchema(d.InputSchema) == nil
}

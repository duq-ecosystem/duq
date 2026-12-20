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

// bound returns how much of the tools of a server is read: past the tools and the bytes of all definitions Duq keeps.
func (l Limits) bound() mcp.Bound {
	return mcp.Bound{Tools: l.Tools, Bytes: l.Definitions}
}

// leftOut is what is left out of the tools of a server: the names of the tools read and not kept, and whether the
// server lists more that were not read.
type leftOut struct {
	names  []string
	unread bool
}

// any reports whether anything is left out.
func (l leftOut) any() bool {
	return len(l.names) > 0 || l.unread
}

// choose returns the tools of the listing of the server of c, in the server's order, each asking the owner, at
// most limits.Tools of them. It leaves out, and names, a tool whose name given to the model is longer than
// toolNameLength or equals an earlier one's, whose description or schema is longer than limits.Text bytes, a tool
// the store cannot keep or whose schema an engine does not take, a tool that would pass limits.Definitions bytes of
// all the kept tools, and every tool past the bound; and whether the server lists more tools that were not read.
func choose(c Connector, listing mcp.Listing, limits Limits) ([]Tool, leftOut) {
	var kept []Tool
	var left []string
	seen := map[string]bool{}
	total := 0
	for _, d := range listing.Definitions {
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
	return kept, leftOut{names: left, unread: listing.Unread}
}

// keepable reports whether the definition d, given to the model as model, can be kept: its name given to the model
// is at most toolNameLength long, its description and schema at most limits.Text bytes, a Store keeps its texts, its
// name is plain, and its schema is one every engine takes.
func keepable(model string, d mcp.Definition, limits Limits) bool {
	return len(model) <= toolNameLength && len(d.Description) <= limits.Text && len(d.InputSchema) <= limits.Text &&
		Storable(d.Name, d.Description, string(d.InputSchema)) && plain(d.Name) &&
		tools.ValidateSchema(d.InputSchema) == nil
}

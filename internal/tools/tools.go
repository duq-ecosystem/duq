// Package tools is the port of the tools the model may use (A-17).
package tools

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// EmptySchema is the input schema of a tool that names none: an object of any properties.
const EmptySchema = `{"type":"object"}`

// Tool describes one tool.
type Tool struct {
	Name        string
	Description string
	// InputSchema is a JSON Schema, as in MCP; empty, it is EmptySchema.
	InputSchema json.RawMessage
	// Consequences reports whether calling the tool requires the owner's explicit confirmation before execution.
	Consequences bool
	// Bounded reports whether the tool's output is always small enough that part-based result paging is unnecessary.
	Bounded bool
	// Card, nil for a tool without one, returns what the owner approves for a call with the arguments: the card's
	// text and the frozen arguments the approved call runs with; or, refused not empty, why the call is refused.
	Card func(ctx context.Context, arguments json.RawMessage) (card string, frozen json.RawMessage, refused string, err error)
	// Call runs the tool with the arguments. An error is a failure of the core, not of the tool.
	Call func(ctx context.Context, arguments json.RawMessage) (Result, error)
}

// GroupSeparator separates a group's name from a tool's name in a model-facing tool name.
const GroupSeparator = "_"

// GroupOf returns the group name of a tool's model-facing name (the part before the first GroupSeparator), and
// whether one is present.
func GroupOf(name string) (string, bool) {
	group, _, ok := strings.Cut(name, GroupSeparator)
	if !ok || group == "" {
		return "", false
	}
	return group, true
}

// Group is a named group of deferred tools, such as one connected MCP server: Note is optional short metadata shown
// beside the group's line in tool_search, Held is the list already in memory (nil when not read yet), Read reads the
// group's tools, returning the list, a refusal message for the model when the server did not answer, or an error of
// the core, and Instructions returns any usage or workflow instructions for the group.
type Group struct {
	Name         string
	Note         string
	Held         []Tool
	Read         func(ctx context.Context) (list []Tool, refused string, err error)
	Instructions func() string
}

// Source offers the core's own tools and the named groups of deferred tools.
type Source interface {
	// List returns the core's own tools, each with its Call.
	List(ctx context.Context) ([]Tool, error)
	// Groups returns the named groups of deferred tools without asking any group to read its list.
	Groups(ctx context.Context) ([]Group, error)
}

// Find resolves name in groups: it finds the group named by GroupOf(name), checks its Held tools first, and
// otherwise calls Read of that group alone. It returns found=true with the tool when found; a non-empty refused when
// Read refused; found=false with empty refused and nil err when no such group or tool exists; or an error of the core.
func Find(ctx context.Context, groups []Group, name string) (tool Tool, refused string, found bool, err error) {
	groupName, ok := GroupOf(name)
	if !ok {
		return Tool{}, "", false, nil
	}
	i := slices.IndexFunc(groups, func(g Group) bool { return g.Name == groupName })
	if i < 0 {
		return Tool{}, "", false, nil
	}
	g := groups[i]
	if g.Held != nil {
		if j := slices.IndexFunc(g.Held, func(t Tool) bool { return t.Name == name }); j >= 0 {
			return g.Held[j], "", true, nil
		}
		return Tool{}, "", false, nil
	}
	if g.Read == nil {
		return Tool{}, "", false, nil
	}
	list, refused, err := g.Read(ctx)
	if err != nil || refused != "" {
		return Tool{}, refused, false, err
	}
	if j := slices.IndexFunc(list, func(t Tool) bool { return t.Name == name }); j >= 0 {
		return list[j], "", true, nil
	}
	return Tool{}, "", false, nil
}

// Schema returns the input schema of the tool, EmptySchema when it names none.
func (t Tool) Schema() json.RawMessage {
	if len(bytes.TrimSpace(t.InputSchema)) == 0 {
		return json.RawMessage(EmptySchema)
	}
	return t.InputSchema
}

// Arguments returns the arguments of a call whose text is raw: an empty object when raw is blank, raw otherwise.
func Arguments(raw string) json.RawMessage {
	if strings.TrimSpace(raw) == "" {
		return json.RawMessage("{}")
	}
	return json.RawMessage(raw)
}

// Blob is one binary media attachment (such as an image) returned by a tool call.
type Blob struct {
	Name     string
	MimeType string
	Data     []byte
}

// Result is the outcome of one call of a tool.
type Result struct {
	Content string
	IsError bool
	Blobs   []Blob
}

// Equal reports whether r and other hold identical content, error flag, and blobs.
func (r Result) Equal(other Result) bool {
	return r.Content == other.Content && r.IsError == other.IsError &&
		slices.EqualFunc(r.Blobs, other.Blobs, func(a, b Blob) bool {
			return a.Name == b.Name && a.MimeType == b.MimeType && bytes.Equal(a.Data, b.Data)
		})
}

// ImageNote returns the compact one-line placeholder recorded for the blob in textual tool content and journal history.
func (b Blob) ImageNote() string {
	return fmt.Sprintf("[image: %s, %d bytes]", cmp.Or(b.MimeType, "application/octet-stream"), len(b.Data))
}

// ImageMime returns the normalized lowercase MIME type when b holds a raster image supported by multimodal models.
func (b Blob) ImageMime() (string, bool) {
	base, _, _ := strings.Cut(b.MimeType, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	switch base {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return base, true
	default:
		return "", false
	}
}

// JournalContent returns r.Content with b.ImageNote() appended for every blob in r.Blobs not already noted in r.Content.
func (r Result) JournalContent() string {
	if len(r.Blobs) == 0 {
		return r.Content
	}
	seen := make(map[string]int, len(r.Blobs))
	out := r.Content
	for _, b := range r.Blobs {
		note := b.ImageNote()
		have, ok := seen[note]
		if !ok {
			have = strings.Count(r.Content, note)
		}
		if have > 0 {
			seen[note] = have - 1
			continue
		}
		seen[note] = 0
		if out == "" {
			out = note
		} else {
			out += "\n" + note
		}
	}
	return out
}

// Provider offers tools.
type Provider interface {
	// List returns the tools of the provider, each with its Call.
	List(ctx context.Context) ([]Tool, error)
	// Call runs the tool name with the arguments; a name the provider does not offer is UnknownTool.
	Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error)
}

// ProviderFunc is the provider of the function that lists its tools.
type ProviderFunc func(ctx context.Context) ([]Tool, error)

// List returns the tools the function lists.
func (p ProviderFunc) List(ctx context.Context) ([]Tool, error) {
	return p(ctx)
}

// Call runs the tool name among the tools the function lists at the call, by the tool's own Call: the one place a
// name becomes a tool.
func (p ProviderFunc) Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error) {
	list, err := p(ctx)
	if err != nil {
		return Result{}, err
	}
	i := slices.IndexFunc(list, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return UnknownTool(name), nil
	}
	return list[i].Call(ctx, arguments)
}

// UnknownTool is the result of a call of a tool the provider does not offer.
func UnknownTool(name string) Result {
	return Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}
}

type callIndexKey struct{}

// WithCallIndex returns a context carrying the zero-based call index of a tool call within its step or round.
func WithCallIndex(ctx context.Context, index int) context.Context {
	return context.WithValue(ctx, callIndexKey{}, index)
}

// CallIndex returns the call index carried by ctx, and whether one was set.
func CallIndex(ctx context.Context) (int, bool) {
	idx, ok := ctx.Value(callIndexKey{}).(int)
	return idx, ok
}

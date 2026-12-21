// Package discovery gives the model the deferred tools of a provider through a search, a description and a call.
package discovery

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Limits bound what the discovery tells the model.
type Limits struct {
	// Search is the most tools one search returns.
	Search int
	// Listing is the most bytes of the lines of the servers' tools in the description of tool_search.
	Listing int
}

// The tools of the discovery.
const (
	toolSearch   = "tool_search"
	toolDescribe = "tool_describe"
	toolCall     = "tool_call"
)

// searchText is what the description of tool_search says before the servers.
const searchText = "Find tools of the connected servers by words of what they do, in English. It returns the name, " +
	"the description and the required arguments of each tool found. Read a tool's whole definition with " +
	"tool_describe, and call it with tool_call."

// Provider is the discovery of the deferred tools of inner within its limits.
type Provider struct {
	inner  tools.Provider
	limits Limits
}

// New returns the provider of the tools of inner that are not deferred and of the three tools that find, describe and
// call the deferred ones.
func New(inner tools.Provider, limits Limits) *Provider {
	return &Provider{inner: inner, limits: limits}
}

var _ tools.Provider = (*Provider)(nil)

// List returns the tools of inner that are not deferred, in their order, then the three tools of the discovery when
// inner has a deferred tool.
func (p *Provider) List(ctx context.Context) ([]tools.Tool, error) {
	all, err := p.inner.List(ctx)
	if err != nil {
		return nil, err
	}
	listed := slices.DeleteFunc(slices.Clone(all), func(t tools.Tool) bool { return t.Deferred })
	if len(listed) == len(all) {
		return listed, nil
	}
	return append(listed,
		tools.Tool{
			Name:        toolSearch,
			Description: searchText + "\nServers:\n" + p.listing(all),
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string",` +
				`"description":"English words of what the tool does"}},"required":["query"]}`),
		},
		tools.Tool{
			Name:        toolDescribe,
			Description: "Return the whole description and input schema of a tool tool_search found.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string",` +
				`"description":"The tool's name"}},"required":["name"]}`),
		},
		tools.Tool{
			Name:        toolCall,
			Description: "Call a tool tool_search found by its name, with arguments that fit its input schema.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string",` +
				`"description":"The tool's name"},"arguments":{"type":"object","description":"The tool's arguments"}},` +
				`"required":["name"]}`),
		},
	), nil
}

// listing returns one line for each group of the deferred tools of all, in the order of its first tool:
// "<group>: <name>, <name>", or "<group>: <n> tools" when those lines are longer than the listing limit.
func (p *Provider) listing(all []tools.Tool) string {
	var groups []string
	names := map[string][]string{}
	for _, t := range all {
		if !t.Deferred {
			continue
		}
		if _, ok := names[t.Group]; !ok {
			groups = append(groups, t.Group)
		}
		names[t.Group] = append(names[t.Group], t.Name)
	}
	lines := make([]string, 0, len(groups))
	for _, g := range groups {
		lines = append(lines, g+": "+strings.Join(names[g], ", "))
	}
	if text := strings.Join(lines, "\n"); len(text) <= p.limits.Listing {
		return text
	}
	for i, g := range groups {
		lines[i] = g + ": " + strconv.Itoa(len(names[g])) + " tools"
	}
	return strings.Join(lines, "\n")
}

// Call runs a tool of the discovery, or the tool name of inner. tool_describe and tool_call answer a name that is not
// a deferred tool of inner with an error result; tool_call checks the arguments against the tool's input schema
// before it calls the tool of inner.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	if name != toolSearch && name != toolDescribe && name != toolCall {
		return p.inner.Call(ctx, name, arguments)
	}
	all, err := p.inner.List(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	if name == toolSearch {
		return p.search(all, arguments)
	}
	var args struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	i := -1
	if json.Unmarshal(arguments, &args) == nil {
		i = slices.IndexFunc(all, func(t tools.Tool) bool { return t.Deferred && t.Name == args.Name })
	}
	if i < 0 {
		return tools.Result{Content: "No tool " + args.Name + ". Find tools with tool_search.", IsError: true}, nil
	}
	if name == toolCall {
		return p.call(ctx, all[i], args.Arguments)
	}
	text, err := json.Marshal(struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		InputSchema json.RawMessage `json:"input_schema"`
	}{Name: all[i].Name, Description: all[i].Description, InputSchema: all[i].Schema()})
	return tools.Result{Content: string(text)}, err
}

// call calls t of inner with the arguments, an empty object when there are none, after it checked them against the
// input schema of t: a schema that cannot be read, or arguments that do not fit it, are an error result.
func (p *Provider) call(ctx context.Context, t tools.Tool, arguments json.RawMessage) (tools.Result, error) {
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	wrong, unreadable := check(t, arguments)
	switch {
	case unreadable != nil:
		return tools.Result{Content: "the schema of " + t.Name + " cannot be read: " + unreadable.Error(), IsError: true}, nil //nolint:nilerr // a schema Duq cannot read is an error result for the model, not a failure of the core.
	case wrong != "":
		return tools.Result{Content: t.Name + ": " + wrong, IsError: true}, nil
	}
	return p.inner.Call(ctx, t.Name, arguments)
}

// cut is the most characters of a tool's description a search returns.
const cut = 500

// found is the record of a tool a search returns.
type found struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Required    []string `json:"required"`
}

// search returns the Search best of the deferred tools of all that the words of the query of the arguments find, by
// their score and then by their order, and the number of the others found: a word counts 3 when the name holds it, otherwise 1 when the description or the name of a
// top-level property of the input schema does.
func (p *Provider) search(all []tools.Tool, arguments json.RawMessage) (tools.Result, error) {
	var args struct {
		Query string `json:"query"`
	}
	var words []string
	if json.Unmarshal(arguments, &args) == nil {
		words = strings.FieldsFunc(strings.ToLower(args.Query), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
	}
	if len(words) == 0 {
		return tools.Result{Content: "tool_search takes query: words of what the tool does.", IsError: true}, nil
	}
	type scored struct {
		found
		score int
	}
	var matches []scored
	for _, t := range all {
		if !t.Deferred {
			continue
		}
		properties, required := fields(t)
		name := strings.ToLower(t.Name)
		text := strings.ToLower(t.Description + " " + strings.Join(properties, " "))
		score := 0
		for _, word := range words {
			switch {
			case strings.Contains(name, word):
				score += 3
			case strings.Contains(text, word):
				score++
			}
		}
		if score > 0 {
			description := []rune(t.Description)
			matches = append(matches, scored{
				found: found{Name: t.Name, Description: string(description[:min(len(description), cut)]), Required: required},
				score: score,
			})
		}
	}
	slices.SortStableFunc(matches, func(a, b scored) int { return b.score - a.score })
	shown := min(len(matches), p.limits.Search)
	records := make([]found, 0, shown)
	for _, m := range matches[:shown] {
		records = append(records, m.found)
	}
	text, err := json.Marshal(struct {
		Tools []found `json:"tools"`
		More  int     `json:"more"`
	}{Tools: records, More: len(matches) - shown})
	return tools.Result{Content: string(text)}, err
}

// fields returns the names of the top-level properties of the input schema of t and of the required ones, none of
// either when the schema cannot be read.
func fields(t tools.Tool) (properties, required []string) {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if json.Unmarshal(t.Schema(), &schema) != nil {
		return nil, nil
	}
	return slices.Collect(maps.Keys(schema.Properties)), schema.Required
}

// check returns why the arguments, which are JSON, do not fit the input schema of t, or "", and err when the schema
// does not unmarshal or resolve.
func check(t tools.Tool, arguments json.RawMessage) (reason string, err error) {
	var schema jsonschema.Schema
	if err := json.Unmarshal(t.Schema(), &schema); err != nil {
		return "", err
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return "", err
	}
	var instance any
	json.Unmarshal(arguments, &instance) //nolint:errcheck,gosec // the arguments are a JSON value of the call's own arguments.
	if err := resolved.Validate(instance); err != nil {
		return err.Error(), nil //nolint:nilerr // arguments that do not fit are the reason, not a failure of the schema.
	}
	return "", nil
}

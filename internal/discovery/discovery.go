// Package discovery gives the model the deferred tools of a provider through a search, a description and a call.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
	"github.com/google/jsonschema-go/jsonschema"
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

// Discovery is the discovery of tools within its limits, with the input schemas of its three tools.
type Discovery struct {
	limits                                   Limits
	searchSchema, describeSchema, callSchema json.RawMessage
}

// New returns the discovery of tools within limits, or why the input schemas of its tools cannot be built.
func New(limits Limits) (Discovery, error) {
	search, errSearch := toolschema.For[searchArguments](open)
	describe, errDescribe := toolschema.For[describeArguments](open)
	call, errCall := toolschema.For[callArguments](open)
	return Discovery{limits: limits, searchSchema: search, describeSchema: describe, callSchema: call},
		errors.Join(errSearch, errDescribe, errCall)
}

// Of returns the provider of the tools of inner that are not deferred, in their order, then, when inner has a deferred
// tool, of the three tools that find, describe and call the deferred ones it lists at that call.
func (d Discovery) Of(inner tools.Provider) tools.Provider {
	return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) {
		all, err := inner.List(ctx)
		if err != nil {
			return nil, err
		}
		listed := slices.DeleteFunc(slices.Clone(all), func(t tools.Tool) bool { return t.Deferred })
		if len(listed) == len(all) {
			return listed, nil
		}
		deferred := slices.DeleteFunc(slices.Clone(all), func(t tools.Tool) bool { return !t.Deferred })
		return append(listed,
			tools.Tool{
				Name:        toolSearch,
				Description: searchText + "\nServers:\n" + d.listing(deferred),
				InputSchema: d.searchSchema,
				Call: func(_ context.Context, arguments json.RawMessage) (tools.Result, error) {
					return d.search(deferred, arguments)
				},
			},
			tools.Tool{
				Name:        toolDescribe,
				Description: "Return the whole description and input schema of a tool tool_search found.",
				InputSchema: d.describeSchema,
				Call:        named(toolDescribe, deferred, describe),
			},
			tools.Tool{
				Name:        toolCall,
				Description: "Call a tool tool_search found by its name, with arguments that fit its input schema.",
				InputSchema: d.callSchema,
				Call:        named(toolCall, deferred, call),
			},
		), nil
	})
}

// open leaves the schema of a tool of the discovery open to properties it does not name, as it always was.
func open(s *jsonschema.Schema) { s.AdditionalProperties = nil }

// searchArguments are the arguments of tool_search.
type searchArguments struct {
	Query string `json:"query" jsonschema:"English words of what the tool does"`
}

// describeArguments are the arguments of tool_describe.
type describeArguments struct {
	Name string `json:"name" jsonschema:"The tool's name"`
}

// callArguments are the arguments of tool_call, and, without the tool's arguments, of tool_describe.
type callArguments struct {
	Name      string          `json:"name" jsonschema:"The tool's name"`
	Arguments json.RawMessage `json:"arguments,omitempty" jsonschema:"The tool's arguments"`
}

// listing returns one line for each group of the deferred tools, in the order of its first tool:
// "<group>: <name>, <name>", or "<group>: <n> tools" ("1 tool" for one) when those lines are longer than the listing limit.
func (d Discovery) listing(deferred []tools.Tool) string {
	var groups []string
	names := map[string][]string{}
	for _, t := range deferred {
		if _, ok := names[t.Group]; !ok {
			groups = append(groups, t.Group)
		}
		names[t.Group] = append(names[t.Group], t.Name)
	}
	lines := make([]string, 0, len(groups))
	for _, g := range groups {
		lines = append(lines, g+": "+strings.Join(names[g], ", "))
	}
	if text := strings.Join(lines, "\n"); len(text) <= d.limits.Listing {
		return text
	}
	for i, g := range groups {
		lines[i] = g + ": " + strconv.Itoa(len(names[g])) + " tools"
		if len(names[g]) == 1 {
			lines[i] = g + ": 1 tool"
		}
	}
	return strings.Join(lines, "\n")
}

// named returns the call of the tool name of the discovery, describe or call: it gives act the deferred tool the
// arguments name, with the arguments they hold for it, and answers a name that is no deferred tool with an error
// result.
func named(
	name string, deferred []tools.Tool, act func(context.Context, tools.Tool, json.RawMessage) (tools.Result, error),
) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
		var args callArguments
		if err := json.Unmarshal(arguments, &args); err != nil {
			return tools.Result{Content: "The arguments of " + name + " are not JSON: " + err.Error(), IsError: true}, nil //nolint:nilerr // arguments the model wrote wrong are an error result for the model, not a failure of the core.
		}
		i := slices.IndexFunc(deferred, func(t tools.Tool) bool { return t.Name == args.Name })
		if i < 0 {
			return tools.Result{Content: "No tool " + args.Name + ". Find tools with tool_search.", IsError: true}, nil
		}
		return act(ctx, deferred[i], tools.Arguments(string(args.Arguments)))
	}
}

// describe returns the whole description and input schema of t.
func describe(_ context.Context, t tools.Tool, _ json.RawMessage) (tools.Result, error) {
	text, err := json.Marshal(struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		InputSchema json.RawMessage `json:"input_schema"`
	}{Name: t.Name, Description: t.Description, InputSchema: t.Schema()})
	return tools.Result{Content: string(text)}, err
}

// call calls t with the arguments after it checked them against the input schema of t: arguments that do not fit it
// are an error result, and a schema that cannot be read, which no provider keeps, is the error.
func call(ctx context.Context, t tools.Tool, arguments json.RawMessage) (tools.Result, error) {
	wrong, err := toolschema.Check(t.Schema(), arguments)
	switch {
	case err != nil:
		return tools.Result{}, fmt.Errorf("the schema of %s cannot be read: %w", t.Name, err)
	case wrong != "":
		return tools.Result{Content: t.Name + ": " + wrong, IsError: true}, nil
	}
	return t.Call(ctx, arguments)
}

// cut is the most characters of a tool's description a search returns.
const cut = 500

// found is the record of a tool a search returns, and its score, which the search orders by.
type found struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Required    []string `json:"required"`
	score       int
}

// search returns the Search best of the deferred tools that the words of the query of the arguments find, by
// their score and then by their order, and the number of the others found: a word counts 3 when the name holds it, otherwise 1 when the description or the name of a
// top-level property of the input schema does.
func (d Discovery) search(deferred []tools.Tool, arguments json.RawMessage) (tools.Result, error) {
	var args searchArguments
	var words []string
	if json.Unmarshal(arguments, &args) == nil {
		words = strings.FieldsFunc(strings.ToLower(args.Query), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
	}
	if len(words) == 0 {
		return tools.Result{Content: "tool_search takes query: words of what the tool does.", IsError: true}, nil
	}
	matches := []found{}
	for _, t := range deferred {
		properties, required, err := fields(t)
		if err != nil {
			return tools.Result{}, err
		}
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
			matches = append(matches, found{
				Name: t.Name, Description: string(description[:min(len(description), cut)]), Required: required, score: score,
			})
		}
	}
	slices.SortStableFunc(matches, func(a, b found) int { return b.score - a.score })
	shown := min(len(matches), d.limits.Search)
	text, err := json.Marshal(struct {
		Tools []found `json:"tools"`
		More  int     `json:"more"`
	}{Tools: matches[:shown], More: len(matches) - shown})
	return tools.Result{Content: string(text)}, err
}

// fields returns the names of the top-level properties of the input schema of t and of the required ones.
func fields(t tools.Tool) (properties, required []string, err error) {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(t.Schema(), &schema); err != nil {
		return nil, nil, fmt.Errorf("the schema of %s cannot be read: %w", t.Name, err)
	}
	return slices.Collect(maps.Keys(schema.Properties)), schema.Required, nil
}

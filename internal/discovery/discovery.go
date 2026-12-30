// Package discovery gives the model the deferred tools of a source through a search, a description and a call.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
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

// notReadYet is what the description of tool_search says for a server whose tools are not in memory yet.
const notReadYet = "not read yet, a search reads it"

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

// Of returns the provider of the tools of inner, then, when inner has at least one group, of the three tools that
// find, describe and call the tools of those groups without asking any server at list time.
func (d Discovery) Of(inner tools.Source) tools.Provider {
	return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) {
		listed, err := inner.List(ctx)
		if err != nil {
			return nil, err
		}
		groups, err := inner.Groups(ctx)
		if err != nil {
			return nil, err
		}
		if len(groups) == 0 {
			return slices.Clone(listed), nil
		}
		return append(slices.Clone(listed),
			tools.Tool{
				Name:        toolSearch,
				Description: searchText + "\nServers:\n" + d.listing(groups),
				InputSchema: d.searchSchema,
				Call: func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
					return d.search(ctx, groups, arguments)
				},
			},
			tools.Tool{
				Name:        toolDescribe,
				Description: "Return the whole description and input schema of a tool tool_search found.",
				InputSchema: d.describeSchema,
				Call: named(toolDescribe, groups, func(_ context.Context, t tools.Tool, _ json.RawMessage) (tools.Result, error) {
					return describe(groups, t)
				}),
			},
			tools.Tool{
				Name:        toolCall,
				Description: "Call a tool tool_search found by its name, with arguments that fit its input schema.",
				InputSchema: d.callSchema,
				Call:        named(toolCall, groups, call),
			},
		), nil
	})
}

// open leaves the schema of a tool of the discovery open to properties it does not name, as it always was.
func open(s *jsonschema.Schema) { s.AdditionalProperties = nil }

// searchArguments are the arguments of tool_search.
type searchArguments struct {
	Query  string `json:"query" jsonschema:"English words of what the tool does"`
	Server string `json:"server,omitempty" jsonschema:"Optional server name to search only that server"`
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

// noteSuffix returns " [<note>]" when g.Note has non-space characters, and "" otherwise.
func noteSuffix(g tools.Group) string {
	if note := strings.TrimSpace(g.Note); note != "" {
		return " [" + note + "]"
	}
	return ""
}

// listing returns one line for each group, in order: "<group>: <name>, <name>" when its tools are held and
// "<group>: not read yet, a search reads it" when not, ending with " [<note>]" when g.Note is non-empty; when those
// lines are longer than the listing limit, held groups become "<group>: <n> tools" ("1 tool" for one).
func (d Discovery) listing(groups []tools.Group) string {
	lines := make([]string, len(groups))
	for i, g := range groups {
		suffix := noteSuffix(g)
		if g.Held == nil {
			lines[i] = g.Name + ": " + notReadYet + suffix
			continue
		}
		names := make([]string, len(g.Held))
		for j, t := range g.Held {
			names[j] = t.Name
		}
		lines[i] = g.Name + ": " + strings.Join(names, ", ") + suffix
	}
	if text := strings.Join(lines, "\n"); len(text) <= d.limits.Listing {
		return text
	}
	for i, g := range groups {
		if g.Held == nil {
			continue
		}
		count := strconv.Itoa(len(g.Held)) + " tools"
		if len(g.Held) == 1 {
			count = "1 tool"
		}
		lines[i] = g.Name + ": " + count + noteSuffix(g)
	}
	return strings.Join(lines, "\n")
}

// named returns the call of the tool name of the discovery, describe or call: it resolves the tool in groups via
// tools.Find, gives act the tool with the arguments they hold for it, answers a server refusal as an error result, and
// answers a name that is not found with an error result.
func named(
	name string, groups []tools.Group, act func(context.Context, tools.Tool, json.RawMessage) (tools.Result, error),
) func(context.Context, json.RawMessage) (tools.Result, error) {
	return func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
		var args callArguments
		if err := json.Unmarshal(arguments, &args); err != nil {
			return tools.Result{Content: "The arguments of " + name + " are not JSON: " + err.Error(), IsError: true}, nil //nolint:nilerr // arguments the model wrote wrong are an error result for the model, not a failure of the core.
		}
		tool, refused, found, err := tools.Find(ctx, groups, args.Name)
		switch {
		case err != nil:
			return tools.Result{}, err
		case refused != "":
			return tools.Result{Content: refused, IsError: true}, nil
		case !found:
			return tools.Result{Content: "No tool " + args.Name + ". Find tools with tool_search.", IsError: true}, nil
		}
		return act(ctx, tool, tools.Arguments(string(args.Arguments)))
	}
}

// describe returns the whole description, input schema, and optional group instructions of t.
func describe(groups []tools.Group, t tools.Tool) (tools.Result, error) {
	text, err := json.Marshal(struct {
		Name         string          `json:"name"`
		Description  string          `json:"description"`
		InputSchema  json.RawMessage `json:"input_schema"`
		Instructions string          `json:"instructions,omitempty"`
	}{Name: t.Name, Description: t.Description, InputSchema: t.Schema(), Instructions: instructionsOf(groups, t.Name)})
	return tools.Result{Content: string(text)}, err
}

// instructionsOf returns the trimmed instructions of the group of toolName, or empty.
func instructionsOf(groups []tools.Group, toolName string) string {
	groupName, _ := tools.GroupOf(toolName)
	for _, g := range groups {
		if g.Name == groupName && g.Instructions != nil {
			return strings.TrimSpace(g.Instructions())
		}
	}
	return ""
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

// failedServer is a group whose server did not answer during a search.
type failedServer struct {
	Server string `json:"server"`
	Error  string `json:"error"`
}

// groupRead holds the outcome of reading one group during a search.
type groupRead struct {
	tools   []tools.Tool
	refused string
	err     error
}

// readGroups reads every group in targets side-by-side and returns their outcomes in target order.
func readGroups(ctx context.Context, targets []tools.Group) []groupRead {
	results := make([]groupRead, len(targets))
	var wg sync.WaitGroup
	for i, g := range targets {
		wg.Add(1)
		go func(i int, g tools.Group) {
			defer wg.Done()
			if g.Read != nil {
				results[i].tools, results[i].refused, results[i].err = g.Read(ctx)
				return
			}
			results[i].tools = g.Held
		}(i, g)
	}
	wg.Wait()
	return results
}

// selectTargets returns the groups to search for server (all groups when empty), or an error text naming the groups.
func selectTargets(groups []tools.Group, server string) ([]tools.Group, string) {
	if server == "" {
		return groups, ""
	}
	i := slices.IndexFunc(groups, func(g tools.Group) bool { return g.Name == server })
	if i < 0 {
		names := make([]string, len(groups))
		for j, g := range groups {
			names[j] = g.Name
		}
		return nil, "No server " + server + ". Connected servers: " + strings.Join(names, ", ") + "."
	}
	return groups[i : i+1], ""
}

// scoreTools scores available tools against words and returns those with a positive score, ordered by score then list order.
func scoreTools(available []tools.Tool, words []string) ([]found, error) {
	matches := []found{}
	for _, t := range available {
		properties, required, err := toolschema.Read(t.Schema())
		if err != nil {
			return nil, fmt.Errorf("the schema of %s cannot be read: %w", t.Name, err)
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
	return matches, nil
}

// search returns the Search best of the tools in the target groups that the words of the query find, by their score
// and then by their order, and the number of the others found: a word counts 3 when the name holds it, otherwise 1
// when the description or the name of a top-level property of the input schema does.
func (d Discovery) search(ctx context.Context, groups []tools.Group, arguments json.RawMessage) (tools.Result, error) {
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
	targets, missing := selectTargets(groups, args.Server)
	if missing != "" {
		return tools.Result{Content: missing, IsError: true}, nil
	}
	results := readGroups(ctx, targets)
	var available []tools.Tool
	var failed []failedServer
	readOK := 0
	for i, r := range results {
		switch {
		case r.err != nil:
			return tools.Result{}, r.err
		case r.refused != "":
			failed = append(failed, failedServer{Server: targets[i].Name, Error: r.refused})
		default:
			readOK++
			available = append(available, r.tools...)
		}
	}
	matches, err := scoreTools(available, words)
	if err != nil {
		return tools.Result{}, err
	}
	shown := min(len(matches), d.limits.Search)
	text, err := json.Marshal(struct {
		Tools        []found           `json:"tools"`
		More         int               `json:"more"`
		Instructions map[string]string `json:"instructions,omitempty"`
		Failed       []failedServer    `json:"failed,omitempty"`
	}{Tools: matches[:shown], More: len(matches) - shown, Instructions: groupInstructions(targets, results), Failed: failed})
	return tools.Result{Content: string(text), IsError: readOK == 0 && len(failed) > 0}, err
}

// groupInstructions returns the non-empty instructions of each target group that answered without refusal.
func groupInstructions(targets []tools.Group, results []groupRead) map[string]string {
	var out map[string]string
	for i, r := range results {
		if r.refused != "" || targets[i].Instructions == nil {
			continue
		}
		if text := strings.TrimSpace(targets[i].Instructions()); text != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[targets[i].Name] = text
		}
	}
	return out
}

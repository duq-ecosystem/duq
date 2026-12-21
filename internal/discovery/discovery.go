// Package discovery gives the model the deferred tools of a provider through a search, a description and a call.
package discovery

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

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

type provider struct {
	inner  tools.Provider
	limits Limits
}

// New returns the provider of the tools of inner that are not deferred and of the three tools that find, describe and
// call the deferred ones.
func New(inner tools.Provider, limits Limits) tools.Provider {
	return &provider{inner: inner, limits: limits}
}

// List returns the tools of inner that are not deferred, in their order, then the three tools of the discovery when
// inner has a deferred tool.
func (p *provider) List(ctx context.Context) ([]tools.Tool, error) {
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
func (p *provider) listing(all []tools.Tool) string {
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

func (p *provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	return p.inner.Call(ctx, name, arguments)
}

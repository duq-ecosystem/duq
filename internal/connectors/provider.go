package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The tools that manage the connectors.
const (
	toolSearch   = "connectors_search"
	toolList     = "connectors_list"
	toolConnect  = "connectors_connect"
	toolSetTools = "connectors_set_tools"
	toolRefresh  = "connectors_refresh"
	toolRemove   = "connectors_remove"
)

// asksFirst tells the model how a tool of a server runs and how its key is given.
const asksFirst = " Every tool of a connected server asks the owner before each call until the owner says it may run " +
	"freely. A key is never taken from the conversation: the owner sends /key <connector> <key> to Duq."

// managing returns the tools that manage the connectors, in their order.
func managing() []tools.Tool {
	return []tools.Tool{
		{
			Name: toolSearch,
			Description: "Search the MCP servers Duq can connect: the servers shipped with Duq that are not connected " +
				"yet, then the servers of the official MCP Registry whose name has the query. An empty query lists " +
				"the shipped servers only." + asksFirst,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string",` +
				`"description":"Words of the server's name; may be empty"}}}`),
		},
		{
			Name:        toolList,
			Description: "List the connected MCP servers with their addresses and their tools with their states." + asksFirst,
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
		},
		{
			Name: toolConnect,
			Description: "Connect an MCP server: a name connectors_search returned, or an https:// address. The owner " +
				"confirms it first." + asksFirst,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"server":{"type":"string",` +
				`"description":"A name connectors_search returned, or an https:// address"}},"required":["server"]}`),
			Consequences: true,
		},
		{
			Name: toolSetTools,
			Description: "Set how tools of a connected server run: asks (each call waits for the owner's " +
				"confirmation), free (runs at once) or off (not given to the model). The owner confirms it first." + asksFirst,
			InputSchema: json.RawMessage(`{"type":"object","properties":{` +
				`"connector":{"type":"string","description":"The connector's name"},` +
				`"tools":{"type":"array","items":{"type":"string"},"description":"The tools' names as the server names them; empty for all"},` +
				`"state":{"type":"string","enum":["asks","free","off"]}},"required":["connector","state"]}`),
			Consequences: true,
		},
		{
			Name: toolRefresh,
			Description: "Read the tools of a connected server again and tell what is new, changed and gone. A new or " +
				"changed tool asks the owner again." + asksFirst,
			InputSchema: json.RawMessage(`{"type":"object","properties":{` +
				`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
		},
		{
			Name:        toolRemove,
			Description: "Remove a connected server with its tools and its key. The owner confirms it first." + asksFirst,
			InputSchema: json.RawMessage(`{"type":"object","properties":{` +
				`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
			Consequences: true,
		},
	}
}

// Provider gives the model the tools that manage the connectors and the tools of the connected servers.
type Provider struct {
	manager *Manager
}

var _ tools.Provider = (*Provider)(nil)

// NewProvider returns the provider of the tools of the connectors manager manages.
func NewProvider(manager *Manager) *Provider {
	return &Provider{manager: manager}
}

// List returns the tools that manage the connectors, then the tools of every connected server that are not off.
func (p *Provider) List(ctx context.Context) ([]tools.Tool, error) {
	list := managing()
	var wrong error
	err := p.each(ctx, func(c Connector, t Tool) bool {
		u, err := url.Parse(c.URL)
		if err != nil {
			wrong = err
			return true
		}
		list = append(list, tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: t.State == Asks,
			Card: serverCard(c.Title, u.Host, t),
		})
		return false
	})
	return list, errors.Join(err, wrong)
}

// cardLength is the most characters of a server's text Duq shows in a line: the first line of a description, a
// title.
const cardLength = 200

// leftOutNames is the most names of tools left out that a text names; past it the text counts them.
const leftOutNames = 10

// chars returns s cut at n characters.
func chars(s string, n int) string {
	if runes := []rune(s); len(runes) > n {
		return string(runes[:n])
	}
	return s
}

// firstLine returns the first line of a server's description, cut at cardLength characters.
func firstLine(description string) string {
	first, _, _ := strings.Cut(description, "\n")
	return chars(first, cardLength)
}

// leftOutLine returns the line that names the tools left out, each cut at toolNameLength characters, or counts them
// when there are more than leftOutNames.
func leftOutLine(left []string) string {
	if len(left) > leftOutNames {
		return fmt.Sprintf("Left out: %d tools", len(left))
	}
	shown := make([]string, 0, len(left))
	for _, name := range left {
		if cut := chars(name, toolNameLength); cut != name {
			name = cut + "…"
		}
		shown = append(shown, name)
	}
	return "Left out: " + strings.Join(shown, ", ")
}

// serverCard returns the card of a call of the tool t of the connector titled title at host: the connector, its host
// and the tool, then the first line of the server's description, cut at cardLength characters.
func serverCard(title, host string, t Tool) func(json.RawMessage) string {
	return func(json.RawMessage) string {
		return title + " (" + host + "): " + t.Name + "\n" + firstLine(t.Description)
	}
}

// each calls visit with every tool that is not off of every connector, by the connector's name and the tool's
// position, until visit returns true.
func (p *Provider) each(ctx context.Context, visit func(Connector, Tool) bool) error {
	list, err := p.manager.store.List(ctx)
	if err != nil {
		return err
	}
	for _, c := range list {
		kept, err := p.manager.store.Tools(ctx, c.Name)
		if err != nil {
			return err
		}
		for _, t := range kept {
			if t.State != Off && visit(c, t) {
				return nil
			}
		}
	}
	return nil
}

// Call runs the tool name with the arguments; an unknown name is an error.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	list := managing()
	i := slices.IndexFunc(list, func(t tools.Tool) bool { return t.Name == name })
	if i < 0 {
		return p.serverCall(ctx, name, arguments)
	}
	if wrong := wrongArguments(list[i], arguments); wrong != "" {
		return tools.Result{Content: wrong}, nil
	}
	var args struct {
		Query     string   `json:"query"`
		Server    string   `json:"server"`
		Connector string   `json:"connector"`
		Tools     []string `json:"tools"`
		State     string   `json:"state"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return tools.Result{Content: "invalid arguments: " + err.Error(), IsError: true}, nil
	}
	m := p.manager
	var text string
	var err error
	switch name {
	case toolSearch:
		text, err = m.Search(ctx, args.Query)
	case toolList:
		text, err = m.List(ctx)
	case toolConnect:
		text, err = m.Connect(ctx, args.Server)
	case toolSetTools:
		text, err = m.SetTools(ctx, args.Connector, args.Tools, args.State)
	case toolRefresh:
		text, err = m.Refresh(ctx, args.Connector)
	case toolRemove:
		text, err = m.Remove(ctx, args.Connector)
	}
	return tools.Result{Content: text}, err
}

// wrongArguments returns, for arguments that are not a JSON object, hold a key the schema of tool does not name, or
// lack one it requires or give it empty, "<tool> takes <its arguments>; <what is wrong>."; otherwise "".
func wrongArguments(tool tools.Tool, arguments json.RawMessage) string {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		panic(fmt.Sprintf("the schema of %s: %v", tool.Name, err))
	}
	takes := "no arguments"
	if len(schema.Properties) > 0 {
		takes = strings.Join(slices.Sorted(maps.Keys(schema.Properties)), ", ")
	}
	wrong := func(what string) string { return tool.Name + " takes " + takes + "; " + what + "." }
	var args map[string]any
	if json.Unmarshal(arguments, &args) != nil {
		return wrong("the arguments are not a JSON object")
	}
	for _, key := range slices.Sorted(maps.Keys(args)) {
		if _, ok := schema.Properties[key]; !ok {
			return wrong("it does not take " + key)
		}
	}
	for _, key := range schema.Required {
		if value, ok := args[key].(string); !ok || value == "" {
			return wrong(key + " is missing or empty")
		}
	}
	return ""
}

// serverCall calls the tool name of a connected server with the arguments; a server that fails, or asks for a
// sign-in again, is an error result, and an unknown name is an error.
func (p *Provider) serverCall(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	var found bool
	var connector Connector
	var tool Tool
	err := p.each(ctx, func(c Connector, t Tool) bool {
		connector, tool, found = c, t, toolName(c.Name, t.Name) == name
		return found
	})
	if err != nil {
		return tools.Result{}, err
	}
	if !found {
		return tools.Result{}, fmt.Errorf("unknown tool %q", name)
	}
	server, err := p.manager.server(ctx, connector)
	if err != nil {
		return tools.Result{}, err
	}
	res, err := p.manager.client.Call(ctx, server, tool.Name, arguments)
	if errors.Is(err, mcp.ErrUnauthorized) {
		text, err := p.manager.unauthorized(ctx, connector, true)
		return tools.Result{Content: text, IsError: true}, err
	}
	var past mcp.TooLarge
	switch {
	case errors.As(err, &past):
		return tools.Result{Content: connector.Title + " " + past.Error(), IsError: true}, nil
	case err != nil:
		return tools.Result{Content: connector.Title + " did not answer: " + p.manager.told(err), IsError: true}, nil
	}
	return res, nil
}

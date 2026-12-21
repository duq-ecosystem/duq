package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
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

// managingTools returns the tools that manage the connectors, in their order.
func (p *Provider) managingTools() []tools.Tool {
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
			Card:         p.connectCard,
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
			Card:         p.setToolsCard,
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
	// managing holds the tools that manage the connectors, in their order, and parsed each of them by its name.
	managing []tools.Tool
	parsed   map[string]parsedTool
}

// parsedTool is a tool that manages the connectors with what its schema names: the keys it takes and the ones it
// requires.
type parsedTool struct {
	tool       tools.Tool
	Properties map[string]json.RawMessage `json:"properties"`
	Required   []string                   `json:"required"`
}

var _ tools.Provider = (*Provider)(nil)

// NewProvider returns the provider of the tools of the connectors manager manages.
func NewProvider(manager *Manager) *Provider {
	p := &Provider{manager: manager, parsed: map[string]parsedTool{}}
	p.managing = p.managingTools()
	for _, tool := range p.managing {
		parsed := parsedTool{tool: tool}
		if err := json.Unmarshal(tool.InputSchema, &parsed); err != nil {
			panic(fmt.Sprintf("the schema of %s: %v", tool.Name, err))
		}
		p.parsed[tool.Name] = parsed
	}
	return p
}

// List returns the tools that manage the connectors, then the tools of every connected server that are not off,
// deferred, each of the group of its connector's name.
func (p *Provider) List(ctx context.Context) ([]tools.Tool, error) {
	list := slices.Clone(p.managing)
	kept, err := p.manager.Tools(ctx)
	for _, k := range kept {
		c, t := k.Connector, k.Tool
		list = append(list, tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: t.State == connectors.Asks,
			Card: serverCard(c, t), Deferred: true, Group: c.Name,
		})
	}
	return list, err
}

// cardLine is the most characters of the first line of a server's description on the card of its tool.
const cardLine = 200

// serverCard returns the card of the tool t of the server of c: the connector's title, its host and the tool, then
// the first line of the tool's description cut at cardLine characters; the arguments are frozen as they are given.
func serverCard(c connectors.Connector, t connectors.Tool) func(context.Context, json.RawMessage) (string, json.RawMessage, error) {
	return func(_ context.Context, arguments json.RawMessage) (string, json.RawMessage, error) {
		u, err := url.Parse(c.URL)
		if err != nil {
			return "", nil, err
		}
		first, _, _ := strings.Cut(t.Description, "\n")
		if line := []rune(first); len(line) > cardLine {
			first = string(line[:cardLine])
		}
		return c.Title + " (" + u.Host + "): " + t.Name + "\n" + first, arguments, nil
	}
}

// ServerTool is a kept tool of a connected server with its connector.
type ServerTool struct {
	Connector connectors.Connector
	Tool      connectors.Tool
}

// Tools returns every kept tool that is not off of every connector, by the connector's name and the tool's position.
func (m *Manager) Tools(ctx context.Context) ([]ServerTool, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []ServerTool
	for _, c := range list {
		kept, err := m.toolStore.Tools(ctx, c.Name)
		if err != nil {
			return nil, err
		}
		for _, t := range kept {
			if t.State != connectors.Off {
				out = append(out, ServerTool{Connector: c, Tool: t})
			}
		}
	}
	return out, nil
}

// Call runs the tool name with the arguments; a name that is no tool is the result of an unknown tool. An approved
// connection connects the connector its card resolved.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	if _, ok := p.parsed[name]; !ok {
		return p.manager.Call(ctx, name, arguments)
	}
	if name == toolConnect {
		var frozen struct {
			Connector connectors.Connector `json:"connector"`
		}
		if err := json.Unmarshal(arguments, &frozen); err != nil {
			return tools.Result{}, err
		}
		text, err := p.manager.connect(ctx, frozen.Connector)
		return tools.Result{Content: text}, err
	}
	var args struct {
		Query     string   `json:"query"`
		Connector string   `json:"connector"`
		Tools     []string `json:"tools"`
		State     string   `json:"state"`
	}
	if wrong := p.parse(name, arguments, &args); wrong != "" {
		return tools.Result{Content: wrong}, nil
	}
	m := p.manager
	var text string
	var err error
	switch name {
	case toolSearch:
		text, err = m.Search(ctx, args.Query)
	case toolList:
		text, err = m.List(ctx)
	case toolSetTools:
		text, err = m.SetTools(ctx, args.Connector, args.Tools, args.State)
	case toolRefresh:
		text, err = m.Refresh(ctx, args.Connector)
	case toolRemove:
		text, err = m.Remove(ctx, args.Connector)
	}
	return tools.Result{Content: text}, err
}

// parse reads the arguments of the managing tool name into args, and returns why the arguments are wrong, or "".
func (p *Provider) parse(name string, arguments json.RawMessage, args any) string {
	if wrong := p.parsed[name].wrong(arguments); wrong != "" {
		return wrong
	}
	if err := json.Unmarshal(arguments, args); err != nil {
		return "invalid arguments: " + err.Error()
	}
	return ""
}

// connectCard resolves the server of the arguments as Connect does, and returns the card of its connection and the
// arguments with the resolved connector, or why Duq does not connect it.
func (p *Provider) connectCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, error) {
	var args struct {
		Server string `json:"server"`
	}
	if wrong := p.parse(toolConnect, arguments, &args); wrong != "" {
		return wrong, nil, nil
	}
	c, _, refused, err := p.manager.connector(ctx, args.Server)
	if refused != "" || err != nil {
		return refused, nil, err
	}
	card := "Connect " + c.Title + " — " + c.URL + " (" + c.Transport + ")"
	var asks []string
	for _, h := range asked(c.Headers) {
		asks = append(asks, h.Name)
	}
	if len(asks) > 0 {
		card += "\nAsks for: " + strings.Join(asks, ", ")
	}
	frozen, err := json.Marshal(map[string]any{"server": args.Server, "connector": c})
	return card, frozen, err
}

// setToolsCard returns the tool's description as the card, and the arguments with the names of every tool of the
// connector when they name none.
func (p *Provider) setToolsCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, error) {
	var args struct {
		Connector string   `json:"connector"`
		Tools     []string `json:"tools"`
		State     string   `json:"state"`
	}
	if wrong := p.parse(toolSetTools, arguments, &args); wrong != "" {
		return wrong, nil, nil
	}
	_, named, err := p.manager.named(ctx, args.Connector, args.Tools)
	if errors.Is(err, connectors.ErrNotFound) {
		return notConnected(args.Connector), nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	args.Tools = named
	frozen, err := json.Marshal(args)
	return p.parsed[toolSetTools].tool.Description, frozen, err
}

// wrong returns, for arguments that are not a JSON object, hold a key the schema of the tool does not name, or lack one
// it requires or give it empty, "<tool> takes <its arguments>; <what is wrong>."; otherwise "".
func (t parsedTool) wrong(arguments json.RawMessage) string {
	takes := "no arguments"
	if len(t.Properties) > 0 {
		takes = strings.Join(slices.Sorted(maps.Keys(t.Properties)), ", ")
	}
	wrong := func(what string) string { return t.tool.Name + " takes " + takes + "; " + what + "." }
	var args map[string]any
	if json.Unmarshal(arguments, &args) != nil {
		return wrong("the arguments are not a JSON object")
	}
	for _, key := range slices.Sorted(maps.Keys(args)) {
		if _, ok := t.Properties[key]; !ok {
			return wrong("it does not take " + key)
		}
	}
	for _, key := range t.Required {
		if value, ok := args[key].(string); !ok || value == "" {
			return wrong(key + " is missing or empty")
		}
	}
	return ""
}

// Call calls the tool name of a connected server with the arguments; a name that is no tool is the result of an
// unknown tool, and a server that fails, or asks for a sign-in again, is an error result.
func (m *Manager) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	kept, err := m.Tools(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	i := slices.IndexFunc(kept, func(k ServerTool) bool { return toolName(k.Connector.Name, k.Tool.Name) == name })
	if i < 0 {
		return tools.UnknownTool(name), nil
	}
	connector, tool := kept[i].Connector, kept[i].Tool
	server, err := m.vault.server(ctx, connector)
	if err != nil {
		return tools.Result{}, err
	}
	res, err := m.client.Call(ctx, server, tool.Name, arguments)
	if errors.Is(err, connectors.ErrUnauthorized) {
		text, err := m.unauthorized(ctx, connector, true)
		return tools.Result{Content: text, IsError: true}, err
	}
	if errors.Is(err, connectors.ErrTooLarge) {
		return tools.Result{Content: connector.Title + " " + err.Error(), IsError: true}, nil
	}
	if err != nil {
		return tools.Result{Content: connector.Title + " did not answer: " + err.Error(), IsError: true}, nil //nolint:nilerr // a server that fails is a tool error for the model, not a failure of the core.
	}
	return res, nil
}

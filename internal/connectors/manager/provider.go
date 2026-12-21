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

// managing returns the tools that manage the connectors, in their order.
func (p *Provider) managing() []tools.Tool {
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
}

var _ tools.Provider = (*Provider)(nil)

// NewProvider returns the provider of the tools of the connectors manager manages.
func NewProvider(manager *Manager) *Provider {
	return &Provider{manager: manager}
}

// List returns the tools that manage the connectors, then the tools of every connected server that are not off,
// deferred, each of the group of its connector's name.
func (p *Provider) List(ctx context.Context) ([]tools.Tool, error) {
	list := p.managing()
	err := p.each(ctx, func(c connectors.Connector, t connectors.Tool) bool {
		list = append(list, tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: t.State == connectors.Asks,
			Card: serverCard(c, t), Deferred: true, Group: c.Name,
		})
		return false
	})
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

// each calls visit with every tool that is not off of every connector, by the connector's name and the tool's
// position, until visit returns true.
func (p *Provider) each(ctx context.Context, visit func(connectors.Connector, connectors.Tool) bool) error {
	list, err := p.manager.store.List(ctx)
	if err != nil {
		return err
	}
	for _, c := range list {
		kept, err := p.manager.toolStore.Tools(ctx, c.Name)
		if err != nil {
			return err
		}
		for _, t := range kept {
			if t.State != connectors.Off && visit(c, t) {
				return nil
			}
		}
	}
	return nil
}

// Call runs the tool name with the arguments; an unknown name is an error. An approved connection connects the
// connector its card resolved.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	if !slices.ContainsFunc(p.managing(), func(t tools.Tool) bool { return t.Name == name }) {
		return p.serverCall(ctx, name, arguments)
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
	if _, wrong := p.parse(name, arguments, &args); wrong != "" {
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

// parse reads the arguments of the managing tool name into args, and returns the tool and why the arguments are
// wrong, or "".
func (p *Provider) parse(name string, arguments json.RawMessage, args any) (tools.Tool, string) {
	list := p.managing()
	tool := list[slices.IndexFunc(list, func(t tools.Tool) bool { return t.Name == name })]
	if wrong := wrongArguments(tool, arguments); wrong != "" {
		return tool, wrong
	}
	if err := json.Unmarshal(arguments, args); err != nil {
		return tool, "invalid arguments: " + err.Error()
	}
	return tool, ""
}

// connectCard resolves the server of the arguments as Connect does, and returns the card of its connection and the
// arguments with the resolved connector, or why Duq does not connect it.
func (p *Provider) connectCard(ctx context.Context, arguments json.RawMessage) (string, json.RawMessage, error) {
	var args struct {
		Server string `json:"server"`
	}
	if _, wrong := p.parse(toolConnect, arguments, &args); wrong != "" {
		return wrong, nil, nil
	}
	c, refused, err := p.manager.connector(ctx, args.Server)
	if refused != "" || err != nil {
		return refused, nil, err
	}
	card := "Connect " + c.Title + " — " + c.URL + " (" + c.Transport + ")"
	var asks []string
	for _, h := range c.Headers {
		if h.Required && asked(h.Value) {
			asks = append(asks, h.Name)
		}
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
	tool, wrong := p.parse(toolSetTools, arguments, &args)
	if wrong != "" {
		return wrong, nil, nil
	}
	if len(args.Tools) == 0 {
		kept, err := p.manager.toolStore.Tools(ctx, args.Connector)
		if errors.Is(err, connectors.ErrNotFound) {
			return notConnected(args.Connector), nil, nil
		}
		if err != nil {
			return "", nil, err
		}
		for _, t := range kept {
			args.Tools = append(args.Tools, t.Name)
		}
	}
	frozen, err := json.Marshal(args)
	return tool.Description, frozen, err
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
	var connector connectors.Connector
	var tool connectors.Tool
	err := p.each(ctx, func(c connectors.Connector, t connectors.Tool) bool {
		connector, tool, found = c, t, toolName(c.Name, t.Name) == name
		return found
	})
	if err != nil {
		return tools.Result{}, err
	}
	if !found {
		return tools.Result{}, fmt.Errorf("unknown tool %q", name)
	}
	server, err := p.manager.vault.server(ctx, connector)
	if err != nil {
		return tools.Result{}, err
	}
	res, err := p.manager.client.Call(ctx, server, tool.Name, arguments)
	if errors.Is(err, connectors.ErrUnauthorized) {
		text, err := p.manager.unauthorized(ctx, connector, true)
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

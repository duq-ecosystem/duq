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
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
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

// managingTool returns the managing tool named name.
func managingTool(name string) tools.Tool {
	list := managing()
	return list[slices.IndexFunc(list, func(t tools.Tool) bool { return t.Name == name })]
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
	for i := range list {
		switch list[i].Name {
		case toolConnect:
			list[i].Prepare = p.prepareConnect
		case toolSetTools:
			list[i].Prepare = p.prepareSetTools
		}
	}
	var wrong error
	err := p.each(ctx, func(c Connector, t Tool) bool {
		u, err := url.Parse(c.URL)
		if err != nil {
			wrong = err
			return true
		}
		list = append(list, tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: t.State == Asks,
			Prepare: serverCard(c.Title, u.Host, t),
		})
		return false
	})
	return list, errors.Join(err, wrong)
}

// leftOutNames is the most names of tools left out that a text names; past it the text counts them.
const leftOutNames = 10

// chars returns s cut at n characters.
func chars(s string, n int) string {
	if runes := []rune(s); len(runes) > n {
		return string(runes[:n])
	}
	return s
}

// leftOutLine returns the line that names the tools left out, each cut at toolNameLength characters, or counts them
// when there are more than leftOutNames.
func leftOutLine(left []string) string {
	if len(left) > leftOutNames {
		return fmt.Sprintf("Left out: %d tools", len(left))
	}
	shown := make([]string, 0, len(left))
	for _, name := range left {
		name = registry.Shown(name)
		if cut := chars(name, toolNameLength); cut != name {
			name = cut + "…"
		}
		shown = append(shown, name)
	}
	return "Left out: " + strings.Join(shown, ", ")
}

// serverCard returns the preparation of a call of the tool t of the connector titled title at host: the arguments
// unchanged, and the card of the connector, its host and the tool, then the first line of the server's description,
// as Duq shows it (registry.Shown).
func serverCard(title, host string, t Tool) func(context.Context, json.RawMessage) (tools.Prepared, error) {
	return func(_ context.Context, arguments json.RawMessage) (tools.Prepared, error) {
		return tools.Prepared{Arguments: arguments, Card: title + " (" + host + "): " + t.Name + "\n" + registry.Shown(t.Description)}, nil
	}
}

// notPrepared is the result of a call of connectors_connect or connectors_set_tools that its preparation did not
// write: one the gate of an earlier version of Duq recorded.
const notPrepared = "Ask again: this call was prepared by an earlier version of Duq."

// unprepared reports whether a call of the tool name with the tools is one its preparation did not write: a call of
// connectors_connect without its resolved connector, which runs before, or of connectors_set_tools without tools.
func unprepared(name string, tools []string) bool {
	return name == toolConnect || name == toolSetTools && len(tools) == 0
}

// connectArguments are the arguments of an approved call of connectors_connect: the server as the model gave it and
// the connector its preparation resolved.
type connectArguments struct {
	Server   string     `json:"server"`
	Resolved *Connector `json:"resolved,omitempty"`
}

// prepareConnect resolves the server of a call of connectors_connect into the call's arguments, with the card of the
// connection; a server Duq does not connect is refused.
func (p *Provider) prepareConnect(ctx context.Context, arguments json.RawMessage) (tools.Prepared, error) {
	var given map[string]json.RawMessage
	if json.Unmarshal(arguments, &given) == nil {
		delete(given, "resolved")
		arguments = mustJSON(given)
	}
	if wrong := wrongArguments(managingTool(toolConnect), arguments); wrong != "" {
		return tools.Prepared{Refusal: wrong}, nil
	}
	var args connectArguments
	if err := json.Unmarshal(arguments, &args); err != nil {
		return tools.Prepared{}, err
	}
	c, checked, refusal, err := p.manager.connector(ctx, args.Server)
	if refusal != "" || err != nil {
		return tools.Prepared{Refusal: refusal}, err
	}
	args.Resolved = &c
	card := "Connect " + c.Title + " — " + c.URL + " (" + c.Transport + ")"
	var names []string
	for _, h := range c.Headers {
		if h.Required && asked(h.Value) {
			names = append(names, h.Name)
		}
	}
	if len(names) > 0 {
		card += "\nAsks for: " + strings.Join(names, ", ")
	}
	if !checked {
		card += "\n" + notCheckedCard
	}
	return tools.Prepared{Arguments: mustJSON(args), Card: card}, nil
}

// prepareSetTools writes the names of the tools a call of connectors_set_tools sets into the call's arguments, with
// the card that names them; a connector, a tool or a state that is not, and a connector with no tools, is refused.
func (p *Provider) prepareSetTools(ctx context.Context, arguments json.RawMessage) (tools.Prepared, error) {
	if wrong := wrongArguments(managingTool(toolSetTools), arguments); wrong != "" {
		return tools.Prepared{Refusal: wrong}, nil
	}
	var args setToolsArguments
	if err := json.Unmarshal(arguments, &args); err != nil {
		return tools.Prepared{Refusal: "invalid arguments: " + err.Error()}, nil
	}
	c, names, refusal, err := p.manager.chosen(ctx, args.Connector, args.Tools, args.State)
	if refusal != "" || err != nil {
		return tools.Prepared{Refusal: refusal}, err
	}
	if len(names) == 0 {
		return tools.Prepared{Refusal: c.Title + " has no tools to set."}, nil
	}
	args.Tools = names
	return tools.Prepared{
		Arguments: mustJSON(args),
		Card:      c.Title + ": set " + strings.Join(names, ", ") + " to " + args.State,
	}, nil
}

// resolved returns the server and the connector the preparation of a call of connectors_connect resolved, and
// whether the call of the tool name with the arguments is one.
func resolved(name string, arguments json.RawMessage) (string, Connector, bool) {
	var args connectArguments
	if name != toolConnect || json.Unmarshal(arguments, &args) != nil || args.Resolved == nil {
		return "", Connector{}, false
	}
	return args.Server, *args.Resolved, true
}

// setToolsArguments are the arguments of a call of connectors_set_tools.
type setToolsArguments struct {
	Connector string   `json:"connector"`
	Tools     []string `json:"tools"`
	State     string   `json:"state"`
}

// mustJSON returns v as JSON; a value that does not marshal is a defect.
func mustJSON(v any) json.RawMessage {
	out, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return out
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

// Call runs the tool name with the arguments; a name that is no tool of Duq any more is an error result.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	list := managing()
	i := slices.IndexFunc(list, func(t tools.Tool) bool { return t.Name == name })
	if i < 0 {
		return p.serverCall(ctx, name, arguments)
	}
	if server, c, ok := resolved(name, arguments); ok {
		text, err := p.manager.connectTo(ctx, server, c)
		return tools.Result{Content: text}, err
	}
	if wrong := wrongArguments(list[i], arguments); wrong != "" {
		return tools.Result{Content: wrong}, nil
	}
	var args struct {
		Query     string   `json:"query"`
		Connector string   `json:"connector"`
		Tools     []string `json:"tools"`
		State     string   `json:"state"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return tools.Result{Content: "invalid arguments: " + err.Error(), IsError: true}, nil
	}
	if unprepared(name, args.Tools) {
		return tools.Result{Content: notPrepared, IsError: true}, nil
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
// sign-in again, and a tool that is off or gone by the time its approved call runs, is an error result.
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
		return tools.Result{Content: name + " is not a tool of Duq any more.", IsError: true}, nil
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
		return tools.Result{Content: connector.Title + " did not answer: " + told(err), IsError: true}, nil
	}
	return res, nil
}

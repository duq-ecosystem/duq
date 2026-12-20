package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"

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

// managing is the table of the tools that manage the connectors, in their order.
var managing = []handler{ //nolint:gochecknoglobals // The table of the managing tools, read only.
	newHandler(tools.Tool{
		Name: toolSearch,
		Description: "Search the MCP servers Duq can connect: the servers shipped with Duq that are not connected " +
			"yet, then the servers of the official MCP Registry whose name has the query. An empty query lists " +
			"the shipped servers only." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string",` +
			`"description":"Words of the server's name; may be empty"}}}`),
	}, nil, calls(func(p *Provider, ctx context.Context, args searchArguments) (string, error) {
		return p.manager.Search(ctx, args.Query)
	}), nil),
	newHandler(tools.Tool{
		Name:        toolList,
		Description: "List the connected MCP servers with their addresses and their tools with their states." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
	}, nil, calls(func(p *Provider, ctx context.Context, _ struct{}) (string, error) {
		return p.manager.List(ctx)
	}), nil),
	newHandler(tools.Tool{
		Name: toolConnect,
		Description: "Connect an MCP server: a name connectors_search returned, or an https:// address. The owner " +
			"confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"server":{"type":"string",` +
			`"description":"A name connectors_search returned, or an https:// address"}},"required":["server"]}`),
		Consequences: true,
	}, []string{resolvedKey}, calls((*Provider).connect), prepares((*Provider).prepareConnect)),
	newHandler(tools.Tool{
		Name: toolSetTools,
		Description: "Set how tools of a connected server run: asks (each call waits for the owner's " +
			"confirmation), free (runs at once) or off (not given to the model). The owner confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"},` +
			`"tools":{"type":"array","items":{"type":"string"},"description":"The tools' names as the server names them; empty for all"},` +
			`"state":{"type":"string","enum":["asks","free","off"]}},"required":["connector","state"]}`),
		Consequences: true,
	}, nil, calls((*Provider).setTools), prepares((*Provider).prepareSetTools)),
	newHandler(tools.Tool{
		Name: toolRefresh,
		Description: "Read the tools of a connected server again and tell what is new, changed and gone. A new or " +
			"changed tool asks the owner again." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
	}, nil, calls(func(p *Provider, ctx context.Context, args connectorArguments) (string, error) {
		return p.manager.Refresh(ctx, args.Connector)
	}), nil),
	newHandler(tools.Tool{
		Name:        toolRemove,
		Description: "Remove a connected server with its tools and its key. The owner confirms it first." + asksFirst,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"connector":{"type":"string","description":"The connector's name"}},"required":["connector"]}`),
		Consequences: true,
	}, nil, calls(func(p *Provider, ctx context.Context, args connectorArguments) (string, error) {
		return p.manager.Remove(ctx, args.Connector)
	}), nil),
}

// handler is a tool that manages the connectors: its definition, the arguments it takes, the call, and the
// preparation of its call before the owner's confirmation, or nil for one shown by the tool's description.
type handler struct {
	tool    tools.Tool
	takes   takes
	call    func(ctx context.Context, p *Provider, t takes, arguments json.RawMessage) (string, error)
	prepare func(ctx context.Context, p *Provider, t takes, arguments json.RawMessage) (tools.Prepared, error)
}

// takes is what a managing tool takes, read once from its schema: the names of its arguments, sorted, the arguments
// it requires, and the keys its preparation writes beyond them.
type takes struct {
	tool     string
	names    []string
	required []string
	written  []string
}

// newHandler returns the handler of the tool, whose approved call also carries the keys written, with its call and
// preparation. A schema that does not parse is a defect.
func newHandler(
	tool tools.Tool, written []string,
	call func(context.Context, *Provider, takes, json.RawMessage) (string, error),
	prepare func(context.Context, *Provider, takes, json.RawMessage) (tools.Prepared, error),
) handler {
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		panic(fmt.Sprintf("the schema of %s: %v", tool.Name, err))
	}
	return handler{
		tool: tool, call: call, prepare: prepare,
		takes: takes{tool: tool.Name, names: slices.Sorted(maps.Keys(schema.Properties)), required: schema.Required, written: written},
	}
}

// handlerOf returns the managing tool named name, and whether there is one.
func handlerOf(name string) (handler, bool) {
	i := slices.IndexFunc(managing, func(h handler) bool { return h.tool.Name == name })
	if i < 0 {
		return handler{}, false
	}
	return managing[i], true
}

// decode decodes the arguments of a call of a managing tool that takes t into T. Arguments that are not a JSON
// object, hold a key the tool does not take, lack one it requires or give it empty, or do not decode into T, are a
// refusal that names them.
func decode[T any](t takes, arguments json.RawMessage) (T, error) {
	var args T
	if wrong := t.wrong(arguments); wrong != "" {
		return args, tools.RefusalError{Text: wrong}
	}
	d := json.NewDecoder(bytes.NewReader(arguments))
	d.DisallowUnknownFields()
	if err := d.Decode(&args); err != nil {
		return args, tools.RefusalError{Text: invalidArgumentsText(err)}
	}
	return args, nil
}

// wrong returns, for arguments that are not a JSON object, hold a key t does not take, or lack one it requires or
// give it empty, "<tool> takes <its arguments>; <what is wrong>."; otherwise "".
func (t takes) wrong(arguments json.RawMessage) string {
	var args map[string]any
	if json.Unmarshal(arguments, &args) != nil {
		return wrongArgumentsText(t.tool, t.names, notObjectReason)
	}
	for _, key := range slices.Sorted(maps.Keys(args)) {
		if !slices.Contains(t.names, key) && !slices.Contains(t.written, key) {
			return wrongArgumentsText(t.tool, t.names, notTakenReason(key))
		}
	}
	for _, key := range t.required {
		if value, ok := args[key].(string); !ok || value == "" {
			return wrongArgumentsText(t.tool, t.names, missingReason(key))
		}
	}
	return ""
}

// calls returns the call of a managing tool by f with its arguments decoded into T.
func calls[T any](
	f func(*Provider, context.Context, T) (string, error),
) func(context.Context, *Provider, takes, json.RawMessage) (string, error) {
	return func(ctx context.Context, p *Provider, t takes, arguments json.RawMessage) (string, error) {
		args, err := decode[T](t, arguments)
		if err != nil {
			return "", err
		}
		return f(p, ctx, args)
	}
}

// prepares returns the preparation of a call of a managing tool by f with its arguments decoded into T.
func prepares[T any](
	f func(*Provider, context.Context, T) (tools.Prepared, error),
) func(context.Context, *Provider, takes, json.RawMessage) (tools.Prepared, error) {
	return func(ctx context.Context, p *Provider, t takes, arguments json.RawMessage) (tools.Prepared, error) {
		args, err := decode[T](t, arguments)
		if err != nil {
			return tools.Prepared{}, err
		}
		return f(p, ctx, args)
	}
}

// searchArguments are the arguments of a call of connectors_search.
type searchArguments struct {
	Query string `json:"query"`
}

// connectorArguments are the arguments of a call of a managing tool that names one connector.
type connectorArguments struct {
	Connector string `json:"connector"`
}

// Provider gives the model the tools that manage the connectors and the tools of the connected servers.
type Provider struct {
	manager *Manager
}

var (
	_ tools.Provider = (*Provider)(nil)
	_ tools.Preparer = (*Provider)(nil)
)

// NewProvider returns the provider of the tools of the connectors manager manages.
func NewProvider(manager *Manager) *Provider {
	return &Provider{manager: manager}
}

// List returns the tools that manage the connectors, then the tools of every connected server that are not off.
func (p *Provider) List(ctx context.Context) ([]tools.Tool, error) {
	list := make([]tools.Tool, 0, len(managing))
	for _, h := range managing {
		list = append(list, h.tool)
	}
	err := p.each(ctx, func(c Connector, t Tool) bool {
		list = append(list, tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: t.State == Asks,
		})
		return false
	})
	return list, err
}

// Prepare prepares a call of the tool name with the arguments before the owner's confirmation: a managing tool by its
// preparation, or with its description when it has none, and a tool of a server with the card of the call; a name
// that is no tool of Duq any more is refused.
func (p *Provider) Prepare(ctx context.Context, name string, arguments json.RawMessage) (tools.Prepared, error) {
	if h, ok := handlerOf(name); ok && h.prepare != nil {
		return h.prepare(ctx, p, h.takes, arguments)
	} else if ok {
		return tools.Prepared{Arguments: arguments, Card: h.tool.Description}, nil
	}
	var found bool
	var connector Connector
	var tool Tool
	err := p.each(ctx, func(c Connector, t Tool) bool {
		connector, tool, found = c, t, toolName(c.Name, t.Name) == name
		return found
	})
	if err != nil || !found {
		return tools.Prepared{}, errors.Join(err, refusedOnly(!found && err == nil, goneToolText(name)))
	}
	u, err := url.Parse(connector.URL)
	if err != nil {
		return tools.Prepared{}, err
	}
	return tools.Prepared{Arguments: arguments, Card: serverCardText(connector.Title, u.Host, tool)}, nil
}

// resolvedKey is the key of the connector the preparation of a call of connectors_connect resolved.
const resolvedKey = "resolved"

// connectArguments are the arguments of an approved call of connectors_connect: the server as the model gave it and
// the connector its preparation resolved.
type connectArguments struct {
	Server   string     `json:"server"`
	Resolved *Connector `json:"resolved,omitempty"`
}

// connect connects the connector the preparation of the call resolved; a call its preparation did not write, one
// the gate of an earlier version of Duq recorded, is refused.
func (p *Provider) connect(ctx context.Context, args connectArguments) (string, error) {
	if args.Resolved == nil {
		return "", tools.RefusalError{Text: notPreparedText}
	}
	return answer(p.manager.connectTo(ctx, args.Server, *args.Resolved))
}

// setTools sets the tools the preparation of the call named; a call its preparation did not write is refused.
func (p *Provider) setTools(ctx context.Context, args setToolsArguments) (string, error) {
	if len(args.Tools) == 0 {
		return "", tools.RefusalError{Text: notPreparedText}
	}
	return p.manager.SetTools(ctx, args.Connector, args.Tools, args.State)
}

// prepareConnect resolves the server of a call of connectors_connect into the call's arguments, with the card of the
// connection, in place of any connector the model gave; a server Duq does not connect is refused.
func (p *Provider) prepareConnect(ctx context.Context, args connectArguments) (tools.Prepared, error) {
	c, checked, err := p.manager.resolver.connector(ctx, args.Server)
	if err != nil {
		return refused(err)
	}
	args.Resolved = &c
	return tools.Prepared{Arguments: mustJSON(args), Card: connectCardText(c, askedNames(c), checked)}, nil
}

// prepareSetTools writes the names of the tools a call of connectors_set_tools sets into the call's arguments, with
// the card that names them; a connector, a tool or a state that is not, and a connector with no tools, is refused.
func (p *Provider) prepareSetTools(ctx context.Context, args setToolsArguments) (tools.Prepared, error) {
	c, names, err := p.manager.chosen(ctx, args.Connector, args.Tools, args.State)
	if err != nil {
		return refused(err)
	}
	if len(names) == 0 {
		return tools.Prepared{}, tools.RefusalError{Text: noToolsToSetText(c.Title)}
	}
	args.Tools = names
	return tools.Prepared{Arguments: mustJSON(args), Card: setToolsCardText(c.Title, names, args.State)}, nil
}

// refused returns the preparation that err refuses: the refusal of the tools for a refusal of the connectors, or the
// error of the core.
func refused(err error) (tools.Prepared, error) {
	var r refusal
	if errors.As(err, &r) {
		return tools.Prepared{}, tools.RefusalError{Text: r.text}
	}
	return tools.Prepared{}, err
}

// refusedOnly returns the refusal of the text when refuse, or nil.
func refusedOnly(refuse bool, text string) error {
	if refuse {
		return tools.RefusalError{Text: text}
	}
	return nil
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

// Call runs the tool name with the arguments; a refusal of the call, and a name that is no tool of Duq any more, is
// an error result.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	h, ok := handlerOf(name)
	if !ok {
		return p.serverCall(ctx, name, arguments)
	}
	text, err := h.call(ctx, p, h.takes, arguments)
	var refused tools.RefusalError
	if errors.As(err, &refused) {
		return tools.Result{Content: refused.Text, IsError: true}, nil
	}
	return tools.Result{Content: text}, err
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
		return tools.Result{Content: goneToolText(name), IsError: true}, nil
	}
	server, err := p.manager.server(ctx, connector)
	if err != nil {
		return tools.Result{}, err
	}
	res, err := p.manager.client.Call(ctx, server, tool.Name, arguments)
	if errors.Is(err, mcp.ErrUnauthorized) {
		text, err := p.manager.unauthorized(ctx, connector, signingAgain)
		return tools.Result{Content: text, IsError: true}, err
	}
	var past mcp.TooLarge
	switch {
	case errors.As(err, &past):
		return tools.Result{Content: tooLargeText(connector.Title, past.Limit), IsError: true}, nil
	case err != nil:
		return tools.Result{Content: didNotAnswerText(connector.Title, err), IsError: true}, nil
	}
	return res, nil
}

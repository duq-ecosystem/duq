package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/duq-ecosystem/duq/internal/tools"
)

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
	err := p.manager.served(ctx, func(c Connector, t Tool) bool {
		list = append(list, tools.Tool{
			Name: toolName(c.Name, t.Name), Description: t.Description, InputSchema: t.InputSchema, Consequences: t.State == Asks,
		})
		return false
	})
	return list, err
}

// Prepare prepares a call of the tool name with the model's arguments before the owner's confirmation: a managing
// tool by its preparation, and a tool of a server with the card of the call; a name that is no tool of Duq any more
// is refused.
func (p *Provider) Prepare(ctx context.Context, name string, arguments json.RawMessage) (tools.Prepared, error) {
	if h, ok := handlerOf(name); ok {
		return h.prepare(ctx, p, arguments)
	}
	connector, tool, err := p.server(ctx, name)
	if err != nil {
		return tools.Prepared{}, err
	}
	u, err := url.Parse(connector.URL)
	if err != nil {
		return tools.Prepared{}, err
	}
	return tools.Prepared{Arguments: arguments, Card: serverCardText(connector.Title, u.Host, tool)}, nil
}

// prepareConnect resolves the server of a call of connectors_connect into the prepared call, with the card of the
// connection; a server Duq does not connect is refused.
func (p *Provider) prepareConnect(ctx context.Context, args connectArguments) (tools.Prepared, error) {
	r, err := p.manager.resolver.connector(ctx, args.Server)
	if err != nil {
		return tools.Prepared{}, err
	}
	call := connectPrepared{Server: args.Server, Resolved: &r.connector}
	return tools.Prepared{Arguments: mustJSON(call), Card: connectCardText(r)}, nil
}

// connect connects the connector the preparation of the call resolved; a call its preparation did not write, one
// the gate of an earlier version of Duq recorded, is refused.
func (p *Provider) connect(ctx context.Context, call connectPrepared) (string, error) {
	if call.Resolved == nil {
		return "", tools.RefusalError{Text: notPreparedText}
	}
	return p.manager.connectTo(ctx, call.Server, *call.Resolved)
}

// prepareSetTools writes the names of the tools a call of connectors_set_tools sets into the prepared call, with
// the card that names them; a connector, a tool or a state that is not, and a connector with no tools, is refused.
func (p *Provider) prepareSetTools(ctx context.Context, args setToolsArguments) (tools.Prepared, error) {
	state, err := parseState(args.State)
	if err != nil {
		return tools.Prepared{}, err
	}
	c, names, err := p.manager.chosen(ctx, args.Connector, args.Tools)
	if err != nil {
		return tools.Prepared{}, err
	}
	if len(names) == 0 {
		return tools.Prepared{}, tools.RefusalError{Text: noToolsToSetText(c.Title)}
	}
	call := setToolsPrepared{Connector: args.Connector, Tools: names, State: state}
	return tools.Prepared{Arguments: mustJSON(call), Card: setToolsCardText(c.Title, names, state)}, nil
}

// setTools sets the tools the preparation of the call named; a call its preparation did not write is refused.
func (p *Provider) setTools(ctx context.Context, call setToolsPrepared) (string, error) {
	if len(call.Tools) == 0 {
		return "", tools.RefusalError{Text: notPreparedText}
	}
	return p.manager.SetTools(ctx, call.Connector, call.Tools, call.State)
}

// prepareRemove prepares a call of connectors_remove, shown by the tool's description.
func (p *Provider) prepareRemove(_ context.Context, args connectorArguments) (tools.Prepared, error) {
	return tools.Prepared{Arguments: mustJSON(args), Card: removeDescription}, nil
}

// remove removes the connector the prepared call names.
func (p *Provider) remove(ctx context.Context, call connectorArguments) (string, error) {
	return p.manager.Remove(ctx, call.Connector)
}

// mustJSON returns v as JSON; a value that does not marshal is a defect.
func mustJSON(v any) json.RawMessage {
	out, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return out
}

// server returns the connector and the tool given to the model as name, of the tools that are not off; a name that is
// no tool of Duq any more is a refusal.
func (p *Provider) server(ctx context.Context, name string) (Connector, Tool, error) {
	var found bool
	var connector Connector
	var tool Tool
	err := p.manager.served(ctx, func(c Connector, t Tool) bool {
		connector, tool, found = c, t, toolName(c.Name, t.Name) == name
		return found
	})
	switch {
	case err != nil:
		return Connector{}, Tool{}, err
	case !found:
		return Connector{}, Tool{}, tools.RefusalError{Text: goneToolText(name)}
	}
	return connector, tool, nil
}

// Call runs the tool name with the model's arguments: a managing tool without consequences, or a tool of a server.
// A refusal of the call, and a name that is no tool of Duq any more, is an error result.
func (p *Provider) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	return result(p.run(ctx, name, arguments, handler.call))
}

// CallPrepared runs the tool name with the arguments its preparation returned, after the owner's confirmation. A
// refusal of the call, and a name that is no tool of Duq any more, is an error result.
func (p *Provider) CallPrepared(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	return result(p.run(ctx, name, arguments, handler.run))
}

// result returns the result of a call that ended with res and err: a refusal is an error result.
func result(res tools.Result, err error) (tools.Result, error) {
	var refused tools.RefusalError
	if errors.As(err, &refused) {
		return tools.Result{Content: refused.Text, IsError: true}, nil
	}
	return res, err
}

// run runs the tool name with the arguments: a managing tool by its handler's runner, and a tool of a server by the
// manager.
func (p *Provider) run(
	ctx context.Context, name string, arguments json.RawMessage,
	runner func(handler, context.Context, *Provider, json.RawMessage) (string, error),
) (tools.Result, error) {
	if h, ok := handlerOf(name); ok {
		text, err := runner(h, ctx, p, arguments)
		return tools.Result{Content: text}, err
	}
	c, t, err := p.server(ctx, name)
	if err != nil {
		return tools.Result{}, err
	}
	return p.manager.call(ctx, c, t, arguments)
}

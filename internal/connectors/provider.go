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
// tool by its preparation, and a tool of a server with the card of the call and the ID of its connector; a name that
// is no tool of Duq any more is refused.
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
	call := serverPrepared{ConnectorID: connector.ID, Arguments: arguments}
	return tools.Prepared{Arguments: mustJSON(call), Card: serverCardText(connector.Title, u.Host, tool)}, nil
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
	call := setToolsPrepared{connectorPrepared: connectorPrepared{Connector: c.Name, ConnectorID: c.ID}, Tools: names, State: state}
	return tools.Prepared{Arguments: mustJSON(call), Card: setToolsCardText(c.Title, names, state)}, nil
}

// setTools sets the tools the preparation of the call named, of the connector it was prepared for; a call its
// preparation did not write is refused.
func (p *Provider) setTools(ctx context.Context, call setToolsPrepared) (string, error) {
	if len(call.Tools) == 0 {
		return "", tools.RefusalError{Text: notPreparedText}
	}
	c, err := p.manager.identified(ctx, call.Connector, call.ConnectorID)
	if err != nil {
		return "", err
	}
	return p.manager.setToolsOf(ctx, c, call.Tools, call.State)
}

// prepareRemove prepares a call of connectors_remove of the connector it names, shown by the tool's description; a
// connector that is not kept is refused.
func (p *Provider) prepareRemove(ctx context.Context, args connectorArguments) (tools.Prepared, error) {
	c, err := p.manager.store.Get(ctx, args.Connector)
	if err != nil {
		return tools.Prepared{}, vanished(err, args.Connector)
	}
	call := connectorPrepared{Connector: c.Name, ConnectorID: c.ID}
	return tools.Prepared{Arguments: mustJSON(call), Card: removeDescription}, nil
}

// remove removes the connector the call was prepared for.
func (p *Provider) remove(ctx context.Context, call connectorPrepared) (string, error) {
	c, err := p.manager.identified(ctx, call.Connector, call.ConnectorID)
	if err != nil {
		return "", err
	}
	return p.manager.remove(ctx, c)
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
	if h, ok := handlerOf(name); ok {
		return result(text(h.call(ctx, p, arguments)))
	}
	c, t, err := p.server(ctx, name)
	if err != nil {
		return result(tools.Result{}, err)
	}
	return result(p.manager.call(ctx, c, t, arguments))
}

// CallPrepared runs the tool name with the arguments its preparation returned, after the owner's confirmation: a tool
// of a server runs only for the connector it was prepared for. A refusal of the call, a call its preparation did not
// write, and a name that is no tool of Duq any more, is an error result.
func (p *Provider) CallPrepared(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	if h, ok := handlerOf(name); ok {
		return result(text(h.run(ctx, p, arguments)))
	}
	var call serverPrepared
	if json.Unmarshal(arguments, &call) != nil || call.ConnectorID == "" {
		return result(tools.Result{}, tools.RefusalError{Text: notPreparedText})
	}
	c, t, err := p.server(ctx, name)
	if err == nil && c.ID != call.ConnectorID {
		err = tools.RefusalError{Text: goneToolText(name)}
	}
	if err != nil {
		return result(tools.Result{}, err)
	}
	return result(p.manager.call(ctx, c, t, call.Arguments))
}

// text returns the text of a managing tool as the result of its call.
func text(content string, err error) (tools.Result, error) {
	return tools.Result{Content: content}, err
}

// result returns the result of a call that ended with res and err: a refusal is an error result.
func result(res tools.Result, err error) (tools.Result, error) {
	var refused tools.RefusalError
	if errors.As(err, &refused) {
		return tools.Result{Content: refused.Text, IsError: true}, nil
	}
	return res, err
}

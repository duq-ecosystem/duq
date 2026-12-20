package connectors

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// served calls visit with every tool that is not off of every connector, by the connector's name and the tool's
// position, until visit returns true.
func (m *Manager) served(ctx context.Context, visit func(Connector, Tool) bool) error {
	list, err := m.store.List(ctx)
	if err != nil {
		return err
	}
	for _, c := range list {
		kept, err := m.store.Tools(ctx, c.Name)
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

// call calls the tool t of the server of c with the arguments; a server that fails, or asks for a sign-in again, is
// an error result.
func (m *Manager) call(ctx context.Context, c Connector, t Tool, arguments json.RawMessage) (tools.Result, error) {
	server, err := m.server(ctx, c)
	if err != nil {
		return tools.Result{}, err
	}
	res, err := m.client.Call(ctx, server, t.Name, arguments)
	if errors.Is(err, mcp.ErrUnauthorized) {
		text, err := m.unauthorized(ctx, c, signingAgain)
		return tools.Result{Content: text, IsError: true}, err
	}
	var past mcp.TooLarge
	switch {
	case errors.As(err, &past):
		return tools.Result{Content: tooLargeText(c.Title, past.Limit), IsError: true}, nil
	case err != nil:
		return tools.Result{Content: didNotAnswerText(c.Title, err), IsError: true}, nil
	}
	return res, nil
}

// resolve returns the connector of the server, kept or resolved, and whether it is checked; a server Duq does not
// connect is a refusal.
func (m *Manager) resolve(ctx context.Context, server string) (Connector, bool, error) {
	return m.resolver.connector(ctx, server)
}

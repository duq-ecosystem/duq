package connectors

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Command runs the command of the core command, connect, connectors or key, with the words after it, and returns the
// text of its action, or the usage of the command for a form it does not know.
func (m *Manager) Command(ctx context.Context, command string, words []string) (string, error) {
	return answer(m.command(ctx, command, words))
}

// answer returns what the owner is told of an action that ended with text and err: the text of a refusal and no
// error, or text and err as they are.
func answer(text string, err error) (string, error) {
	var refused tools.RefusalError
	if errors.As(err, &refused) {
		return refused.Text, nil
	}
	return text, err
}

// command runs the command of the core command with the words after it.
func (m *Manager) command(ctx context.Context, command string, words []string) (string, error) {
	switch command {
	case "connect":
		return m.connectCommand(ctx, words)
	case "connectors":
		return m.connectorsCommand(ctx, words)
	case "key":
		if len(words) != 2 {
			return keyUsage, nil
		}
		return m.Key(ctx, words[0], words[1])
	default:
		return "", fmt.Errorf("unknown command %q", command)
	}
}

// connectCommand connects the server of one word with a slash or https://, or a shipped server's name, and otherwise
// searches the words.
func (m *Manager) connectCommand(ctx context.Context, words []string) (string, error) {
	if len(words) == 1 {
		server := words[0]
		if strings.Contains(server, "/") || m.resolver.shippedName(server) {
			return m.Connect(ctx, server)
		}
	}
	return m.Search(ctx, strings.Join(words, " "))
}

// setTools sets the tools of the connector named in tools, or all its tools, to the state named state.
func (m *Manager) setTools(ctx context.Context, connector string, tools []string, state string) (string, error) {
	s, err := parseState(state)
	if err != nil {
		return "", err
	}
	return m.SetTools(ctx, connector, tools, s)
}

// connectorsCommand lists, refreshes or removes the connectors, or sets the states of their tools.
func (m *Manager) connectorsCommand(ctx context.Context, words []string) (string, error) {
	switch {
	case len(words) == 0:
		return m.List(ctx)
	case len(words) == 2 && words[0] == "refresh":
		return m.Refresh(ctx, words[1])
	case len(words) == 2 && words[0] == "remove":
		return m.Remove(ctx, words[1])
	case len(words) == 2:
		return m.setTools(ctx, words[0], nil, words[1])
	case len(words) == 3:
		return m.setTools(ctx, words[0], words[1:2], words[2])
	default:
		return connectorsUsage, nil
	}
}

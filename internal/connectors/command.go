package connectors

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Command runs the command of the core command, connect, connectors or key, with the words after it, and returns the
// text of its action, or the usage of the command for a form it does not know.
func (m *Manager) Command(ctx context.Context, command string, words []string) (string, error) {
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

// keyUsage is the usage of the command key.
const keyUsage = "/key <name> <key> — give a server the key it waits for"

// connectorsUsage is the usage of the command connectors, one line per form.
const connectorsUsage = "/connectors — list the connected servers with their tools\n" +
	"/connectors refresh <name> — read the tools of a server again\n" +
	"/connectors remove <name> — remove a server\n" +
	"/connectors <name> <state> — set every tool of a server to asks, free or off\n" +
	"/connectors <name> <tool> <state> — set one tool of a server to asks, free or off"

// connectCommand connects the server of one word with a slash or https://, or a shipped server's name, and otherwise
// searches the words.
func (m *Manager) connectCommand(ctx context.Context, words []string) (string, error) {
	if len(words) == 1 {
		server := words[0]
		featured := slices.ContainsFunc(m.featured, func(f Featured) bool { return f.Name == server })
		if strings.Contains(server, "/") || featured {
			return m.Connect(ctx, server)
		}
	}
	return m.Search(ctx, strings.Join(words, " "))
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
		return m.SetTools(ctx, words[0], nil, words[1])
	case len(words) == 3:
		return m.SetTools(ctx, words[0], words[1:2], words[2])
	default:
		return connectorsUsage, nil
	}
}

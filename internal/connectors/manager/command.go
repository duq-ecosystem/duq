package manager

import (
	"context"
	"strings"

	"github.com/duq-ecosystem/duq/internal/command"
)

// Commands returns the commands of the core over the connectors, connect, connectors and key, each of which replies
// the text of its action, or the usage of the command for a form it does not know.
func (m *Manager) Commands() []command.Command {
	return []command.Command{
		textCommand{name: "connect", run: m.connectCommand},
		textCommand{name: managingPrefix, run: m.connectorsCommand},
		textCommand{name: "key", run: m.keyCommand},
	}
}

// textCommand is a command of the core that replies the text run returns for the words of its call.
type textCommand struct {
	name string
	run  func(ctx context.Context, words []string) (string, error)
}

func (c textCommand) Name() string { return c.name }

func (c textCommand) Run(ctx context.Context, call command.Call) error {
	text, err := c.run(ctx, call.Words)
	if err != nil {
		return err
	}
	call.Reply(ctx, command.Reply{Text: text})
	return nil
}

// keyUsage is the usage of the command key.
const keyUsage = "/key <name> <key> — give a server the key it waits for"

// connectorsUsage returns the usage of the command connectors, one line per form.
func connectorsUsage() string {
	command := "/" + managingPrefix
	return command + " — list the connected servers with their tools\n" +
		command + " " + wordRefresh + " <name> — read the tools of a server again\n" +
		command + " " + wordRemove + " <name> — remove a server\n" +
		command + " <name> <state> — set every tool of a server to " + states() + "\n" +
		command + " <name> <tool> <state> — set one tool of a server to " + states()
}

// keyCommand gives the server of the first word the key of the second.
func (m *Manager) keyCommand(ctx context.Context, words []string) (string, error) {
	if len(words) != 2 {
		return keyUsage, nil
	}
	return m.Key(ctx, words[0], words[1])
}

// connectCommand connects the server of one word with a slash or https://, or a shipped server's name, and otherwise
// searches the words.
func (m *Manager) connectCommand(ctx context.Context, words []string) (string, error) {
	if len(words) == 1 {
		server := words[0]
		if strings.Contains(server, "/") || m.catalogue.shipped(server) {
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
	case len(words) == 2 && words[0] == wordRefresh:
		return m.Refresh(ctx, words[1])
	case len(words) == 2 && words[0] == wordRemove:
		return m.Remove(ctx, words[1])
	case len(words) == 2:
		return m.SetTools(ctx, words[0], nil, words[1])
	case len(words) == 3:
		return m.SetTools(ctx, words[0], words[1:2], words[2])
	default:
		return connectorsUsage(), nil
	}
}

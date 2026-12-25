package manager

import (
	"context"
	"errors"
	"strings"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/said"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Commands returns the commands of the core over the connectors, connect, connectors and key, each of which replies
// the text of its action, or the usage of the command for a form it does not know. The commands key
// and connect keep the key of their call before the journal is given the call.
func (m *Manager) Commands() []command.Command {
	return []command.Command{
		connectCommand{keyCommand{
			textCommand: textCommand{name: "connect", description: "Find an MCP server and connect it", run: m.connectCommand}, keep: m.keepLink,
		}},
		textCommand{name: managingPrefix, description: "List the connected servers, remove one, set its tools", run: m.connectorsCommand},
		keyCommand{textCommand: textCommand{name: "key", description: "Give a server the key it waits for", run: m.keyCommand}, keep: m.keepKey},
	}
}

// textCommand is a command of the core that replies the text run returns for the words of its call.
type textCommand struct {
	name        string
	description string
	run         func(ctx context.Context, words []string) (string, error)
}

func (c textCommand) Name() string { return c.name }

func (c textCommand) Description() string { return c.description }

func (c textCommand) Run(ctx context.Context, call command.Call) error {
	text, err := c.run(ctx, call.Words)
	if err != nil {
		return err
	}
	call.Reply(ctx, command.Reply{Text: text})
	return nil
}

// keyCommand is a text command whose call may carry a secret, a key, which keep keeps: the command key, or connect.
type keyCommand struct {
	textCommand
	keep func(ctx context.Context, words []string) ([]string, error)
}

var _ command.Keeper = keyCommand{}

func (c keyCommand) Keep(ctx context.Context, words []string) ([]string, error) {
	return c.keep(ctx, words)
}

// connectCommand is the command connect, which a message with a connection link calls too: the token of the link must
// not reach the model with the rest of the message.
type connectCommand struct{ keyCommand }

var _ command.Recognizer = connectCommand{}

func (connectCommand) Recognize(text string) ([]string, bool) {
	for _, word := range strings.Fields(text) {
		if _, _, ok := parseLink(word); ok {
			return []string{word}, true
		}
	}
	return nil, false
}

// keyUsage is the usage of the command key.
const keyUsage = "/key <name> <key> — give a server the key it waits for\n" +
	"/key <name> <value> <key> — give a server a value it takes, by the name of the value"

// connectorsUsage returns the usage of the command connectors, one line per form.
func connectorsUsage() string {
	command := "/" + managingPrefix
	return command + " — list the connected servers with their tools\n" +
		command + " " + wordRemove + " <name> — remove a server\n" +
		command + " <name> <state> — set every tool of a server to " + states() + "\n" +
		command + " <name> <tool> <state> — set one tool of a server to " + states()
}

// keepKey keeps the key of a call of the command key for the kept connector name: of <name> <value> <key> as the
// declared value of that name, and otherwise of <name> <key> as the value of the first header that waits for one. It
// returns the words the journal is given, none of which is of the key: the name and the identity of the connector,
// with the name of the value when the call named one, the name alone when nothing waits for a key, and none for a
// call without a key. The key is every word after those before it, joined by one space each. It asks the server
// nothing. A connector gone before its key was written keeps no key, and the run of the command, which finds another
// or none under the name, says so.
func (m *Manager) keepKey(ctx context.Context, words []string) ([]string, error) {
	if len(words) < 2 {
		return nil, nil
	}
	journaled := []string{words[0]}
	_, err := m.on(ctx, words[0], func(c connectors.Connector) (connectors.Connector, error) {
		keys, err := m.vault.keys(ctx, c)
		if err != nil {
			return c, err
		}
		key := words[1:]
		h, byName := declared(c, key)
		if byName {
			key = key[1:]
			journaled = append(journaled, c.ID, h.Name)
		} else {
			var waits bool
			if h, waits = waiting(c, keys); !waits {
				return c, nil
			}
			journaled = append(journaled, c.ID)
		}
		keys[h.Name] = fill(h.Value, bare(c, strings.Join(key, " ")))
		return c, put(ctx, m.vault, secrets.Connector(c.ID), keys)
	})
	if errors.As(err, new(connectors.ActionRefusalError)) {
		err = nil
	}
	return journaled, err
}

// keyCommand answers the call of the command key by the words keepKey gave the journal: it goes on with the
// connection of the connector whose key was kept, when the store still keeps that one under the name, says that
// nothing asked for a key that was not kept, with what the server takes, and replies the usage to a call of another
// form.
func (m *Manager) keyCommand(ctx context.Context, words []string) (string, error) {
	switch len(words) {
	case 1:
		return m.nothingAsks(ctx, words[0])
	case 2, 3:
		var text string
		_, err := m.on(ctx, words[0], func(c connectors.Connector) (connectors.Connector, error) {
			if c.ID != words[1] {
				return connectors.Connector{}, connectors.ErrNotFound
			}
			if len(words) == 3 {
				var err error
				text, err = m.given(ctx, c, words[2])
				return c, err
			}
			outcome, err := m.finish(ctx, c)
			text, err = m.formatOutcome(ctx, outcome, err)
			return c, err
		})
		if err != nil {
			var refusal connectors.ActionRefusalError
			if errors.As(err, &refusal) {
				return refusal.Text, nil
			}
			return "", err
		}
		return text, nil
	default:
		return keyUsage, nil
	}
}

// nothingAsks answers a key the connector name does not wait for, with what its server takes when it is kept.
func (m *Manager) nothingAsks(ctx context.Context, name string) (string, error) {
	text := said.Text{said.Ours("Nothing asks for a key.")}
	c, err := m.store.Get(ctx, name)
	if err == nil {
		text, err = m.withTaken(ctx, c, text)
	}
	if errors.Is(err, connectors.ErrNotFound) {
		err = nil
	}
	return text.Plain(), err
}

// connectCommand connects the server of one word with a slash or https://, or a shipped server's name, and otherwise
// searches the words.
func (m *Manager) connectCommand(ctx context.Context, words []string) (string, error) {
	if len(words) == 1 {
		server := words[0]
		if strings.Contains(server, "/") || m.catalogue.shipped(ctx, server) {
			outcome, err := m.Connect(ctx, server)
			return m.formatOutcome(ctx, outcome, err)
		}
	}
	query := strings.Join(words, " ")
	offers, warning, err := m.Search(ctx, query)
	if err != nil {
		return "", err
	}
	return formatSearch(offers, warning, query), nil
}

// connectorsCommand lists or removes the connectors, or sets the states of their tools.
func (m *Manager) connectorsCommand(ctx context.Context, words []string) (string, error) {
	switch {
	case len(words) == 0:
		list, err := m.List(ctx)
		if err != nil {
			return "", err
		}
		return formatList(list), nil
	case len(words) == 2 && words[0] == wordRemove:
		c, err := m.Remove(ctx, words[1])
		return formatRemove(c, err)
	case len(words) == 2:
		c, n, err := m.SetTools(ctx, words[0], nil, words[1])
		return formatSetTools(c, n, words[1], err)
	case len(words) == 3:
		c, n, err := m.SetTools(ctx, words[0], words[1:2], words[2])
		return formatSetTools(c, n, words[2], err)
	default:
		return connectorsUsage(), nil
	}
}

package manager

import (
	"context"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/said"
)

// takes returns the values the server of c declares and the owner is not asked for: each is given by its name.
func takes(c connectors.Connector) []connectors.Header {
	ask := asked(c.Headers)
	return slices.DeleteFunc(slices.Clone(c.Headers), func(h connectors.Header) bool { return slices.Contains(ask, h) })
}

// taken returns the names of the values the server of c takes, each the owner gave, which is in keys, marked so.
func taken(c connectors.Connector, keys map[string]string) string {
	var names []string
	for _, h := range takes(c) {
		if _, given := keys[h.Name]; given {
			names = append(names, h.Name+" (given)")
			continue
		}
		names = append(names, h.Name)
	}
	return strings.Join(names, ", ")
}

// withTaken returns text, about the kept connector c, with the line of the values its server takes and the owner has
// not given, when there are any.
func (m *Manager) withTaken(ctx context.Context, c connectors.Connector, text said.Text) (said.Text, error) {
	keys, err := m.vault.keys(ctx, c)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, h := range takes(c) {
		if _, given := keys[h.Name]; !given {
			names = append(names, h.Name)
		}
	}
	if len(names) == 0 {
		return text, nil
	}
	return append(text, said.Ours("\nIt takes: "), said.Theirs(strings.Join(names, ", ")),
		said.Ours(". The owner sends: /key "+c.Name+" <value> <key>")), nil
}

// failed returns text, that of the failed connection of the connector c, which is not connected. A server that takes
// a value may have failed for the want of it: its connector is kept, so that the owner can give it, and the text
// names what it takes.
func (m *Manager) failed(ctx context.Context, c connectors.Connector, text said.Text) (said.Text, error) {
	if len(takes(c)) == 0 {
		return text, nil
	}
	kept, told, err := m.keep(ctx, c)
	if told != nil || err != nil {
		return told, err
	}
	return m.withTaken(ctx, kept, text)
}

// declared returns the header of c the words of a call of the command key name, the first of which is exactly its name
// and has the key after it, and whether they name one.
func declared(c connectors.Connector, words []string) (connectors.Header, bool) {
	i := slices.IndexFunc(c.Headers, func(h connectors.Header) bool { return len(words) > 1 && h.Name == words[0] })
	if i < 0 {
		return connectors.Header{}, false
	}
	return c.Headers[i], true
}

// given goes on with the connection of the connector c, whose value was given: the sign-in under way and the held
// session, both of before the value, end first.
func (m *Manager) given(ctx context.Context, c connectors.Connector, value string) (string, error) {
	m.signIns.end(c.Name)
	if c.SignIn != "" {
		if _, err := m.store.SetSignIn(ctx, c, ""); err != nil {
			return "", err
		}
		c.SignIn = ""
	}
	m.lists.drop(c.ID)
	outcome, err := m.finish(ctx, c)
	text, err := m.formatOutcome(ctx, outcome, err)
	return c.Title + " is given " + value + ".\n" + text, err
}

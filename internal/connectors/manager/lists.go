package manager

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// lists holds, by the identity of its connector, the listing of every server whose tools were read and that did not
// say since that its list changed, with what Duq chose of it. It is the server's list, held in this process alone: a
// core that starts holds none, and reads each at its first use.
type lists struct {
	mu   sync.Mutex
	held map[string]reading
}

// reading is the listing of a server, and what Duq chose of its tools when it was read.
type reading struct {
	connectors.Listing
	choice
}

// choice is what Duq makes of the tools a server lists: those it offers, in the server's order, and those it does
// not, each with why.
type choice struct {
	offered []connectors.Definition
	left    []left
}

// left is a tool of a server's list that Duq does not offer, by the name the server gives it, and why.
type left struct {
	name, why string
}

// current returns the choice of the listing held for the connector of the identity, unless none is held or its server
// said that its list changed: that one is held no more, and closed.
func (l *lists) current(id string) (choice, bool) {
	l.mu.Lock()
	listing, ok := l.held[id]
	if !ok {
		l.mu.Unlock()
		return choice{}, false
	}
	select {
	case <-listing.Changed:
		delete(l.held, id)
		l.mu.Unlock()
		listing.Close()
		return choice{}, false
	default:
		l.mu.Unlock()
		return listing.choice, true
	}
}

// hold holds the listing for the connector of the identity, and closes the one it held.
func (l *lists) hold(id string, listing reading) {
	l.mu.Lock()
	former, ok := l.held[id]
	l.held[id] = listing
	l.mu.Unlock()
	if ok {
		former.Close()
	}
}

// drop closes the listing held for the connector of the identity, which is held no more.
func (l *lists) drop(id string) {
	l.mu.Lock()
	listing, ok := l.held[id]
	delete(l.held, id)
	l.mu.Unlock()
	if ok {
		listing.Close()
	}
}

// Close closes every held listing. The core calls it when it ends.
func (m *Manager) Close() {
	m.lists.mu.Lock()
	held := m.lists.held
	m.lists.held = map[string]reading{}
	m.lists.mu.Unlock()
	for _, listing := range held {
		listing.Close()
	}
}

// read reads the listing of the server of c: failed is the server's failure, err the core's. The caller closes it.
func (m *Manager) read(ctx context.Context, c connectors.Connector) (connectors.Listing, connectors.Failure, error) {
	s, err := m.vault.server(ctx, c)
	if err != nil {
		return connectors.Listing{}, connectors.Failure{}, err
	}
	return m.client.Tools(ctx, s)
}

// listing returns what Duq chose of the tools of the server of the kept connector c, and nothing for one that is not
// connected: the held choice, or, when none is held, that of the list it reads then and holds. Every reader of the
// tools of a kept connector reads here: failed is the server's failure, err the core's.
func (m *Manager) listing(ctx context.Context, c connectors.Connector) (choice, connectors.Failure, error) {
	if !c.Connected {
		return choice{}, connectors.Failure{}, nil
	}
	if chosen, ok := m.lists.current(c.ID); ok {
		return chosen, connectors.Failure{}, nil
	}
	read, failed, err := m.read(ctx, c)
	if failed.Occurred() || err != nil {
		return choice{}, failed, err
	}
	chosen := choose(c, read.Tools)
	m.lists.hold(c.ID, reading{Listing: read, choice: chosen})
	return chosen, connectors.Failure{}, nil
}

// choose returns what Duq makes of the definitions the server of c lists, in the server's order: it offers all but
// one whose name given to the model is longer than toolNameLength or equals an earlier one's, one whose name holds a
// NUL character, which no decision can be kept by, and one whose input schema cannot be read. This is the one place
// that says why a tool is not offered.
func choose(c connectors.Connector, definitions []connectors.Definition) choice {
	var out choice
	seen := map[string]bool{}
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		var why string
		switch {
		case len(model) > toolNameLength:
			why = "its name for the model is longer than " + strconv.Itoa(toolNameLength) + " characters"
		case seen[model]:
			why = "its name for the model is the one of an earlier tool"
		case strings.ContainsRune(d.Name, 0):
			why = "its name holds a NUL character"
		case unreadable(d.InputSchema):
			why = "its input schema is not one Duq reads"
		}
		if why != "" {
			out.left = append(out.left, left{name: d.Name, why: why})
			continue
		}
		seen[model] = true
		out.offered = append(out.offered, d)
	}
	return out
}

// decided returns how the tool name runs by the decisions: as the owner decided, and asking the owner otherwise.
func decided(decisions map[string]connectors.State, name string) connectors.State {
	if s, ok := decisions[name]; ok {
		return s
	}
	return connectors.Asks
}

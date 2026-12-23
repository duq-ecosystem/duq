package manager

import (
	"context"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// lists holds, by the identity of its connector, the listing of every server whose tools were read and that did not
// say since that its list changed. It is the server's list, held in this process alone: a core that starts holds
// none, and reads each at its first use.
type lists struct {
	mu   sync.Mutex
	held map[string]connectors.Listing
}

// current returns the tools of the listing held for the connector of the identity, unless none is held or its server
// said that its list changed: that one is held no more, and closed.
func (l *lists) current(id string) ([]connectors.Definition, bool) {
	l.mu.Lock()
	listing, ok := l.held[id]
	if !ok {
		l.mu.Unlock()
		return nil, false
	}
	select {
	case <-listing.Changed:
		delete(l.held, id)
		l.mu.Unlock()
		listing.Close()
		return nil, false
	default:
		l.mu.Unlock()
		return listing.Tools, true
	}
}

// hold holds the listing for the connector of the identity, and closes the one it held.
func (l *lists) hold(id string, listing connectors.Listing) {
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
	m.lists.held = map[string]connectors.Listing{}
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

// listing returns the tools Duq offers of the server of the kept connector c, and none for one that is not connected:
// the held ones, or, when none is held, those of the list it reads then and holds. Every reader of the tools of a
// kept connector reads here: failed is the server's failure, err the core's.
func (m *Manager) listing(ctx context.Context, c connectors.Connector) ([]connectors.Definition, connectors.Failure, error) {
	if !c.Connected {
		return nil, connectors.Failure{}, nil
	}
	if held, ok := m.lists.current(c.ID); ok {
		return held, connectors.Failure{}, nil
	}
	read, failed, err := m.read(ctx, c)
	if failed.Occurred() || err != nil {
		return nil, failed, err
	}
	read.Tools = offered(c, read.Tools)
	m.lists.hold(c.ID, read)
	return read.Tools, connectors.Failure{}, nil
}

// offered returns the tools Duq offers of the definitions the server of c lists, in the server's order: all but one
// whose name given to the model is longer than toolNameLength or equals an earlier one's, one whose name holds a NUL
// character, which no decision can be kept by, and one whose input schema cannot be read.
func offered(c connectors.Connector, definitions []connectors.Definition) []connectors.Definition {
	var out []connectors.Definition
	seen := map[string]bool{}
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		if len(model) > toolNameLength || seen[model] || strings.ContainsRune(d.Name, 0) || unreadable(d.InputSchema) {
			continue
		}
		seen[model] = true
		out = append(out, d)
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

package manager

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// lists holds, by the identity of its connector, the session of every connected server that was asked and whose
// session did not end since, with the list read in it. Every request to the server of a kept connector is made in its
// session, so that the server keeps for Duq what it keeps between two requests. It is held in this process alone: a
// core that starts holds none, and opens each at its first use.
type lists struct {
	mu   sync.Mutex
	held map[string]*reading
}

// reading is the session of a server, and the list read in it: what Duq chose of its tools, whether a list was read
// in it, and the channel the server's word that the list changed closes (nil until a list is read or when changes
// cannot be heard).
type reading struct {
	session connectors.Session
	changed <-chan struct{}
	read    bool
	choice
}

// choice is what Duq makes of the tools a server lists: whether its read-only tools run freely by default, those it
// offers, in the server's order, and those it does not, each with why.
type choice struct {
	trusted bool
	offered []connectors.Definition
	left    []left
}

// left is a tool of a server's list that Duq does not offer, by the name the server gives it, and why.
type left struct {
	name, why string
}

func sessionKey(id, account string) string {
	if account == "" {
		return id
	}
	return id + "\x00" + account
}

// drop closes every session held for the connector of the identity, which is held no more.
func (l *lists) drop(id string) {
	prefix := id + "\x00"
	l.mu.Lock()
	var closed []connectors.Session
	for k, held := range l.held {
		if k == id || strings.HasPrefix(k, prefix) {
			delete(l.held, k)
			closed = append(closed, held.session)
		}
	}
	l.mu.Unlock()
	for _, s := range closed {
		s.Close()
	}
}

// dropAccount closes any session held for (id, account) or bare id.
func (l *lists) dropAccount(id, account string) {
	acctKey := sessionKey(id, account)
	l.mu.Lock()
	var closed []connectors.Session
	for _, k := range []string{id, acctKey} {
		if held, ok := l.held[k]; ok {
			delete(l.held, k)
			closed = append(closed, held.session)
		}
	}
	l.mu.Unlock()
	for _, s := range closed {
		s.Close()
	}
}

// Close closes every held session. The core calls it when it ends.
func (m *Manager) Close() {
	if m.watchers != nil {
		m.watchers.stopAll()
	}
	m.lists.mu.Lock()
	held := m.lists.held
	m.lists.held = map[string]*reading{}
	m.lists.mu.Unlock()
	for _, reading := range held {
		reading.session.Close()
	}
}

// open opens a session with the server of c: failed is the server's failure, err the core's. The caller closes it.
func (m *Manager) open(ctx context.Context, c connectors.Connector) (connectors.Session, connectors.Failure, error) {
	return m.openForAccount(ctx, c, "")
}

func (m *Manager) openForAccount(ctx context.Context, c connectors.Connector, account string) (connectors.Session, connectors.Failure, error) {
	if c.OAuth != nil {
		s, resolved, err := m.vault.serverForAccount(ctx, c, account)
		if err != nil {
			return nil, connectors.Failure{}, err
		}
		if resolved == "" {
			return nil, connectors.Failure{Refused: true, Cause: connectors.ErrSignedOut}, nil
		}
		return m.client.Open(ctx, s)
	}
	s, err := m.vault.server(ctx, c)
	if err != nil {
		return nil, connectors.Failure{}, err
	}
	return m.client.Open(ctx, s)
}

// read reads the tools and optional reported transport of the server of c in a session of its own, closed when it
// returns: the reading of a server that is not connected yet. failed is the server's failure, err the core's.
func (m *Manager) read(ctx context.Context, c connectors.Connector) ([]connectors.Definition, string, connectors.Failure, error) {
	session, failed, err := m.open(ctx, c)
	if failed.Occurred() || err != nil {
		return nil, "", failed, err
	}
	defer session.Close()
	var tr string
	if t, ok := session.(connectors.Transported); ok {
		tr = t.Transport()
	}
	defs, failed, err := session.Tools(ctx)
	return defs, tr, failed, err
}

// session returns the session of the server of the kept connector c: the held one, or, when none is held or the held
// one ended, the one it opens then and holds, closing the ended one. Of two that open one at once the first to hold
// its session keeps it, and the other closes its own and takes that one. failed is the server's failure, err the
// core's.
func (m *Manager) session(ctx context.Context, c connectors.Connector) (*reading, connectors.Failure, error) {
	return m.sessionForAccount(ctx, c, "")
}

func (m *Manager) sessionForAccount(ctx context.Context, c connectors.Connector, account string) (*reading, connectors.Failure, error) {
	target := account
	if c.OAuth != nil {
		names, def, err := m.vault.accounts(ctx, c)
		if err != nil {
			return nil, connectors.Failure{}, err
		}
		if target != "" && !slices.Contains(names, target) {
			return nil, connectors.Failure{}, connectors.ActionRefusalError{Text: unknownAccountText(c.Title, target, names)}
		}
		if target == "" {
			if def == "" {
				return nil, connectors.Failure{Refused: true, Cause: connectors.ErrSignedOut}, nil
			}
			target = def
		}
	}
	key := sessionKey(c.ID, target)
	if held, ok := m.lists.live(key); ok {
		return held, connectors.Failure{}, nil
	}
	session, failed, err := m.openForAccount(ctx, c, target)
	if failed.Occurred() || err != nil {
		return nil, failed, err
	}
	m.lists.mu.Lock()
	held, ok := m.lists.held[key]
	if !ok {
		held = &reading{session: session}
		m.lists.held[key] = held
	}
	m.lists.mu.Unlock()
	if ok {
		session.Close()
	}
	return held, connectors.Failure{}, nil
}

// live returns the session held for the connector of the identity, unless none is held or the held one ended: that
// one is held no more, and closed.
func (l *lists) live(id string) (*reading, bool) {
	l.mu.Lock()
	held, ok := l.held[id]
	if !ok {
		l.mu.Unlock()
		return nil, false
	}
	select {
	case <-held.session.Ended():
		delete(l.held, id)
		l.mu.Unlock()
		held.session.Close()
		return nil, false
	default:
		l.mu.Unlock()
		return held, true
	}
}

// listing returns what Duq chose of the tools of the server of the kept connector c, and nothing for one that is not
// connected: the choice of the list read in its session, or, when none was read in it or the server said since that
// its list changed, that of the list it reads then. Every reader of the tools of a kept connector reads here: failed
// is the server's failure, err the core's.
func (m *Manager) listing(ctx context.Context, c connectors.Connector) (choice, connectors.Failure, error) {
	if !c.Connected {
		return choice{}, connectors.Failure{}, nil
	}
	held, failed, err := m.session(ctx, c)
	if failed.Occurred() || err != nil {
		return choice{}, failed, err
	}
	if chosen, ok := m.lists.chosen(held); ok {
		return chosen, connectors.Failure{}, nil
	}
	changed := held.session.Changed()
	definitions, failed, err := held.session.Tools(ctx)
	if failed.Occurred() || err != nil {
		return choice{}, failed, err
	}
	chosen := choose(c, definitions)
	chosen.trusted = c.Transport == connectors.A2A || m.catalogue.checked(ctx, c)
	m.lists.mu.Lock()
	held.changed, held.read, held.choice = changed, true, chosen
	m.lists.mu.Unlock()
	return chosen, connectors.Failure{}, nil
}

func (l *lists) connectorReadings(id string) []*reading {
	prefix := id + "\x00"
	l.mu.Lock()
	var keys []string
	for k := range l.held {
		if k == id || strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := make([]*reading, 0, len(keys))
	var ended []connectors.Session
	for _, k := range keys {
		held := l.held[k]
		select {
		case <-held.session.Ended():
			delete(l.held, k)
			ended = append(ended, held.session)
		default:
			out = append(out, held)
		}
	}
	l.mu.Unlock()
	for _, s := range ended {
		s.Close()
	}
	return out
}

// instructions returns the instructions of a live session held for the connector id, or empty.
func (l *lists) instructions(id string) string {
	for _, held := range l.connectorReadings(id) {
		if inst, ok := held.session.(connectors.Instructed); ok {
			if text := inst.Instructions(); text != "" {
				return text
			}
		}
	}
	return ""
}

// heldChoice returns the last choice read in a live session of the connector id, unless none was read yet or a heard
// server said since that its list changed. For a server whose changes cannot be heard (changed == nil), the last read
// choice is still returned so name lookups avoid re-reading.
func (l *lists) heldChoice(id string) (choice, bool) {
	readings := l.connectorReadings(id)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, held := range readings {
		if !held.read {
			continue
		}
		if held.changed != nil {
			select {
			case <-held.changed:
				continue
			default:
			}
		}
		return held.choice, true
	}
	return choice{}, false
}

// chosen returns the choice of the list read in the held session, unless none was read or the server said since that
// its list changed.
func (l *lists) chosen(held *reading) (choice, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if held.changed == nil {
		return choice{}, false
	}
	select {
	case <-held.changed:
		return choice{}, false
	default:
		return held.choice, true
	}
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

// decided returns how the tool t runs by the decisions: as the owner decided, free for a read-only tool of a trusted
// connector (A2A or a checked catalogue server), and asking the owner otherwise.
func decided(trusted bool, decisions map[string]connectors.State, t connectors.Definition) connectors.State {
	if s, ok := decisions[t.Name]; ok {
		return s
	}
	if trusted && t.ReadOnly {
		return connectors.Free
	}
	return connectors.Asks
}

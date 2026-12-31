package manager

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// introduced returns the kept connector c with the name and the title its server gives itself, kept then, when it was
// connected by its address alone, whose host it is named by until then; any other as it is.
func (m *Manager) introduced(ctx context.Context, c connectors.Connector) (connectors.Connector, error) {
	if u, err := url.Parse(c.URL); err != nil || u.Host == "" || c.Title != u.Host {
		return c, nil //nolint:nilerr // an address that is none names nothing.
	}
	held, failed, err := m.session(ctx, c)
	if failed.Occurred() || err != nil {
		return c, err
	}
	c, err = m.applyTransport(ctx, c, sessionTransport(held.session))
	if err != nil {
		return c, err
	}
	server, ok := held.session.(connectors.Introduced)
	if !ok {
		return c, nil
	}
	own, called := server.Introduction()
	name, title, err := m.catalogue.own(ctx, c, connectorName(own), strings.Join(strings.Fields(called), " "))
	if name == "" || err != nil {
		return c, err
	}
	c.Name, c.Title = name, title
	return c, m.decisions.SetName(ctx, c, name, title)
}

func sessionTransport(s connectors.Session) string {
	if tr, ok := s.(connectors.Transported); ok {
		return tr.Transport()
	}
	return ""
}

func (m *Manager) applyTransport(ctx context.Context, c connectors.Connector, transport string) (connectors.Connector, error) {
	if transport == "" || c.Transport == transport {
		return c, nil
	}
	c.Transport = transport
	if c.ID == "" {
		return c, nil
	}
	return c, m.decisions.SetAddress(ctx, c, c.URL, c.Transport)
}

// own returns the name and the title of the connector of whose server calls itself name and title, or no name when it
// cannot have that one: another connector has it, or a server the curated list has at an address, or that list was
// not read. A server of the list whose address each user has is that one, by its title there.
func (c *catalogue) own(ctx context.Context, of connectors.Connector, name, title string) (string, string, error) {
	curated, unread := c.curated(ctx)
	if unread != nil || name == "" {
		return "", "", nil //nolint:nilerr // without the list the name is not known to be free: the host's stays.
	}
	if i := slices.IndexFunc(curated, func(f connectors.Connector) bool { return f.Name == name }); i >= 0 {
		if !unplaced(curated[i]) {
			return "", "", nil
		}
		title = curated[i].Title
	}
	kept, err := c.kept.Get(ctx, name)
	switch {
	case errors.Is(err, connectors.ErrNotFound) || err == nil && kept.ID == of.ID:
		return name, title, nil
	default:
		return "", "", err
	}
}

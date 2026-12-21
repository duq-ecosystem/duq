package manager

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// catalogue is where a server is found: the list shipped with Duq and the registry.
type catalogue struct {
	registry connectors.Registry
	featured []featured
}

// newCatalogue returns the catalogue of the shipped list and of the registry reg.
func newCatalogue(reg connectors.Registry) (*catalogue, error) {
	list, err := loadFeatured()
	if err != nil {
		return nil, err
	}
	return &catalogue{registry: reg, featured: list}, nil
}

// shipped reports whether the shipped list has a server of the name.
func (c *catalogue) shipped(name string) bool {
	return slices.ContainsFunc(c.featured, func(f featured) bool { return f.Name == name })
}

// resolve returns the connector of the server: a name or an address of the shipped list, another https address, or
// a name of the registry. Its name is not taken: not a shipped name, and not the name of a kept connector at another
// address, which elsewhere reports. failed is the failure of the server's address or of the registry, err the core's.
func (c *catalogue) resolve(ctx context.Context, server string, elsewhere func(name, url string) (bool, error)) (
	resolved connectors.Connector, failed, err error,
) {
	if i := slices.IndexFunc(c.featured, func(f featured) bool { return f.Name == server || f.URL == server }); i >= 0 {
		return c.featured[i].Connector, nil, nil
	}
	if strings.HasPrefix(server, "https://") {
		u, parsed := url.Parse(server)
		if parsed != nil {
			return connectors.Connector{}, parsed, nil
		}
		resolved = connectors.Connector{Title: u.Host, URL: server, Transport: connectors.StreamableHTTP}
		resolved.Name, err = c.free(connectorName(u.Host), connectorName(u.Host+"-"+u.Path), server, elsewhere)
		return resolved, nil, err
	}
	e, unknown := c.registry.Get(ctx, server)
	if unknown != nil {
		return connectors.Connector{}, unknown, nil
	}
	resolved = connectors.Connector{Title: title(e), URL: e.URL, Transport: e.Transport, Headers: e.Headers}
	first, second := entryNames(e.Name)
	resolved.Name, err = c.free(first, second, e.URL, elsewhere)
	return resolved, nil, err
}

// free returns first, or second when first is taken by a shipped server or, as elsewhere reports, by a kept connector
// at another address than at.
func (c *catalogue) free(first, second, at string, elsewhere func(name, url string) (bool, error)) (string, error) {
	if c.shipped(first) {
		return second, nil
	}
	taken, err := elsewhere(first, at)
	if taken {
		return second, err
	}
	return first, err
}

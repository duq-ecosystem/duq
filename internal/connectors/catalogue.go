package connectors

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors/registry"
)

// catalogue is where a server is found: the list shipped with Duq and the registry.
type catalogue struct {
	registry *registry.Client
	featured []Featured
}

// newCatalogue returns the catalogue of the shipped list and of the registry reg.
func newCatalogue(reg *registry.Client) (*catalogue, error) {
	featured, err := loadFeatured()
	if err != nil {
		return nil, err
	}
	return &catalogue{registry: reg, featured: featured}, nil
}

// shipped reports whether the shipped list has a server of the name.
func (c *catalogue) shipped(name string) bool {
	return slices.ContainsFunc(c.featured, func(f Featured) bool { return f.Name == name })
}

// search returns the servers of the registry whose name has the query.
func (c *catalogue) search(ctx context.Context, query string) ([]registry.Entry, error) {
	return c.registry.Search(ctx, query)
}

// resolve returns the connector of the server: a name or an address of the shipped list, another https address, or
// a name of the registry. taken reports whether a kept connector has a name at another address than url.
func (c *catalogue) resolve(ctx context.Context, server string, taken func(name, url string) bool) (Connector, error) {
	if i := slices.IndexFunc(c.featured, func(f Featured) bool { return f.Name == server || f.URL == server }); i >= 0 {
		f := c.featured[i]
		return Connector{Name: f.Name, Title: f.Title, URL: f.URL, Transport: f.Transport}, nil
	}
	if strings.HasPrefix(server, "https://") {
		u, err := url.Parse(server)
		if err != nil {
			return Connector{}, err
		}
		return Connector{Name: hostName(u.Host), Title: u.Host, URL: server, Transport: streamableHTTP}, nil
	}
	e, err := c.registry.Get(ctx, server)
	if err != nil {
		return Connector{}, err
	}
	headers := make([]Header, 0, len(e.Headers))
	for _, h := range e.Headers {
		headers = append(headers, Header(h))
	}
	// A name is taken by a shipped server, or by a kept connector at another address.
	return Connector{
		Name:  entryName(e.Name, func(name string) bool { return c.shipped(name) || taken(name, e.URL) }),
		Title: title(e), URL: e.URL, Transport: e.Transport, Headers: headers,
	}, nil
}

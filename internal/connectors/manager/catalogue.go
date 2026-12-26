package manager

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// Featured is a server shipped with Duq, told first.
type Featured struct {
	connectors.Connector
	Description string
}

// catalogue is where a server is found: the curated list (shipped or from duq-hub) and the registry.
type catalogue struct {
	registry connectors.Registry
	featured []Featured
	fetch    func(ctx context.Context) ([]connectors.Connector, error)
	// kept is the store of the connectors, read for a name a kept connector has.
	kept connectors.Store
}

// curated returns the curated list as it is at that moment, or why it was not read.
func (c *catalogue) curated(ctx context.Context) ([]Featured, error) {
	if len(c.featured) > 0 || c.fetch == nil {
		return c.featured, nil
	}
	list, err := c.fetch(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Featured, 0, len(list))
	for _, conn := range list {
		out = append(out, Featured{Connector: conn, Description: conn.Description})
	}
	return out, nil
}

// has reports whether the curated list has a server of the name.
func has(curated []Featured, name string) bool {
	return slices.ContainsFunc(curated, func(f Featured) bool { return f.Name == name })
}

// checked reports whether the connector is one of the curated list: it has the name of one, which no other server is
// given, and of a package its very version, since another version is a program nobody checked. Of a list that was not
// read it is none.
func (c *catalogue) checked(ctx context.Context, conn connectors.Connector) bool {
	curated, err := c.curated(ctx)
	return err == nil && slices.ContainsFunc(curated, func(f Featured) bool {
		return f.Name == conn.Name && (conn.Package == nil || f.Package != nil && f.Package.Version == conn.Package.Version)
	})
}

// search returns the servers of the registry whose name has the query, and any registry error warning.
func (c *catalogue) search(ctx context.Context, query string) ([]connectors.Offer, string) {
	var warning string
	entries, err := c.registry.Search(ctx, query)
	if err != nil {
		warning = "The registry did not answer: " + err.Error()
	}
	var offers []connectors.Offer
	for _, e := range entries {
		s, ok := served(e)
		if !ok {
			continue
		}
		var pkg string
		if s.Package != nil {
			pkg = place(s)
		}
		offers = append(offers, connectors.Offer{
			Name:        e.Name,
			Title:       title(e),
			Description: e.Description,
			Package:     pkg,
			NeedsKey:    len(asked(s.Headers)) > 0,
		})
	}
	return offers, warning
}

// served returns the connector, without a name, of the server of the registry entry e as Duq reaches it: by the
// remote it connects, or else by the package it runs; and whether it reaches it.
func served(e connectors.Entry) (connectors.Connector, bool) {
	if r, ok := remote(e); ok {
		return connectors.Connector{Title: title(e), Description: e.Description, URL: r.URL, Transport: r.Transport, Headers: r.Headers}, true
	}
	if p, ok := runnable(e); ok {
		return connectors.Connector{Title: title(e), Description: e.Description, Transport: connectors.Stdio, Headers: p.Variables, Package: &connectors.Package{
			Type: p.Type, Identifier: p.Identifier, Version: p.Version, Arguments: arguments(p),
		}}, true
	}
	return connectors.Connector{}, false
}

// remote returns the remote of the registry entry e that Duq connects: its first of a transport Duq connects over,
// and whether it has one.
func remote(e connectors.Entry) (connectors.Remote, bool) {
	i := slices.IndexFunc(e.Remotes, func(r connectors.Remote) bool {
		return r.Transport == connectors.StreamableHTTP || r.Transport == connectors.SSE || r.Transport == connectors.A2A
	})
	if i < 0 {
		return connectors.Remote{}, false
	}
	return e.Remotes[i], true
}

// resolve returns the connector of the server: a name or an address of the shipped list, another https address, of
// the transport SSE when its path ends in /sse and StreamableHTTP otherwise, or a name of the registry. Its name is chosen by what is kept at that moment: not a shipped name, and not the name of
// a connector kept then at another address; whether the name is taken is answered when the connector is kept.
// failed is the failure of the curated list, which a server named by its address does not need, of the server's address, of the registry, or of a server
// that has no name Duq can give it; err the core's.
func (c *catalogue) resolve(ctx context.Context, server string) (resolved connectors.Connector, failed, err error) {
	curated, unread := c.curated(ctx)
	if i := slices.IndexFunc(curated, func(f Featured) bool { return f.Name == server || f.URL == server }); i >= 0 {
		conn := curated[i].Connector
		if conn.Description == "" {
			conn.Description = curated[i].Description
		}
		return conn, nil, nil
	}
	var first, second string
	if strings.HasPrefix(server, "https://") {
		u, parsed := url.Parse(server)
		if parsed != nil {
			return connectors.Connector{}, parsed, nil
		}
		resolved = connectors.Connector{Title: u.Host, URL: server, Transport: transport(u.Path)}
		first, second = connectorName(u.Host), connectorName(u.Host+"-"+u.Path)
	} else {
		if unread != nil {
			return connectors.Connector{}, fmt.Errorf("the catalogue did not answer: %w", unread), nil
		}
		e, unknown := c.registry.Get(ctx, server)
		if unknown != nil {
			return connectors.Connector{}, unknown, nil
		}
		s, ok := served(e)
		if !ok {
			return connectors.Connector{}, fmt.Errorf("%s has neither an address Duq connects to nor a package Duq runs", server), nil
		}
		resolved = s
		first, second = entryNames(e.Name)
	}
	resolved.Name, err = c.free(ctx, curated, first, second, resolved)
	if err == nil && resolved.Name == "" {
		return connectors.Connector{}, fmt.Errorf("%s has no name Duq can give it", server), nil
	}
	return resolved, nil, err
}

// transport returns the transport of a server by its address, or the path of it: SSE when it ends in /sse, and
// StreamableHTTP otherwise.
func transport(path string) string {
	if strings.HasSuffix(path, "/"+connectors.SSE) {
		return connectors.SSE
	}
	return connectors.StreamableHTTP
}

// free returns first, or second when first is empty, the name of a shipped server, or the name of a connector kept,
// as it looks, for another server than that of the connector of. It promises nothing of the name: the store answers for it when the
// connector is kept.
func (c *catalogue) free(ctx context.Context, curated []Featured, first, second string, of connectors.Connector) (string, error) {
	if first == "" || has(curated, first) {
		return second, nil
	}
	kept, err := c.kept.Get(ctx, first)
	if errors.Is(err, connectors.ErrNotFound) {
		return first, nil
	}
	if err == nil && !same(kept, of) {
		return second, nil
	}
	return first, err
}

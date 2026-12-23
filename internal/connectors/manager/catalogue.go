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

// catalogue is where a server is found: the list shipped with Duq and the registry.
type catalogue struct {
	registry connectors.Registry
	featured []Featured
	// kept is the store of the connectors, read for a name a kept connector has.
	kept connectors.Store
}

// shipped reports whether the shipped list has a server of the name.
func (c *catalogue) shipped(name string) bool {
	return slices.ContainsFunc(c.featured, func(f Featured) bool { return f.Name == name })
}

// checked reports whether the project checked the server at the address: the shipped list has it.
func (c *catalogue) checked(address string) bool {
	return slices.ContainsFunc(c.featured, func(f Featured) bool { return f.URL == address })
}

// search returns the lines of the servers of the registry whose name has the query, each with its marks, the
// package Duq runs, that it needs a key and that it is not checked, after the line of a registry that did not answer.
func (c *catalogue) search(ctx context.Context, query string) []string {
	var lines []string
	entries, err := c.registry.Search(ctx, query)
	if err != nil {
		lines = append(lines, "The registry did not answer: "+err.Error())
	}
	for _, e := range entries {
		s, ok := served(e)
		if !ok {
			continue
		}
		var marks []string
		if s.Package != nil {
			marks = append(marks, place(s))
		}
		if len(asked(s.Headers)) > 0 {
			marks = append(marks, "needs a key")
		}
		if !c.checked(s.URL) {
			marks = append(marks, unchecked)
		}
		lines = append(lines, serverLine(e.Name, title(e), e.Description, marks...))
	}
	return lines
}

// served returns the connector, without a name, of the server of the registry entry e as Duq reaches it: by the
// remote it connects, or else by the package it runs; and whether it reaches it.
func served(e connectors.Entry) (connectors.Connector, bool) {
	if r, ok := remote(e); ok {
		return connectors.Connector{Title: title(e), URL: r.URL, Transport: r.Transport, Headers: r.Headers}, true
	}
	if p, ok := runnable(e); ok {
		return connectors.Connector{Title: title(e), Transport: connectors.Stdio, Headers: variables(p), Package: &connectors.Package{
			Type: p.Type, Identifier: p.Identifier, Version: p.Version, Arguments: arguments(p),
		}}, true
	}
	return connectors.Connector{}, false
}

// remote returns the remote of the registry entry e that Duq connects: its first of a transport Duq connects over,
// and whether it has one.
func remote(e connectors.Entry) (connectors.Remote, bool) {
	i := slices.IndexFunc(e.Remotes, func(r connectors.Remote) bool {
		return r.Transport == connectors.StreamableHTTP || r.Transport == connectors.SSE
	})
	if i < 0 {
		return connectors.Remote{}, false
	}
	return e.Remotes[i], true
}

// resolve returns the connector of the server: a name or an address of the shipped list, another https address, of
// the transport SSE when its path ends in /sse and StreamableHTTP otherwise, or a name of the registry. Its name is chosen by what is kept at that moment: not a shipped name, and not the name of
// a connector kept then at another address; whether the name is taken is answered when the connector is kept.
// failed is the failure of the server's address, of the registry, or of a server
// that has no name Duq can give it; err the core's.
func (c *catalogue) resolve(ctx context.Context, server string) (resolved connectors.Connector, failed, err error) {
	if i := slices.IndexFunc(c.featured, func(f Featured) bool { return f.Name == server || f.URL == server }); i >= 0 {
		return c.featured[i].Connector, nil, nil
	}
	var first, second string
	if strings.HasPrefix(server, "https://") {
		u, parsed := url.Parse(server)
		if parsed != nil {
			return connectors.Connector{}, parsed, nil
		}
		resolved = connectors.Connector{Title: u.Host, URL: server, Transport: connectors.StreamableHTTP}
		if strings.HasSuffix(u.Path, "/"+connectors.SSE) {
			resolved.Transport = connectors.SSE
		}
		first, second = connectorName(u.Host), connectorName(u.Host+"-"+u.Path)
	} else {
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
	resolved.Name, err = c.free(ctx, first, second, resolved)
	if err == nil && resolved.Name == "" {
		return connectors.Connector{}, fmt.Errorf("%s has no name Duq can give it", server), nil
	}
	return resolved, nil, err
}

// free returns first, or second when first is empty, the name of a shipped server, or the name of a connector kept,
// as it looks, for another server than that of the connector of. It promises nothing of the name: the store answers for it when the
// connector is kept.
func (c *catalogue) free(ctx context.Context, first, second string, of connectors.Connector) (string, error) {
	if first == "" || c.shipped(first) {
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

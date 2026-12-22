package manager

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// Featured is a server shipped with Duq, told first.
type Featured struct {
	connectors.Connector
	Description string `json:"description"`
}

// catalogue is where a server is found: the list shipped with Duq and the registry.
type catalogue struct {
	registry connectors.Registry
	featured []Featured
}

// shipped reports whether the shipped list has a server of the name.
func (c *catalogue) shipped(name string) bool {
	return slices.ContainsFunc(c.featured, func(f Featured) bool { return f.Name == name })
}

// unshippable returns why the server f cannot be shipped after the servers before, or "": a name that is not the
// name of a connector or is shipped before, no title or no description, an address or a transport Duq does not
// connect.
func unshippable(f Featured, before []Featured) string {
	reason, at := address(f.URL)
	switch {
	case f.Name == "" || connectorName(f.Name) != f.Name:
		return "has not the name of a connector"
	case slices.ContainsFunc(before, func(b Featured) bool { return b.Name == f.Name }):
		return "is shipped twice"
	case f.Title == "" || f.Description == "":
		return "has no title or no description"
	case !at:
		return "is not at an address Duq connects to: " + reason
	case !connected(f.Transport):
		return "has a transport Duq does not connect over: " + f.Transport
	}
	return ""
}

// connected reports whether Duq connects a server over the transport: StreamableHTTP or SSE.
func connected(transport string) bool {
	return transport == connectors.StreamableHTTP || transport == connectors.SSE
}

// search returns the lines of the servers of the registry whose name has the query, after the line of a registry that
// did not answer.
func (c *catalogue) search(ctx context.Context, query string) []string {
	var lines []string
	entries, err := c.registry.Search(ctx, query)
	if err != nil {
		lines = append(lines, "The registry did not answer: "+err.Error())
	}
	for _, e := range entries {
		if r, ok := remote(e); ok {
			lines = append(lines, serverLine(e.Name, title(e), e.Description, len(asked(r.Headers)) > 0))
		}
	}
	return lines
}

// remote returns the remote of the registry entry e that Duq connects: its first of a transport Duq connects over,
// and whether it has one.
func remote(e connectors.Entry) (connectors.Remote, bool) {
	i := slices.IndexFunc(e.Remotes, func(r connectors.Remote) bool { return connected(r.Transport) })
	if i < 0 {
		return connectors.Remote{}, false
	}
	return e.Remotes[i], true
}

// resolve returns the connector of the server: a name or an address of the shipped list, another https address, of
// the transport SSE when its path ends in /sse and StreamableHTTP otherwise, or a name of the registry. Its name is not taken: not a shipped name, and not the name of a kept connector at another
// address, which elsewhere reports. failed is the failure of the server's address, of the registry, or of a server
// that has no name Duq can give it; err the core's.
func (c *catalogue) resolve(ctx context.Context, server string, elsewhere func(name, url string) (bool, error)) (
	resolved connectors.Connector, failed, err error,
) {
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
		r, ok := remote(e)
		if !ok {
			return connectors.Connector{}, fmt.Errorf("%s has no remote address Duq connects to", server), nil
		}
		resolved = connectors.Connector{Title: title(e), URL: r.URL, Transport: r.Transport, Headers: r.Headers}
		first, second = entryNames(e.Name)
	}
	resolved.Name, err = c.free(first, second, resolved.URL, elsewhere)
	if err == nil && resolved.Name == "" {
		return connectors.Connector{}, fmt.Errorf("%s has no name Duq can give it", server), nil
	}
	return resolved, nil, err
}

// free returns first, or second when first is empty or taken by a shipped server or, as elsewhere reports, by a kept
// connector at another address than at.
func (c *catalogue) free(first, second, at string, elsewhere func(name, url string) (bool, error)) (string, error) {
	if first == "" || c.shipped(first) {
		return second, nil
	}
	taken, err := elsewhere(first, at)
	if taken {
		return second, err
	}
	return first, err
}

package connectors

import (
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
)

// offer is a server of the registry Duq offers, its texts as Duq shows them.
type offer struct {
	// Name is the server's name in the registry.
	Name        string
	Title       string
	Description string
	// URL, Transport and Headers are of the server's first remote of a transport Duq speaks.
	URL       string
	Transport string
	Headers   []Header
}

// offered returns the offer of the registry entry e, and whether Duq offers it: e is active and has a remote of the
// transport mcp.StreamableHTTP or mcp.SSE, the first of which is used, a Store can keep its texts, its name is plain,
// and the name of each of its headers is a token. Its title is its name when it has none to show.
func offered(e registry.Entry) (offer, bool) {
	if !e.Active {
		return offer{}, false
	}
	for _, remote := range e.Remotes {
		if remote.Type != mcp.StreamableHTTP && remote.Type != mcp.SSE {
			continue
		}
		texts := []string{e.Name, e.Title, e.Description, remote.URL}
		headers := make([]Header, 0, len(remote.Headers))
		tokens := true
		for _, h := range remote.Headers {
			texts = append(texts, h.Description)
			tokens = tokens && token(h.Name)
			headers = append(headers, Header{Name: h.Name, Description: shown(h.Description), Value: h.Value, Required: h.Required})
		}
		if !tokens || !Keepable(texts...) || !plain(e.Name) {
			return offer{}, false
		}
		title := shown(e.Title)
		if title == "" {
			title = e.Name
		}
		return offer{
			Name: e.Name, Title: title, Description: shown(e.Description), URL: remote.URL, Transport: remote.Type,
			Headers: headers,
		}, true
	}
	return offer{}, false
}

// token reports whether name is a token of RFC 9110, section 5.6.2, the form of the name of an HTTP header.
func token(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return r > '~' || r <= ' ' || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r)
	})
}

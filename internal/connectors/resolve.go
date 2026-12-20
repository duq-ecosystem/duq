package connectors

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/public"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// resolver finds the server the owner or the model names: among the kept connectors, in the list shipped with Duq,
// at an address, or in the registry.
type resolver struct {
	store    Store
	registry *registry.Client
	featured []shippedServer
}

// catalogue is what a search found: the shipped servers not connected yet, the offers of the registry, and the
// error of a registry that did not answer.
type catalogue struct {
	shipped []shippedServer
	offers  []offer
	failed  error
}

// search returns the shipped servers not connected yet, then, for a non-empty query, the offers of the registry
// whose name has it.
func (r *resolver) search(ctx context.Context, query string) (catalogue, error) {
	var found catalogue
	for _, f := range r.featured {
		_, err := r.store.Get(ctx, f.Name)
		switch {
		case errors.Is(err, ErrNotFound):
			found.shipped = append(found.shipped, f)
		case err != nil:
			return catalogue{}, err
		}
	}
	if query == "" {
		return found, nil
	}
	entries, err := r.registry.Search(ctx, query)
	found.failed = err
	for _, e := range entries {
		if o, ok := offered(e); ok {
			found.offers = append(found.offers, o)
		}
	}
	return found, nil
}

// shippedName reports whether name is the name of a server of the list shipped with Duq.
func (r *resolver) shippedName(name string) bool {
	return slices.ContainsFunc(r.featured, func(f shippedServer) bool { return f.Name == name })
}

// resolved is the connector of a server, and whether it is checked: of the list shipped with Duq.
type resolved struct {
	connector Connector
	checked   bool
}

// connector returns the connector of the server, kept or resolved, checked when it is a kept connector of a shipped
// name or a server resolved from the shipped list. A server Duq does not connect is a refusal.
func (r *resolver) connector(ctx context.Context, server string) (resolved, error) {
	c, err := r.store.Get(ctx, server)
	if !errors.Is(err, ErrNotFound) {
		return resolved{connector: c, checked: r.shippedName(c.Name)}, err
	}
	found, err := r.resolve(ctx, server)
	if err != nil {
		return resolved{}, err
	}
	if h, ok := unfillable(found.connector); ok {
		return resolved{}, tools.RefusalError{Text: unfillableText(found.connector.Title, h.Name)}
	}
	return found, nil
}

// resolve returns the connector of the server: a name or an address of the shipped list, which is checked, another
// https address, or a name of the registry.
func (r *resolver) resolve(ctx context.Context, server string) (resolved, error) {
	if i := slices.IndexFunc(r.featured, func(f shippedServer) bool { return f.Name == server || f.URL == server }); i >= 0 {
		f := r.featured[i]
		return resolved{connector: Connector{Name: f.Name, Title: f.Title, URL: f.URL, Transport: f.Transport}, checked: true}, nil
	}
	var c Connector
	var err error
	if strings.HasPrefix(server, "https://") {
		c, err = r.address(ctx, server)
	} else {
		c, err = r.entry(ctx, server)
	}
	return resolved{connector: c}, err
}

// entry returns the connector of the server of the registry named server.
func (r *resolver) entry(ctx context.Context, server string) (Connector, error) {
	entry, err := r.registry.Get(ctx, server)
	if err != nil {
		return Connector{}, tools.RefusalError{Text: didNotConnectText(server, err)}
	}
	e, ok := offered(entry)
	if !ok {
		return Connector{}, tools.RefusalError{Text: notOfferedText(server)}
	}
	if _, err := public.Address(e.URL); err != nil {
		return Connector{}, tools.RefusalError{Text: notAddressText(server, err)}
	}
	name, err := r.name(ctx, server, e.URL, entryName(e.Name), qualifiedName(e.Name))
	if err != nil {
		return Connector{}, err
	}
	return Connector{Name: name, Title: e.Title, URL: e.URL, Transport: e.Transport, Headers: e.Headers}, nil
}

// address returns the connector of the https address server, named by its host, or <host>-address when that is a
// shipped server's name.
func (r *resolver) address(ctx context.Context, server string) (Connector, error) {
	u, err := public.Address(server)
	if err != nil {
		return Connector{}, tools.RefusalError{Text: notAddressText(server, err)}
	}
	candidate := hostName(u.Host)
	if r.shippedName(candidate) {
		candidate = addressName(candidate)
	}
	name, err := r.name(ctx, server, server, candidate)
	if err != nil {
		return Connector{}, err
	}
	return Connector{Name: name, Title: shown(u.Host), URL: server, Transport: mcp.StreamableHTTP}, nil
}

// name returns the first of the candidate names of the server at url that is not taken: a name is taken when it is a
// shipped server's or a kept connector's at another address. When every one is taken, it is the refusal that names
// the last; an empty name, which no command can name, is a refusal too.
func (r *resolver) name(ctx context.Context, server, url string, candidates ...string) (string, error) {
	for _, name := range candidates {
		switch {
		case name == "":
			return "", tools.RefusalError{Text: noNameText(server)}
		case r.shippedName(name):
			continue
		}
		kept, err := r.store.Get(ctx, name)
		switch {
		case errors.Is(err, ErrNotFound):
			return name, nil
		case err != nil:
			return "", err
		case kept.URL == url:
			return name, nil
		}
	}
	return "", tools.RefusalError{Text: takenText(server, candidates[len(candidates)-1])}
}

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
// transport mcp.StreamableHTTP or mcp.SSE, the first of which is used, a Store can keep its texts, its name is plain
// and at most entryNameLength characters, its address at most entryAddressLength bytes, and it has at most
// entryHeaders headers, each within its bounds. Its title is its name when it has none to show.
func offered(e registry.Entry) (offer, bool) {
	if !e.Active || utf8.RuneCountInString(e.Name) > entryNameLength {
		return offer{}, false
	}
	i := slices.IndexFunc(e.Remotes, func(r registry.Remote) bool { return r.Type == mcp.StreamableHTTP || r.Type == mcp.SSE })
	if i < 0 {
		return offer{}, false
	}
	remote := e.Remotes[i]
	texts := []string{e.Name, e.Title, e.Description, remote.URL}
	headers := make([]Header, 0, len(remote.Headers))
	fit := len(remote.Headers) <= entryHeaders
	for _, h := range remote.Headers {
		texts = append(texts, h.Description)
		fit = fit && headerFits(h)
		headers = append(headers, Header{Name: h.Name, Description: shown(h.Description), Value: h.Value, Required: h.Required})
	}
	if !fit || !Storable(texts...) || !plain(e.Name) || len(remote.URL) > entryAddressLength {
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

// The bounds of a registry entry Duq offers: the characters of its name, the bytes of the address of a remote, the
// headers of a remote, the characters of a header's name, and the bytes of a header's declared value.
const (
	entryNameLength    = 200
	entryAddressLength = 2048
	entryHeaders       = 20
	headerNameLength   = 100
	headerValueLength  = 1000
)

// headerFits reports whether the header h of a registry entry is within its bounds: its name a token of at most
// headerNameLength characters, and its declared value at most headerValueLength bytes of printable ASCII.
func headerFits(h registry.Header) bool {
	return token(h.Name) && len(h.Name) <= headerNameLength && len(h.Value) <= headerValueLength &&
		!strings.ContainsFunc(h.Value, func(r rune) bool { return r < ' ' || r > '~' })
}

// token reports whether name is a token of RFC 9110, section 5.6.2, the form of the name of an HTTP header.
func token(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return r > '~' || r <= ' ' || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r)
	})
}

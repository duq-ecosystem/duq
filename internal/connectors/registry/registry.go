// Package registry reads the official MCP Registry over its API v0.1.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Header is a header a server declares.
type Header struct {
	Name        string
	Description string
	Value       string
	Required    bool
}

// Entry is a server of the registry that Duq can connect: active, with a remote address.
type Entry struct {
	// Name is the server's name in the registry, such as io.github.user/weather.
	Name        string
	Title       string
	Description string
	// URL and Transport are of the server's first remote of the type streamable-http or sse.
	URL       string
	Transport string
	Headers   []Header
}

// Client reads the registry.
type Client struct {
	transport http.RoundTripper
	base      string
	limit     int
	timeout   time.Duration
	body      int64
}

// New returns the client of the registry at base, reached through transport, that asks a search for at most limit
// servers, bounds every request by timeout, and reads at most body bytes of a response.
func New(transport http.RoundTripper, base string, limit int, timeout time.Duration, body int64) *Client {
	return &Client{transport: transport, base: base, limit: limit, timeout: timeout, body: body}
}

// Search returns the servers of the registry whose name has the words.
func (c *Client) Search(ctx context.Context, words string) ([]Entry, error) {
	query := url.Values{"search": {words}, "version": {"latest"}, "limit": {strconv.Itoa(c.limit)}}
	var list struct {
		Servers []response `json:"servers"`
	}
	if err := c.get(ctx, "/v0.1/servers?"+query.Encode(), &list); err != nil {
		return nil, err
	}
	var out []Entry
	for _, r := range list.Servers {
		if e, ok := r.entry(); ok {
			out = append(out, e)
		}
	}
	return out, nil
}

// get reads the JSON the registry answers to a GET of path into v, within the client's timeout.
func (c *Client) get(ctx context.Context, path string, v any) (err error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the registry answered %s", resp.Status)
	}
	return json.NewDecoder(http.MaxBytesReader(nil, resp.Body, c.body)).Decode(v)
}

// response is an entry of the registry as its API answers it.
type response struct {
	Server struct {
		Name        string `json:"name"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Remotes     []struct {
			Type    string `json:"type"`
			URL     string `json:"url"`
			Headers []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Value       string `json:"value"`
				IsRequired  bool   `json:"isRequired"`
			} `json:"headers"`
		} `json:"remotes"`
	} `json:"server"`
	Meta struct {
		Official struct {
			Status string `json:"status"`
		} `json:"io.modelcontextprotocol.registry/official"`
	} `json:"_meta"`
}

// Keepable reports whether the store of connectors can keep every one of the texts: each is valid UTF-8 without a
// NUL character.
func Keepable(texts ...string) bool {
	return !slices.ContainsFunc(texts, func(s string) bool { return !utf8.ValidString(s) || strings.ContainsRune(s, 0) })
}

// entry returns the entry of r, and whether Duq can connect it: it is active, has a remote of the type
// streamable-http or sse, the first of which is used, and the store of connectors can keep its texts.
func (r response) entry() (Entry, bool) {
	if r.Meta.Official.Status != "active" {
		return Entry{}, false
	}
	for _, remote := range r.Server.Remotes {
		if remote.Type != "streamable-http" && remote.Type != "sse" {
			continue
		}
		texts := []string{r.Server.Name, r.Server.Title, r.Server.Description, remote.URL}
		var headers []Header
		for _, h := range remote.Headers {
			texts = append(texts, h.Name, h.Description)
			headers = append(headers, Header{
				Name: h.Name, Description: h.Description, Value: h.Value, Required: h.IsRequired,
			})
		}
		if !Keepable(texts...) {
			return Entry{}, false
		}
		return Entry{
			Name: r.Server.Name, Title: r.Server.Title, Description: r.Server.Description,
			URL: remote.URL, Transport: remote.Type, Headers: headers,
		}, true
	}
	return Entry{}, false
}

// Get returns the latest version of the server name.
func (c *Client) Get(ctx context.Context, name string) (Entry, error) {
	var r response
	if err := c.get(ctx, "/v0.1/servers/"+url.PathEscape(name)+"/versions/latest", &r); err != nil {
		return Entry{}, err
	}
	e, ok := r.entry()
	if !ok {
		return Entry{}, fmt.Errorf("%s is not an active server with a remote address", name)
	}
	return e, nil
}

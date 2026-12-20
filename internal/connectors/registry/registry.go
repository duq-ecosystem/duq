// Package registry reads the official MCP Registry over its API v0.1 and gives its entries as it answers them.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Header is a header a remote declares.
type Header struct {
	Name        string
	Description string
	Value       string
	Required    bool
}

// Remote is an address at which a server of the registry is reached.
type Remote struct {
	// Type is the transport of the remote, such as streamable-http, sse or stdio.
	Type    string
	URL     string
	Headers []Header
}

// Entry is a server of the registry as the registry gives it.
type Entry struct {
	// Name is the server's name in the registry, such as io.github.user/weather.
	Name        string
	Title       string
	Description string
	// Active reports whether the registry marks the server active.
	Active  bool
	Remotes []Remote
}

// Config is the registry a client reads: its address Base, the most servers Limit a search asks for, the Timeout of
// every request, and the most bytes Body of a response read.
type Config struct {
	Base    string
	Limit   int
	Timeout time.Duration
	Body    int64
}

// Client reads the registry.
type Client struct {
	transport http.RoundTripper
	config    Config
}

// New returns the client of the registry of config, reached through transport.
func New(transport http.RoundTripper, config Config) *Client {
	return &Client{transport: transport, config: config}
}

// Search returns the servers of the registry whose name has the words.
func (c *Client) Search(ctx context.Context, words string) ([]Entry, error) {
	query := url.Values{"search": {words}, "version": {"latest"}, "limit": {strconv.Itoa(c.config.Limit)}}
	var list struct {
		Servers []response `json:"servers"`
	}
	if err := c.get(ctx, "/v0.1/servers?"+query.Encode(), &list); err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(list.Servers))
	for _, r := range list.Servers {
		out = append(out, r.entry())
	}
	return out, nil
}

// get reads the JSON the registry answers to a GET of path into v, within the client's timeout.
func (c *Client) get(ctx context.Context, path string, v any) (err error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.config.Base+path, nil)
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
	return json.NewDecoder(http.MaxBytesReader(nil, resp.Body, c.config.Body)).Decode(v)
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

// entry returns the entry of r.
func (r response) entry() Entry {
	e := Entry{
		Name: r.Server.Name, Title: r.Server.Title, Description: r.Server.Description,
		Active: r.Meta.Official.Status == "active",
	}
	for _, remote := range r.Server.Remotes {
		headers := make([]Header, 0, len(remote.Headers))
		for _, h := range remote.Headers {
			headers = append(headers, Header{Name: h.Name, Description: h.Description, Value: h.Value, Required: h.IsRequired})
		}
		e.Remotes = append(e.Remotes, Remote{Type: remote.Type, URL: remote.URL, Headers: headers})
	}
	return e
}

// Get returns the latest version of the server name.
func (c *Client) Get(ctx context.Context, name string) (Entry, error) {
	var r response
	if err := c.get(ctx, "/v0.1/servers/"+url.PathEscape(name)+"/versions/latest", &r); err != nil {
		return Entry{}, err
	}
	return r.entry(), nil
}

// Package registry reads the official MCP Registry over its API v0.1.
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

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// Client reads the registry.
type Client struct {
	transport http.RoundTripper
	base      string
	limit     int
	timeout   time.Duration
}

// New returns the client of the registry at base, reached through transport, that asks a search for at most limit
// servers and bounds each request by timeout.
func New(transport http.RoundTripper, base string, limit int, timeout time.Duration) *Client {
	return &Client{transport: transport, base: base, limit: limit, timeout: timeout}
}

// Search returns the servers of the registry whose name has the words.
func (c *Client) Search(ctx context.Context, words string) ([]connectors.Entry, error) {
	query := url.Values{"search": {words}, "version": {"latest"}, "limit": {strconv.Itoa(c.limit)}}
	var list struct {
		Servers []response `json:"servers"`
	}
	if err := c.get(ctx, "/v0.1/servers?"+query.Encode(), &list); err != nil {
		return nil, err
	}
	var out []connectors.Entry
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
	return json.NewDecoder(resp.Body).Decode(v)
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

// entry returns the entry of r, and whether Duq can connect it: it is active and has a remote of the type
// streamable-http or sse, the first of which is used.
func (r response) entry() (connectors.Entry, bool) {
	if r.Meta.Official.Status != "active" {
		return connectors.Entry{}, false
	}
	for _, remote := range r.Server.Remotes {
		if remote.Type != connectors.StreamableHTTP && remote.Type != connectors.SSE {
			continue
		}
		var headers []connectors.Header
		for _, h := range remote.Headers {
			headers = append(headers, connectors.Header{
				Name: h.Name, Description: h.Description, Value: h.Value, Required: h.IsRequired,
			})
		}
		return connectors.Entry{
			Name: r.Server.Name, Title: r.Server.Title, Description: r.Server.Description,
			URL: remote.URL, Transport: remote.Type, Headers: headers,
		}, true
	}
	return connectors.Entry{}, false
}

// Get returns the latest version of the server name.
func (c *Client) Get(ctx context.Context, name string) (connectors.Entry, error) {
	var r response
	if err := c.get(ctx, "/v0.1/servers/"+url.PathEscape(name)+"/versions/latest", &r); err != nil {
		return connectors.Entry{}, err
	}
	e, ok := r.entry()
	if !ok {
		return connectors.Entry{}, fmt.Errorf("%s is not an active server with a remote address", name)
	}
	return e, nil
}

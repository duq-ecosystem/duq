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
	http  *http.Client
	base  string
	limit int
	body  int64
}

// New returns the client of the registry at base, reached through transport, that asks a search for at most limit
// servers, reads at most body bytes of an answer and bounds each request by timeout; it refuses a nil transport.
func New(transport http.RoundTripper, base string, limit int, body int64, timeout time.Duration) (*Client, error) {
	if transport == nil {
		return nil, errors.New("the registry's client has no transport")
	}
	return &Client{http: &http.Client{Transport: transport, Timeout: timeout}, base: base, limit: limit, body: body}, nil
}

// Search returns the active servers of the registry whose name has the words.
func (c *Client) Search(ctx context.Context, words string) ([]connectors.Entry, error) {
	query := url.Values{"search": {words}, "version": {"latest"}, "limit": {strconv.Itoa(c.limit)}}
	list, err := get[page](ctx, c, "/v0.1/servers?"+query.Encode())
	if err != nil {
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

// get returns the T of the JSON the registry answers to a GET of path, within the client's timeout.
func get[T any](ctx context.Context, c *Client, path string) (v T, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return v, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return v, err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return v, fmt.Errorf("the registry answered %s", resp.Status)
	}
	err = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, c.body)).Decode(&v)
	if long := (*http.MaxBytesError)(nil); errors.As(err, &long) {
		var none T
		return none, fmt.Errorf("the registry answered with more than %d bytes: %w", c.body, connectors.ErrTooLarge)
	}
	return v, err
}

// page is the servers of the registry as its API answers a search.
type page struct {
	Servers []response `json:"servers"`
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

// entry returns the entry of r with its remotes, and whether it is active.
func (r response) entry() (connectors.Entry, bool) {
	e := connectors.Entry{Name: r.Server.Name, Title: r.Server.Title, Description: r.Server.Description}
	for _, remote := range r.Server.Remotes {
		var headers []connectors.Header //nolint:prealloc // a remote without headers has none, not an empty list.
		for _, h := range remote.Headers {
			headers = append(headers, connectors.Header{
				Name: h.Name, Description: h.Description, Value: h.Value, Required: h.IsRequired,
			})
		}
		e.Remotes = append(e.Remotes, connectors.Remote{Transport: remote.Type, URL: remote.URL, Headers: headers})
	}
	return e, r.Meta.Official.Status == "active"
}

// Get returns the latest version of the server name, or an error when it is not active.
func (c *Client) Get(ctx context.Context, name string) (connectors.Entry, error) {
	r, err := get[response](ctx, c, "/v0.1/servers/"+url.PathEscape(name)+"/versions/latest")
	if err != nil {
		return connectors.Entry{}, err
	}
	e, ok := r.entry()
	if !ok {
		return connectors.Entry{}, fmt.Errorf("%s is not an active server", name)
	}
	return e, nil
}

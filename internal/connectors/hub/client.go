// Package hub is the client of the project's hub, the site where the owner's browser returns after a sign-in to an MCP
// server and where Duq takes the outcome of its sign-in.
package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// OutcomePath is the path of the hub where a wait for the outcome of a sign-in is held, and stateField the form field
// that names its state.
const (
	OutcomePath = "/oauth/outcome"
	stateField  = "state"
)

// outcome is the one JSON object the hub answers a wait with: what the authorization server sent to the callback.
type outcome struct {
	Code             string `json:"code,omitempty"`
	State            string `json:"state,omitempty"`
	Iss              string `json:"iss,omitempty"`
	Error            string `json:"error,omitempty"`
	ErrorDescription string `json:"error_description,omitempty"`
}

// Client is the core's client of the hub at url, reached through its transport: the return of a sign-in. It reads at
// most limit bytes of an outcome.
type Client struct {
	http  *http.Client
	url   string
	limit int64
}

// NewClient returns the client of the hub at url, https://<host>, reached through transport, which reads at most
// bodyLimit bytes of an outcome and follows no redirect: a wait goes to the hub alone.
func NewClient(transport http.RoundTripper, url string, bodyLimit int64) *Client {
	stay := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{http: &http.Client{Transport: transport, CheckRedirect: stay}, url: url, limit: bodyLimit}
}

// Await waits at the hub for the outcome of the sign-in of the state, in one request bounded by ctx alone: it calls
// ready once the hub answered that it holds the wait, and returns the error of ready or, then, the authorization, or
// the service's refusal as connectors.RefusalError. An outcome of another state, or with neither a code nor an error,
// is a failure of the return.
func (c *Client) Await(ctx context.Context, state string, ready func() error) (connectors.Authorization, error) {
	form := url.Values{stateField: {state}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+OutcomePath, strings.NewReader(form))
	if err != nil {
		return connectors.Authorization{}, fmt.Errorf("%w: %w", connectors.ErrReturn, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return connectors.Authorization{}, failed(ctx, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the outcome was read or the wait failed
	if resp.StatusCode != http.StatusOK {
		return connectors.Authorization{}, fmt.Errorf("%w: the hub answered %s", connectors.ErrReturn, resp.Status)
	}
	if err := ready(); err != nil {
		return connectors.Authorization{}, err
	}
	var o outcome
	if err := json.NewDecoder(io.LimitReader(resp.Body, c.limit)).Decode(&o); err != nil {
		return connectors.Authorization{}, failed(ctx, err)
	}
	switch {
	case o.State != state:
		return connectors.Authorization{}, fmt.Errorf("%w: the hub answered the outcome of another state", connectors.ErrReturn)
	case o.Error != "":
		return connectors.Authorization{}, connectors.RefusalError{Code: o.Error, Description: o.ErrorDescription}
	case o.Code == "":
		return connectors.Authorization{}, fmt.Errorf("%w: the hub answered an outcome with neither a code nor an error", connectors.ErrReturn)
	}
	return connectors.Authorization{Code: o.Code, State: o.State, Iss: o.Iss}, nil
}

// failed returns the error of a wait that failed with err: ctx's error when ctx ended, and otherwise a failure of the
// return.
func failed(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %w", connectors.ErrReturn, err)
}

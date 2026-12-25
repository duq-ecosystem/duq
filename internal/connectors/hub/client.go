// Package hub is the client of the project's hub, the site where the owner's browser returns after a sign-in to an MCP
// server and where Duq takes the outcome of its sign-in.
package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// OutcomePath is the path of the hub where a wait for the outcome of a sign-in is held, and stateField the form field
// that names its state.
const (
	OutcomePath        = "/oauth/outcome"
	CatalogPath        = "/catalog/connectors"
	PeersRegisterPath  = "/peers/register"
	PeersHeartbeatPath = "/peers/heartbeat"
	stateField         = "state"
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
// ready once the hub answered that it holds the wait, then returns the authorization, or the service's refusal as
// connectors.RefusalError. An outcome of another state, or with neither a code nor an error, is a failure of the
// return.
func (c *Client) Await(ctx context.Context, state string, ready func()) (connectors.Authorization, error) {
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
	ready()
	var o outcome
	if err := json.NewDecoder(connectors.Bounded(resp.Body, c.limit)).Decode(&o); err != nil {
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

// Catalog fetches the curated list of verified MCP connectors from the hub.
func (c *Client) Catalog(ctx context.Context) ([]connectors.Connector, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+CatalogPath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck // best-effort close after reading catalog
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the hub catalog answered %s", resp.Status)
	}
	var payload struct {
		Connectors []connectors.Connector `json:"connectors"`
	}
	if err := json.NewDecoder(connectors.Bounded(resp.Body, c.limit)).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Connectors, nil
}

// PeerMetrics is opt-in telemetry reported by a duq instance to duq-hub.
type PeerMetrics struct {
	Version         string   `json:"version,omitempty"`
	OS              string   `json:"os,omitempty"`
	Arch            string   `json:"arch,omitempty"`
	Engine          string   `json:"engine,omitempty"`
	Channels        []string `json:"channels,omitempty"`
	ConnectorsCount int      `json:"connectors_count,omitempty"`
}

// RegisterPeer registers this duq instance with duq-hub and returns its peer ID and peer API key.
func (c *Client) RegisterPeer(ctx context.Context, m PeerMetrics) (peerID, key string, err error) {
	rawBody, err := json.Marshal(m)
	if err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+PeersRegisterPath, bytes.NewReader(rawBody))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close() //nolint:errcheck // best-effort close
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("the hub peer registration answered %s", resp.Status)
	}
	var out struct {
		PeerID string `json:"peer_id"`
		Key    string `json:"key"`
	}
	if err := json.NewDecoder(connectors.Bounded(resp.Body, c.limit)).Decode(&out); err != nil {
		return "", "", err
	}
	if out.Key == "" {
		return "", "", errors.New("the hub peer registration returned an empty key")
	}
	return out.PeerID, out.Key, nil
}

// Heartbeat reports updated metrics for an already registered duq peer.
func (c *Client) Heartbeat(ctx context.Context, key string, m PeerMetrics) error {
	rawBody, err := json.Marshal(m)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+PeersHeartbeatPath, bytes.NewReader(rawBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // best-effort close
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the hub peer heartbeat answered %s", resp.Status)
	}
	return nil
}

// failed returns the error of a wait that failed with err: ctx's error when ctx ended, and otherwise a failure of the
// return.
func failed(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %w", connectors.ErrReturn, err)
}

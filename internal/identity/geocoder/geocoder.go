// Package geocoder implements identity.Geocoder over keyless Open-Meteo and Nominatim HTTP endpoints.
package geocoder

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/identity"
)

const (
	defaultForwardBase  = "https://geocoding-api.open-meteo.com"
	defaultForecastBase = "https://api.open-meteo.com"
	defaultReverseBase  = "https://nominatim.openstreetmap.org"
	defaultUserAgent    = "Duq/1.0 (+https://github.com/duq-ecosystem/duq)"
	requestTimeout      = 8 * time.Second
	maxResponseBytes    = 64 << 10
)

var (
	// ErrNilTransport reports a nil http.RoundTripper passed to New.
	ErrNilTransport = errors.New("geocoder: nil transport")
	// ErrNotFound reports a query or coordinate fix that matched no place or timezone.
	ErrNotFound = errors.New("geocoder: location not found")
)

// Option configures a Client.
type Option func(*Client)

// WithBaseURLs overrides the forward, forecast (timezone), and reverse geocoding base URLs.
func WithBaseURLs(forward, forecast, reverse string) Option {
	return func(c *Client) {
		if forward != "" {
			c.forwardBase = strings.TrimRight(forward, "/")
		}
		if forecast != "" {
			c.forecastBase = strings.TrimRight(forecast, "/")
		}
		if reverse != "" {
			c.reverseBase = strings.TrimRight(reverse, "/")
		}
	}
}

// Client resolves place queries and geographic coordinates over an injected http.RoundTripper.
type Client struct {
	http         *http.Client
	forwardBase  string
	forecastBase string
	reverseBase  string
	userAgent    string
}

var _ identity.Geocoder = (*Client)(nil)

// New returns a keyless HTTP Geocoder over transport.
func New(transport http.RoundTripper, opts ...Option) (*Client, error) {
	if transport == nil {
		return nil, ErrNilTransport
	}
	c := &Client{
		http:         &http.Client{Transport: transport},
		forwardBase:  defaultForwardBase,
		forecastBase: defaultForecastBase,
		reverseBase:  defaultReverseBase,
		userAgent:    defaultUserAgent,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c, nil
}

type forwardResponse struct {
	Results []forwardItem `json:"results"`
}

type forwardItem struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
	Country   string  `json:"country"`
	Admin1    string  `json:"admin1"`
}

// Forward resolves a human-readable city or place query into coordinates, canonical place name, and IANA timezone.
func (c *Client) Forward(ctx context.Context, query string) (identity.Location, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return identity.Location{}, ErrNotFound
	}
	items, err := c.searchForward(ctx, q, 5)
	if err != nil {
		return identity.Location{}, err
	}
	var countryHint string
	if len(items) == 0 {
		if head, tail, ok := strings.Cut(q, ","); ok && strings.TrimSpace(head) != "" {
			countryHint = strings.ToLower(strings.TrimSpace(tail))
			items, err = c.searchForward(ctx, strings.TrimSpace(head), 5)
			if err != nil {
				return identity.Location{}, err
			}
		}
	}
	if len(items) == 0 {
		return identity.Location{}, ErrNotFound
	}
	chosen := pickForwardMatch(items, countryHint)
	loc := identity.Location{
		Latitude:  chosen.Latitude,
		Longitude: chosen.Longitude,
		Place:     formatPlaceParts(chosen.Name, chosen.Admin1, chosen.Country),
		Timezone:  validTimezone(chosen.Timezone),
	}
	if err := identity.ValidateLocation(loc); err != nil {
		return identity.Location{}, err
	}
	return loc, nil
}

func (c *Client) searchForward(ctx context.Context, name string, count int) ([]forwardItem, error) {
	u := fmt.Sprintf("%s/v1/search?name=%s&count=%d&format=json", c.forwardBase, url.QueryEscape(name), count)
	var resp forwardResponse
	if err := c.getJSON(ctx, u, &resp); err != nil {
		return nil, err
	}
	return resp.Results, nil
}

func pickForwardMatch(items []forwardItem, countryHint string) forwardItem {
	if countryHint != "" {
		for _, it := range items {
			if strings.Contains(strings.ToLower(it.Country), countryHint) || strings.Contains(strings.ToLower(it.Admin1), countryHint) {
				return it
			}
		}
	}
	return items[0]
}

// Reverse resolves (lat, lon) concurrently into a human-readable place name and IANA timezone.
func (c *Client) Reverse(ctx context.Context, lat, lon float64) (place, timezone string, err error) {
	if vErr := identity.ValidateLocation(identity.Location{Latitude: lat, Longitude: lon}); vErr != nil {
		return "", "", vErr
	}
	var (
		wg       sync.WaitGroup
		revPlace string
		revTZ    string
		placeErr error
		tzErr    error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		revPlace, placeErr = c.reversePlace(ctx, lat, lon)
	}()
	go func() {
		defer wg.Done()
		revTZ, tzErr = c.reverseTimezone(ctx, lat, lon)
	}()
	wg.Wait()
	if revPlace == "" && revTZ == "" {
		return "", "", cmp.Or(placeErr, tzErr, ErrNotFound)
	}
	return revPlace, revTZ, nil
}

type forecastTZResponse struct {
	Timezone string `json:"timezone"`
}

func (c *Client) reverseTimezone(ctx context.Context, lat, lon float64) (string, error) {
	u := fmt.Sprintf("%s/v1/forecast?latitude=%s&longitude=%s&forecast_days=1&timezone=auto",
		c.forecastBase,
		strconv.FormatFloat(lat, 'f', 6, 64),
		strconv.FormatFloat(lon, 'f', 6, 64),
	)
	var resp forecastTZResponse
	if err := c.getJSON(ctx, u, &resp); err != nil {
		return "", err
	}
	tz := validTimezone(resp.Timezone)
	if tz == "" {
		return "", ErrNotFound
	}
	return tz, nil
}

type nominatimResponse struct {
	Name        string           `json:"name"`
	DisplayName string           `json:"display_name"`
	Address     nominatimAddress `json:"address"`
}

type nominatimAddress struct {
	City         string `json:"city"`
	Town         string `json:"town"`
	Municipality string `json:"municipality"`
	Village      string `json:"village"`
	Suburb       string `json:"suburb"`
	County       string `json:"county"`
	State        string `json:"state"`
	Country      string `json:"country"`
}

func (c *Client) reversePlace(ctx context.Context, lat, lon float64) (string, error) {
	u := fmt.Sprintf("%s/reverse?format=jsonv2&lat=%s&lon=%s&zoom=10",
		c.reverseBase,
		strconv.FormatFloat(lat, 'f', 6, 64),
		strconv.FormatFloat(lon, 'f', 6, 64),
	)
	var resp nominatimResponse
	if err := c.getJSON(ctx, u, &resp); err != nil {
		return "", err
	}
	locality := cmp.Or(
		strings.TrimSpace(resp.Address.City),
		strings.TrimSpace(resp.Address.Town),
		strings.TrimSpace(resp.Address.Municipality),
		strings.TrimSpace(resp.Address.Village),
		strings.TrimSpace(resp.Address.County),
		strings.TrimSpace(resp.Address.Suburb),
		strings.TrimSpace(resp.Name),
	)
	formatted := formatPlaceParts(locality, resp.Address.State, resp.Address.Country)
	if formatted != "" {
		return formatted, nil
	}
	if dn := strings.TrimSpace(resp.DisplayName); dn != "" {
		return dn, nil
	}
	return "", ErrNotFound
}

func (c *Client) getJSON(ctx context.Context, rawURL string, out any) error {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	body, readErr := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	closeErr := res.Body.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("geocoder: HTTP %d", res.StatusCode)
	}
	return json.Unmarshal(body, out)
}

func formatPlaceParts(city, region, country string) string {
	var parts []string
	for _, raw := range []string{city, region, country} {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if len(parts) > 0 && strings.EqualFold(parts[len(parts)-1], v) {
			continue
		}
		parts = append(parts, v)
	}
	return strings.Join(parts, ", ")
}

func validTimezone(raw string) string {
	tz := strings.TrimSpace(raw)
	if tz == "" {
		return ""
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return ""
	}
	return tz
}

package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
)

// bodyLimit is the bound of an answer of the registry in the tests that do not pass it.
const bodyLimit = 1 << 20

// answer is an http.RoundTripper that answers every request with the status and the body, and keeps the requests.
type answer struct {
	status   int
	body     string
	requests *[]*http.Request
}

func (a answer) RoundTrip(req *http.Request) (*http.Response, error) {
	*a.requests = append(*a.requests, req)
	return &http.Response{
		StatusCode: a.status,
		Status:     fmt.Sprintf("%d %s", a.status, http.StatusText(a.status)),
		Body:       io.NopCloser(strings.NewReader(a.body)),
		Request:    req,
	}, nil
}

// entry is a registry entry with the status and the remotes, as JSON.
func entry(name, status, remotes string) string {
	return `{"server":{"$schema":"https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",` +
		`"name":"` + name + `","title":"Title of ` + name + `","description":"About ` + name + `","version":"1.0.0",` +
		`"remotes":` + remotes + `},"_meta":{"io.modelcontextprotocol.registry/official":{"status":"` + status + `",` +
		`"statusChangedAt":"2026-12-01T00:00:00Z","publishedAt":"2026-12-01T00:00:00Z","isLatest":true}}}`
}

// Pipeline: The client of the registry keeps the active servers with their remotes.
// Pipeline: The registry is searched and read as before.
func TestSearchKeepsTheActiveServersWithTheirRemotes(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	body := `{"servers":[` +
		entry("io.example/docs", "active", `[{"type":"stdio"},{"type":"sse","url":"https://docs.example/sse",`+
			`"headers":[{"name":"Authorization","description":"The token","isRequired":true,"value":"Bearer {token}"}]},`+
			`{"type":"streamable-http","url":"https://docs.example/mcp"}]`) + `,` +
		entry("io.example/packages", "active", `null`) + `,` +
		entry("io.example/old", "deprecated", `[{"type":"streamable-http","url":"https://old.example/mcp"}]`) +
		`],"metadata":{"count":3}}`
	client := newClient(t, answer{status: http.StatusOK, body: body, requests: &requests}, bodyLimit)

	got, err := client.Search(t.Context(), "docs and more")

	want := []connectors.Entry{{
		Name: "io.example/docs", Title: "Title of io.example/docs", Description: "About io.example/docs",
		Remotes: []connectors.Remote{
			{Transport: "stdio"},
			{Transport: "sse", URL: "https://docs.example/sse", Headers: []connectors.Header{
				{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
			}},
			{Transport: "streamable-http", URL: "https://docs.example/mcp"},
		},
	}, {Name: "io.example/packages", Title: "Title of io.example/packages", Description: "About io.example/packages"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Search(%q) = %+v, %v; want %+v, nil", "docs and more", got, err, want)
	}
	if len(requests) != 1 || requests[0].Method != http.MethodGet ||
		requests[0].URL.String() != "https://registry.test/v0.1/servers?limit=7&search=docs+and+more&version=latest" {
		t.Errorf("Search asked the registry %v; want one GET of the search", requests)
	}
}

// Pipeline: An answer of the registry past the bound fails the request.
func TestAnAnswerOfTheRegistryPastTheBoundFailsTheRequest(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	one := entry("io.example/docs", "active", `[{"type":"streamable-http","url":"https://docs.example/mcp"}]`)
	want := connectors.TooLargeError{Limit: 100}

	found, err := newClient(t, answer{status: http.StatusOK, body: `{"servers":[` + one + `]}`, requests: &requests}, 100).Search(t.Context(), "docs")
	if len(found) != 0 || !errors.Is(err, want) {
		t.Errorf("Search() of an answer past the bound = %+v, %v; want no entry and %q", found, err, want)
	}

	got, err := newClient(t, answer{status: http.StatusOK, body: one, requests: &requests}, 100).Get(t.Context(), "io.example/docs")
	if !reflect.DeepEqual(got, connectors.Entry{}) || !errors.Is(err, want) {
		t.Errorf("Get() of an answer past the bound = %+v, %v; want no entry and %q", got, err, want)
	}
}

// silent is an http.RoundTripper that answers nothing until its request ends.
type silent struct{}

func (silent) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

// Pipeline: A registry that stalls is told in time.
func TestARegistryThatStallsIsToldInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		_, err := newClient(t, silent{}, bodyLimit).Search(t.Context(), "docs")

		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != time.Minute {
			t.Errorf("Search(%q) = %v after %v; want %v after %v", "docs", err, time.Since(start), context.DeadlineExceeded, time.Minute)
		}
	})
}

// held is an http.RoundTripper that answers as the registry of r: a search with its entries whose name has the
// words, a get with the entry of the name, or with the deleted entry of a name it does not hold, and every request
// with the status 503 when r fails.
type held struct {
	t *testing.T
	r connectorstest.Registry
}

func (h held) RoundTrip(req *http.Request) (*http.Response, error) {
	if h.r.Err != nil {
		return answer{status: http.StatusServiceUnavailable, requests: &[]*http.Request{}}.RoundTrip(req)
	}
	var body string
	if name, got := strings.CutPrefix(req.URL.EscapedPath(), "/v0.1/servers/"); got {
		name, err := url.PathUnescape(strings.TrimSuffix(name, "/versions/latest"))
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(h.r.Entries, func(e connectors.Entry) bool { return e.Name == name })
		body = h.listed(connectors.Entry{Name: name}, "deleted")
		if i >= 0 {
			body = h.listed(h.r.Entries[i], "active")
		}
	} else {
		var found []string
		for _, e := range h.r.Entries {
			if strings.Contains(e.Name, req.URL.Query().Get("search")) {
				found = append(found, h.listed(e, "active"))
			}
		}
		body = `{"servers":[` + strings.Join(found, ",") + `]}`
	}
	return answer{status: http.StatusOK, body: body, requests: &[]*http.Request{}}.RoundTrip(req)
}

// listed returns the entry e of the status as the registry's API answers it.
func (h held) listed(e connectors.Entry, status string) string {
	remotes := make([]map[string]any, 0, len(e.Remotes))
	for _, r := range e.Remotes {
		headers := make([]map[string]any, 0, len(r.Headers))
		for _, header := range r.Headers {
			headers = append(headers, map[string]any{
				"name": header.Name, "description": header.Description, "value": header.Value, "isRequired": header.Required,
			})
		}
		remotes = append(remotes, map[string]any{"type": r.Transport, "url": r.URL, "headers": headers})
	}
	packages := make([]map[string]any, 0, len(e.Packages))
	for _, p := range e.Packages {
		arguments := make([]map[string]any, 0, len(p.Arguments))
		for _, a := range p.Arguments {
			format := "string"
			if a.Boolean {
				format = "boolean"
			}
			arguments = append(arguments, map[string]any{"name": a.Name, "value": a.Value, "isRequired": a.Required, "format": format})
		}
		variables := make([]map[string]any, 0, len(p.Variables))
		for _, v := range p.Variables {
			variables = append(variables, map[string]any{
				"name": v.Name, "description": v.Description, "default": v.Value, "isRequired": v.Required,
			})
		}
		packages = append(packages, map[string]any{
			"registryType": p.Type, "identifier": p.Identifier, "version": p.Version,
			"transport": map[string]any{"type": p.Transport}, "packageArguments": arguments, "environmentVariables": variables,
		})
	}
	body, err := json.Marshal(map[string]any{
		"server": map[string]any{
			"name": e.Name, "title": e.Title, "description": e.Description, "remotes": remotes, "packages": packages,
		},
		"_meta": map[string]any{"io.modelcontextprotocol.registry/official": map[string]any{"status": status}},
	})
	if err != nil {
		h.t.Error(err)
	}
	return string(body)
}

// Pipeline: The client of the registry keeps the packages of an entry.
func TestTheClientKeepsTheContractOfTheRegistry(t *testing.T) {
	t.Parallel()
	connectorstest.RegistryContract(t, func(t *testing.T, r connectorstest.Registry) connectors.Registry {
		t.Helper()
		return newClient(t, held{t: t, r: r}, bodyLimit)
	})
}

// newClient returns the client of New, failing the test when New refuses.
func newClient(t *testing.T, transport http.RoundTripper, body int64) *Client {
	t.Helper()
	c, err := New(transport, "https://registry.test", 7, body, time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

// Pipeline: A client built without a transport is refused.
func TestNewRefusesAClientWithoutATransport(t *testing.T) {
	t.Parallel()
	if _, err := New(nil, "https://registry.test", 7, bodyLimit, time.Minute); err == nil {
		t.Error("New(nil, ...) = nil error; want the refusal of a client without a transport")
	}
}

func TestSearchEmptyOmitsSearchParam(t *testing.T) {
	t.Parallel()
	var reqs []*http.Request
	c := newClient(t, answer{status: http.StatusOK, body: `{"servers":[]}`, requests: &reqs}, bodyLimit)
	if _, err := c.Search(t.Context(), ""); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(reqs) != 1 || strings.Contains(reqs[0].URL.RawQuery, "search=") {
		t.Errorf("empty Search requests = %v, want 1 request without search parameter", reqs)
	}
}

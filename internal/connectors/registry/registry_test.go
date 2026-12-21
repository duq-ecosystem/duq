package registry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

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
	client := New(answer{status: http.StatusOK, body: body, requests: &requests}, "https://registry.test", 7, time.Minute)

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

func TestAnAnswerOtherThan200IsAnErrorWithTheStatus(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	client := New(answer{status: http.StatusBadRequest, body: `{"title":"Bad Request"}`, requests: &requests}, "https://registry.test", 7, time.Minute)

	_, err := client.Search(t.Context(), "zz")

	if err == nil || err.Error() != "the registry answered 400 Bad Request" {
		t.Errorf("Search(%q) = %v; want the error %q", "zz", err, "the registry answered 400 Bad Request")
	}
}

// silent is an http.RoundTripper that answers nothing until its request ends.
type silent struct{}

func (silent) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestARegistryThatStallsIsToldInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		_, err := New(silent{}, "https://registry.test", 7, time.Minute).Search(t.Context(), "docs")

		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != time.Minute {
			t.Errorf("Search(%q) = %v after %v; want %v after %v", "docs", err, time.Since(start), context.DeadlineExceeded, time.Minute)
		}
	})
}

func TestGetReadsTheLatestVersionOfTheServer(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	body := entry("io.example/docs", "active", `[{"type":"streamable-http","url":"https://docs.example/mcp"}]`)
	client := New(answer{status: http.StatusOK, body: body, requests: &requests}, "https://registry.test", 7, time.Minute)

	got, err := client.Get(t.Context(), "io.example/docs")

	want := connectors.Entry{
		Name: "io.example/docs", Title: "Title of io.example/docs", Description: "About io.example/docs",
		Remotes: []connectors.Remote{{Transport: "streamable-http", URL: "https://docs.example/mcp"}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Get(%q) = %+v, %v; want %+v, nil", "io.example/docs", got, err, want)
	}
	if len(requests) != 1 || requests[0].URL.String() != "https://registry.test/v0.1/servers/io.example%2Fdocs/versions/latest" {
		t.Errorf("Get asked the registry %v; want one GET of the latest version", requests)
	}
}

func TestGetOfAServerThatIsNotActiveIsAnError(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	body := entry("io.example/old", "deprecated", `[{"type":"streamable-http","url":"https://old.example/mcp"}]`)
	client := New(answer{status: http.StatusOK, body: body, requests: &requests}, "https://registry.test", 7, time.Minute)

	_, err := client.Get(t.Context(), "io.example/old")

	if err == nil || err.Error() != "io.example/old is not an active server" {
		t.Errorf("Get(%q) = %v; want the error %q", "io.example/old", err, "io.example/old is not an active server")
	}
}

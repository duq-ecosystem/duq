package registry

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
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

func TestSearchGivesTheEntriesAsTheRegistryAnswersThem(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	body := `{"servers":[` +
		entry("io.example/docs", "active", `[{"type":"stdio"},{"type":"sse","url":"https://docs.example/sse",`+
			`"headers":[{"name":"Authorization","description":"The token","isRequired":true,"value":"Bearer {token}"}]},`+
			`{"type":"streamable-http","url":"https://docs.example/mcp"}]`) + `,` +
		entry("io.example/packages", "active", `null`) + `,` +
		entry("io.example/old", "deprecated", `[{"type":"streamable-http","url":"https://old.example/mcp"}]`) +
		`],"metadata":{"count":3}}`
	client := New(answer{status: http.StatusOK, body: body, requests: &requests}, Config{Base: "https://registry.test", Limit: 7, Timeout: time.Minute, Body: 1 << 20})

	got, err := client.Search(t.Context(), "docs and more")

	want := []Entry{{
		Name: "io.example/docs", Title: "Title of io.example/docs", Description: "About io.example/docs", Active: true,
		Remotes: []Remote{
			{Type: "stdio", Headers: []Header{}},
			{Type: "sse", URL: "https://docs.example/sse", Headers: []Header{
				{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
			}},
			{Type: "streamable-http", URL: "https://docs.example/mcp", Headers: []Header{}},
		},
	}, {
		Name: "io.example/packages", Title: "Title of io.example/packages", Description: "About io.example/packages",
		Active: true,
	}, {
		Name: "io.example/old", Title: "Title of io.example/old", Description: "About io.example/old",
		Remotes: []Remote{{Type: "streamable-http", URL: "https://old.example/mcp", Headers: []Header{}}},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Search returned %+v, %v; want %+v", got, err, want)
	}
	if len(requests) != 1 || requests[0].Method != http.MethodGet ||
		requests[0].URL.String() != "https://registry.test/v0.1/servers?limit=7&search=docs+and+more&version=latest" {
		t.Fatalf("the registry was asked %v, want one GET of the search", requests)
	}
}

func TestAnAnswerOtherThan200IsAnErrorWithTheStatus(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	client := New(answer{status: http.StatusBadRequest, body: `{"title":"Bad Request"}`, requests: &requests}, Config{Base: "https://registry.test", Limit: 7, Timeout: time.Minute, Body: 1 << 20})

	_, err := client.Search(t.Context(), "zz")

	if err == nil || err.Error() != "the registry answered 400 Bad Request" {
		t.Fatalf("Search returned %v, want the status named", err)
	}
}

func TestGetReadsTheLatestVersionOfTheServer(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	body := entry("io.example/docs", "active", `[{"type":"streamable-http","url":"https://docs.example/mcp"}]`)
	client := New(answer{status: http.StatusOK, body: body, requests: &requests}, Config{Base: "https://registry.test", Limit: 7, Timeout: time.Minute, Body: 1 << 20})

	got, err := client.Get(t.Context(), "io.example/docs")

	want := Entry{
		Name: "io.example/docs", Title: "Title of io.example/docs", Description: "About io.example/docs", Active: true,
		Remotes: []Remote{{Type: "streamable-http", URL: "https://docs.example/mcp", Headers: []Header{}}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Get returned %+v, %v; want %+v", got, err, want)
	}
	if len(requests) != 1 || requests[0].URL.String() != "https://registry.test/v0.1/servers/io.example%2Fdocs/versions/latest" {
		t.Fatalf("the registry was asked %v, want one GET of the latest version", requests)
	}
}

func TestARegistryResponsePastTheBoundFailsTheSearch(t *testing.T) {
	t.Parallel()
	var requests []*http.Request
	body := `{"servers":[` + entry("io.example/docs", "active", `[{"type":"streamable-http","url":"https://docs.example/mcp"}]`) + `]}`
	client := New(answer{status: http.StatusOK, body: body, requests: &requests}, Config{Base: "https://registry.test", Limit: 7, Timeout: time.Minute, Body: 100})

	_, err := client.Search(t.Context(), "docs")

	var past *http.MaxBytesError
	if !errors.As(err, &past) || past.Limit != 100 {
		t.Fatalf("Search returned %v, want the bound of 100 bytes passed", err)
	}
}

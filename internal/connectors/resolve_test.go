package connectors

import (
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors/registry"
)

func TestTheFirstRemoteOfATransportDuqSpeaksIsOffered(t *testing.T) {
	t.Parallel()
	e := registry.Entry{
		Name: "io.example/docs", Title: "Title of io.example/docs", Description: "About io.example/docs", Active: true,
		Remotes: []registry.Remote{
			{Type: "stdio"},
			{Type: "sse", URL: "https://docs.example/sse", Headers: []registry.Header{
				{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
			}},
			{Type: "streamable-http", URL: "https://docs.example/mcp"},
		},
	}

	got, ok := offered(e)

	want := offer{
		Name: "io.example/docs", Title: "Title of io.example/docs", Description: "About io.example/docs",
		URL: "https://docs.example/sse", Transport: "sse",
		Headers: []Header{{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true}},
	}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("offered returned %+v, %v; want %+v", got, ok, want)
	}
}

func TestAnEntryDuqCannotConnectIsNotOffered(t *testing.T) {
	t.Parallel()
	remote := registry.Remote{Type: "streamable-http", URL: "https://old.example/mcp"}
	for name, e := range map[string]registry.Entry{
		"deprecated":    {Name: "io.example/old", Remotes: []registry.Remote{remote}},
		"packages only": {Name: "io.example/old", Active: true},
		"a NUL character": {Name: "io.example/old", Active: true, Remotes: []registry.Remote{{
			Type: "streamable-http", URL: "https://old.example/mcp",
			Headers: []registry.Header{{Name: "Authorization", Description: "The\x00token", Required: true}},
		}}},
	} {
		if got, ok := offered(e); ok {
			t.Errorf("offered of the entry %s returned %+v, want it not offered", name, got)
		}
	}
}

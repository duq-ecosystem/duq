package main

import (
	"net/url"
	"regexp"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// connectorName matches the name of a connector: words of a-z and 0-9 joined by dashes, of at most 24 characters.
var connectorName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func TestTheShippedListIsWellFormed(t *testing.T) {
	t.Parallel()
	list, err := featured()
	if err != nil || len(list) == 0 {
		t.Fatalf("featured returned %d servers, %v; want the shipped servers", len(list), err)
	}
	seen := map[string]bool{}
	for _, f := range list {
		u, err := url.Parse(f.URL)
		switch {
		case !connectorName.MatchString(f.Name) || len(f.Name) > 24 || seen[f.Name]:
			t.Errorf("%+v: the name is not a unique connector's name", f)
		case f.Title == "" || f.Description == "":
			t.Errorf("%+v: no title or description", f)
		case err != nil || u.Scheme != "https" || u.Host == "":
			t.Errorf("%+v: the address is not an https address", f)
		case f.Transport != connectors.StreamableHTTP && f.Transport != connectors.SSE:
			t.Errorf("%+v: the transport is neither streamable-http nor sse", f)
		}
		seen[f.Name] = true
	}
}

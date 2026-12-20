package connectors

import (
	"net/url"
	"testing"
)

func TestTheShippedListIsWellFormed(t *testing.T) {
	t.Parallel()
	list, err := loadFeatured()
	if err != nil || len(list) == 0 {
		t.Fatalf("loadFeatured returned %d servers, %v; want the shipped servers", len(list), err)
	}
	seen := map[string]bool{}
	for _, f := range list {
		u, err := url.Parse(f.URL)
		switch {
		case f.Name == "" || connectorName(f.Name) != f.Name || seen[f.Name]:
			t.Errorf("%+v: the name is not a unique connector's name", f)
		case f.Title == "" || f.Description == "":
			t.Errorf("%+v: no title or description", f)
		case err != nil || u.Scheme != "https" || u.Host == "":
			t.Errorf("%+v: the address is not an https address", f)
		case f.Transport != "streamable-http" && f.Transport != "sse":
			t.Errorf("%+v: the transport is neither streamable-http nor sse", f)
		}
		seen[f.Name] = true
	}
}

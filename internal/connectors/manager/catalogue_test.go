package manager_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
)

// unasked is an http.RoundTripper that counts the requests it is sent and answers none.
type unasked struct{ asked int }

func (u *unasked) RoundTrip(*http.Request) (*http.Response, error) {
	u.asked++
	return nil, errors.New("the registry was asked")
}

func TestPipelineAShippedServerResolvesWithoutTheRegistry(t *testing.T) {
	t.Parallel()
	transport := &unasked{}
	featured, err := manager.LoadFeatured()
	if err != nil {
		t.Fatal(err)
	}
	f := featured[0]
	got, failed, err := manager.Resolve(t.Context(), registry.New(transport, "https://registry.test", 10, time.Minute), f.Name,
		func(string, string) (bool, error) { return false, nil })
	want := connectors.Connector{Name: f.Name, Title: f.Title, URL: f.URL, Transport: f.Transport}
	if err != nil || failed != nil || got.Name != want.Name || got.Title != want.Title || got.URL != want.URL ||
		got.Transport != want.Transport || transport.asked != 0 {
		t.Fatalf("resolve(%q) = %+v, %v, the registry asked %d times; want %+v and the registry not asked",
			f.Name, got, errors.Join(failed, err), transport.asked, want)
	}
}

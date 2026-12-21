package manager

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestPipelineAServerIsReachedWithItsKeptKey(t *testing.T) {
	t.Parallel()
	v := newVault(secretstest.New(), "https://duq.example")
	c := connectors.Connector{Name: "a", URL: "https://a.example/mcp", Transport: streamableHTTP,
		Headers: []connectors.Header{{Name: "X-Key", Value: "Bearer {key}", Required: true}}}
	if err := v.setKeys(t.Context(), c.Name, map[string]string{"X-Key": "Bearer k"}); err != nil {
		t.Fatal(err)
	}
	s, err := v.server(t.Context(), c)
	if err != nil || s.URL != c.URL || s.Headers["X-Key"] != "Bearer k" {
		t.Fatalf("server = %+v, %v; want %s with the header X-Key: Bearer k", s, err, c.URL)
	}
}

func TestPipelineForgettingAServerRemovesItsKeyAndItsGrant(t *testing.T) {
	t.Parallel()
	store := secretstest.New()
	v := newVault(store, "https://duq.example")
	if err := v.setKeys(t.Context(), "a", map[string]string{"X-Key": "k"}); err != nil {
		t.Fatal(err)
	}
	if err := v.keep("a")(t.Context(), json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if err := v.forget(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"connector/a", "oauth/a"} {
		if _, err := store.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%s) = %v; want ErrNotFound", name, err)
		}
	}
}

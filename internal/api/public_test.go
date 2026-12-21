package api_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

// askPublic serves GET path by the routes of the public listener of the public address publicURL and returns the
// response.
func askPublic(publicURL, path string) *httptest.ResponseRecorder {
	log := slog.New(slog.DiscardHandler)
	rec := httptest.NewRecorder()
	signIns := manager.NewSignIns(publicURL, time.Minute, time.Minute, func(context.Context, string) {})
	api.WithRequestID(log, api.Public(log, publicURL, signIns)).ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
	return rec
}

func TestTheDocumentNamesTheClient(t *testing.T) {
	t.Parallel()
	rec := askPublic("https://duq.example", "/oauth/client.json")

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("GET /oauth/client.json answered %d of %q, want 200 of application/json", rec.Code,
			rec.Header().Get("Content-Type"))
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("the body %q is not a JSON object: %v", rec.Body.String(), err)
	}
	want := map[string]any{
		"client_id":                  "https://duq.example/oauth/client.json",
		"client_name":                "Duq",
		"redirect_uris":              []any{"https://duq.example/oauth/callback"},
		"grant_types":                []any{"authorization_code", "refresh_token"},
		"response_types":             []any{"code"},
		"token_endpoint_auth_method": "none",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the document is %v, want %v", got, want)
	}
}

func TestThePublicListenerServesNothingElse(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/health", "/nodes/server"} {
		if rec := askPublic("https://duq.example", path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404", path, rec.Code)
		}
	}
}

func TestWithoutAPublicAddressTheDocumentIsNotServed(t *testing.T) {
	t.Parallel()
	if rec := askPublic("", "/oauth/client.json"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /oauth/client.json answered %d %q, want 404", rec.Code, rec.Body.String())
	}
}

func TestThePublicListenerServesTheCallback(t *testing.T) {
	t.Parallel()
	rec := askPublic("https://duq.example", "/oauth/callback?state=unknown&code=code")

	want := "This sign-in link is no longer good. Ask Duq to connect the server again."
	if rec.Code != http.StatusNotFound || rec.Body.String() != want {
		t.Errorf("GET /oauth/callback answered %d %q, want 404 %q", rec.Code, rec.Body.String(), want)
	}
}

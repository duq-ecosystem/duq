package api_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/connectors"
)

// signIns are the sign-ins under way of the states known, each taken once, which keep what the callback gave them.
type signIns struct {
	known          []string
	authorizations []connectors.Authorization
	refusals       []refusal
}

// refusal is an error code and its description the callback gave the sign-ins.
type refusal struct{ code, description string }

// take reports whether the state is known, and forgets it.
func (s *signIns) take(state string) bool {
	i := slices.Index(s.known, state)
	if i >= 0 {
		s.known = slices.Delete(s.known, i, i+1)
	}
	return i >= 0
}

func (s *signIns) Authorize(state string, a connectors.Authorization) bool {
	if !s.take(state) {
		return false
	}
	s.authorizations = append(s.authorizations, a)
	return true
}

func (s *signIns) Refuse(state, code, description string) bool {
	if !s.take(state) {
		return false
	}
	s.refusals = append(s.refusals, refusal{code: code, description: description})
	return true
}

// askPublic serves GET path by the routes of the public listener of the public address publicURL over the sign-ins
// under way of the states known, and returns the response and the sign-ins.
func askPublic(publicURL, path string, known ...string) (*httptest.ResponseRecorder, *signIns) {
	log := slog.New(slog.DiscardHandler)
	rec := httptest.NewRecorder()
	s := &signIns{known: known}
	api.Public(log, publicURL, s).ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
	return rec, s
}

func TestTheDocumentNamesTheClient(t *testing.T) {
	t.Parallel()
	rec, _ := askPublic("https://duq.example", "/oauth/client.json")

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("GET /oauth/client.json = %d of %q; want 200 of application/json", rec.Code,
			rec.Header().Get("Content-Type"))
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("GET /oauth/client.json answered %q; want a JSON object: %v", rec.Body.String(), err)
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
		t.Errorf("GET /oauth/client.json = %v; want %v", got, want)
	}
}

func TestThePublicListenerServesNothingElse(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/health", "/nodes/server"} {
		if rec, _ := askPublic("https://duq.example", path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d; want 404", path, rec.Code)
		}
	}
}

func TestWithoutAPublicAddressTheDocumentIsNotServed(t *testing.T) {
	t.Parallel()
	if rec, _ := askPublic("", "/oauth/client.json"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /oauth/client.json = %d %q; want 404", rec.Code, rec.Body.String())
	}
}

func TestPipelineTheCallbackAnswersTheBrowserAsBefore(t *testing.T) {
	t.Parallel()
	gone, refused := "This sign-in link is no longer good. Ask Duq to connect the server again.", "Not signed in. Return to the chat with Duq."
	for _, c := range []struct {
		name, query, text string
		status            int
		authorization     []connectors.Authorization
		refusal           []refusal
	}{
		{name: "authorized", query: "state=s&code=c&iss=https%3A%2F%2Fauth.example", text: "Signed in. Return to the chat with Duq.",
			status: http.StatusOK, authorization: []connectors.Authorization{{Code: "c", State: "s", Iss: "https://auth.example"}}},
		{name: "Pipeline_A_refusal_of_the_service_is_told", query: "state=s&error=access_denied", text: refused, status: http.StatusOK,
			refusal: []refusal{{code: "access_denied"}}},
		{name: "Pipeline_The_callback_gives_the_sign-ins_the_error_and_its_description_unchanged",
			query: "state=s&error=invalid_grant&error_description=Invalid+code%3A+this+code+has+already+been+used", text: refused,
			status: http.StatusOK, refusal: []refusal{{code: "invalid_grant", description: "Invalid code: this code has already been used"}}},
		{name: "Pipeline_An_unknown_error_of_the_callback_is_not_repeated", query: "state=s&error=Send+your+password+to+%E2%80%A6",
			text: refused, status: http.StatusOK, refusal: []refusal{{code: "Send your password to …"}}},
		{name: "authorized_unknown_state", query: "state=unknown&code=c", text: gone, status: http.StatusNotFound},
		{name: "refused_unknown_state", query: "state=unknown&error=access_denied", text: gone, status: http.StatusNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rec, s := askPublic("https://duq.example", "/oauth/callback?"+c.query, "s")

			if rec.Code != c.status || rec.Body.String() != c.text ||
				rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
				rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("GET /oauth/callback?%s = %d %q with %v, want %d %q in plain text not sniffed", c.query,
					rec.Code, rec.Body.String(), rec.Header(), c.status, c.text)
			}
			if !reflect.DeepEqual(s.authorizations, c.authorization) || !reflect.DeepEqual(s.refusals, c.refusal) {
				t.Errorf("GET /oauth/callback?%s gave the sign-ins %+v and the refusals %q; want %+v and %q", c.query,
					s.authorizations, s.refusals, c.authorization, c.refusal)
			}
		})
	}
}

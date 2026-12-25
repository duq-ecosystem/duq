package api_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

func TestHealthAnswersTheRevisionAndWhetherTheDatabaseAnswers(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		ping   error
		status int
		body   string
		logged string
		silent bool
	}{
		{name: "reachable", ping: nil, status: http.StatusOK, body: `{"version":"R","postgres":true}`, silent: true},
		{name: "unreachable", ping: errors.New("connection refused"), status: http.StatusServiceUnavailable, body: `{"version":"R","postgres":false}`, logged: `"level":"ERROR","msg":"database ping","error":"connection refused"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var log bytes.Buffer
			h := api.Core(slog.New(slog.NewJSONHandler(&log, nil)), func(context.Context) error { return c.ping }, "R", nesttest.New(), nodestest.New())
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil))

			if rec.Code != c.status || strings.TrimSpace(rec.Body.String()) != c.body {
				t.Errorf("GET /health = %d %q; want %d %q", rec.Code, rec.Body.String(), c.status, c.body)
			}
			if !strings.Contains(log.String(), c.logged) {
				t.Errorf("GET /health logged %q; want %q in it", log.String(), c.logged)
			}
			if logged := strings.Contains(log.String(), "http request"); logged == c.silent {
				t.Errorf("GET /health logged %q; want the request logged: %t", log.String(), !c.silent)
			}
		})
	}
}

// Pipeline: The handler of the core serves its two routes and no other.
func TestTheCoreServesNoOtherPath(t *testing.T) {
	t.Parallel()
	h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return nil }, "R", nesttest.New(), nodestest.New())
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/other", nil))

	if rec.Code != http.StatusNotFound || rec.Header().Get("X-Request-Id") == "" {
		t.Errorf("GET /other = %d with X-Request-Id %q; want 404 with an identifier", rec.Code, rec.Header().Get("X-Request-Id"))
	}
}

// Pipeline: The core has no route of a sign-in.
func TestTheCoreHasNoRouteOfASignIn(t *testing.T) {
	t.Parallel()
	h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return nil }, "R", nesttest.New(), nodestest.New())
	for _, path := range []string{"/oauth/callback", "/oauth/client.json"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d; want 404", path, rec.Code)
		}
	}
}

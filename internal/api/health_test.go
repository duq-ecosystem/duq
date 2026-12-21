package api_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

func TestHealthAnswersTheRevisionAndWhetherTheDatabaseAnswers(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		ping   error
		status int
		body   string
	}{
		{name: "reachable", ping: nil, status: http.StatusOK, body: `{"version":"R","postgres":true}`},
		{name: "unreachable", ping: errors.New("connection refused"), status: http.StatusServiceUnavailable, body: `{"version":"R","postgres":false}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return c.ping }, "R", nodestest.New())
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil))

			if rec.Code != c.status || strings.TrimSpace(rec.Body.String()) != c.body {
				t.Errorf("GET /health = %d %q, want %d %q", rec.Code, rec.Body.String(), c.status, c.body)
			}
		})
	}
}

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
)

// checkHealth serves GET /health by the core's handler of the revision R on the database ping pings, logging to log,
// and returns the response.
func checkHealth(log *slog.Logger, ping func(context.Context) error) *httptest.ResponseRecorder {
	h := api.Health(log, ping, "R")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", nil))
	return rec
}

func TestHealthWithTheDatabaseReachable(t *testing.T) {
	t.Parallel()
	rec := checkHealth(slog.New(slog.DiscardHandler), func(context.Context) error { return nil })

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"version":"R","postgres":true}` {
		t.Fatalf("GET /health answered %d %q, want 200 {\"version\":\"R\",\"postgres\":true}", rec.Code, rec.Body.String())
	}
}

func TestHealthWithTheDatabaseUnreachableLogsTheError(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	rec := checkHealth(slog.New(slog.NewJSONHandler(&log, nil)), func(context.Context) error { return errors.New("connection refused") })

	if rec.Code != http.StatusServiceUnavailable || strings.TrimSpace(rec.Body.String()) != `{"version":"R","postgres":false}` {
		t.Fatalf("GET /health answered %d %q, want 503 {\"version\":\"R\",\"postgres\":false}", rec.Code, rec.Body.String())
	}
	if !strings.Contains(log.String(), `"level":"ERROR"`) || !strings.Contains(log.String(), `"error":"connection refused"`) {
		t.Fatalf("the log holds %q, want the ping's error at the level error", log.String())
	}
}

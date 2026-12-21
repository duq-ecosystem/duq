package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

// lookUp serves GET /nodes/<name> by the core's routes on nodes in ctx and returns the response.
func lookUp(ctx context.Context, nodes *nodestest.Memory, name string) *httptest.ResponseRecorder {
	h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return nil }, "R", nodes)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/nodes/"+name, nil))
	return rec
}

// body decodes the JSON object of the response.
func body(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("the body %q is not a JSON object of texts: %v", rec.Body.String(), err)
	}
	return out
}

func TestLookupOfAConnectedNode(t *testing.T) {
	t.Parallel()
	nodes := nodestest.New()
	nodes.Hold("alpha", "R")

	rec := lookUp(t.Context(), nodes, "alpha")

	if got := body(t, rec); rec.Code != http.StatusOK || len(got) != 2 || got["name"] != "alpha" || got["version"] != "R" {
		t.Errorf("GET /nodes/alpha = %d %v, want 200 {name: alpha, version: R}", rec.Code, got)
	}
	id := rec.Header().Get("X-Request-Id")
	if asked := nodes.Asked("alpha"); id == "" || !slices.Equal(asked, []string{id}) {
		t.Errorf("the node was asked with %v, want once with the response's X-Request-Id %q", asked, id)
	}
}

func TestALookupThatFailsIsAnsweredWithItsError(t *testing.T) {
	t.Parallel()
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for _, c := range []struct {
		name   string
		node   string
		ctx    context.Context //nolint:containedctx // the context of the row's request: one has ended.
		status int
		error  string
	}{
		{name: "invalid_name", node: "Alpha.1", ctx: t.Context(), status: http.StatusBadRequest, error: "invalid node name"},
		{name: "absent", node: "beta", ctx: t.Context(), status: http.StatusNotFound, error: "node not found"},
		{name: "remote_error", node: "gamma", ctx: t.Context(), status: http.StatusBadGateway, error: "node error: boom"},
		{name: "request_ended", node: "alpha", ctx: ended, status: http.StatusInternalServerError, error: "node lookup failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			nodes := nodestest.New()
			nodes.Hold("alpha", "R")
			nodes.Fail("gamma", "boom")

			rec := lookUp(c.ctx, nodes, c.node)

			got := body(t, rec)
			if rec.Code != c.status || rec.Header().Get("Content-Type") != "application/json" || len(got) != 1 || got["error"] != c.error {
				t.Errorf("GET /nodes/%s = %d %q %v, want %d application/json {error: %s}", c.node, rec.Code,
					rec.Header().Get("Content-Type"), got, c.status, c.error)
			}
		})
	}
}

func TestRequestIdentifierIsReturnedAndLogged(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	h := api.Core(slog.New(slog.NewJSONHandler(&log, nil)), func(context.Context) error { return nil }, "R", nodestest.New())
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nodes/ghost", nil)
	req.Header.Set("X-Request-Id", "client-value")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	id := rec.Header().Get("X-Request-Id")
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
		t.Errorf("X-Request-Id = %q, want 32 lowercase hexadecimal characters", id)
	}
	var line struct {
		Msg       string `json:"msg"`
		RequestID string `json:"request_id"`
		Method    string `json:"method"`
		Path      string `json:"path"`
		Status    int    `json:"status"`
	}
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatalf("the log %q is not one JSON line: %v", log.String(), err)
	}
	if line.Msg != "http request" || line.RequestID != id || line.Method != http.MethodGet || line.Path != "/nodes/ghost" || line.Status != rec.Code {
		t.Errorf("the log line = %+v, want http request %s GET /nodes/ghost %d", line, id, rec.Code)
	}
}

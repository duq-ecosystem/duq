package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

// connect connects to known the node named text, which answers as peer.
func connect(t *testing.T, known *nodestest.Memory, text string, peer nodestest.Peer) {
	t.Helper()
	name, err := nodes.ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	known.Connect(name, peer)
}

// lookUp serves GET /nodes/<name> by the core's routes on nodes in ctx and returns the response.
func lookUp(ctx context.Context, known *nodestest.Memory, name string) *httptest.ResponseRecorder {
	h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return nil }, "R", known)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/nodes/"+name, nil))
	return rec
}

// body decodes the JSON object of the response.
func body(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("the response body is %q; want a JSON object of texts: %v", rec.Body.String(), err)
	}
	return out
}

func TestLookupOfAConnectedNode(t *testing.T) {
	t.Parallel()
	known := nodestest.New()
	connect(t, known, "alpha", nodestest.Peer{Version: "R"})

	rec := lookUp(t.Context(), known, "alpha")

	want := map[string]string{"name": "alpha", "version": "R"}
	if got := body(t, rec); rec.Code != http.StatusOK || !maps.Equal(got, want) {
		t.Errorf("GET /nodes/alpha = %d %v; want 200 %v", rec.Code, got, want)
	}
	id := rec.Header().Get("X-Request-Id")
	if asked := known.Asked("alpha"); id == "" || !slices.Equal(asked, []string{id}) {
		t.Errorf("Asked(alpha) after GET /nodes/alpha = %v; want once with the response's X-Request-Id %q", asked, id)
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
			known := nodestest.New()
			connect(t, known, "alpha", nodestest.Peer{Version: "R"})
			connect(t, known, "gamma", nodestest.Peer{Cause: "boom"})

			rec := lookUp(c.ctx, known, c.node)

			got := body(t, rec)
			want := map[string]string{"error": c.error}
			if rec.Code != c.status || rec.Header().Get("Content-Type") != "application/json" || !maps.Equal(got, want) {
				t.Errorf("GET /nodes/%s = %d %q %v; want %d application/json %v", c.node, rec.Code,
					rec.Header().Get("Content-Type"), got, c.status, want)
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
		t.Errorf("GET /nodes/ghost answered X-Request-Id %q; want 32 lowercase hexadecimal characters", id)
	}
	type logLine struct {
		Msg       string `json:"msg"`
		RequestID string `json:"request_id"`
		Method    string `json:"method"`
		Path      string `json:"path"`
		Status    int    `json:"status"`
	}
	var line logLine
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatalf("GET /nodes/ghost logged %q; want one JSON line: %v", log.String(), err)
	}
	want := logLine{Msg: "http request", RequestID: id, Method: http.MethodGet, Path: "/nodes/ghost", Status: rec.Code}
	if line != want {
		t.Errorf("GET /nodes/ghost logged %+v; want %+v", line, want)
	}
}

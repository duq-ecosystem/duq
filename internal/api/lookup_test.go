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
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

// lookUp serves GET /nodes/<name> by the core's routes on nodes in ctx and returns the response.
func lookUp(ctx context.Context, known *nodestest.Memory, text string) *httptest.ResponseRecorder {
	h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return nil }, "R", nesttest.New(), known)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/nodes/"+text, nil))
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

// Pipeline: Lookup of a connected node.
func TestLookupOfAConnectedNode(t *testing.T) {
	t.Parallel()
	known := nodestest.New()
	known.Connect(nodestest.Name(t, "alpha"), nodestest.Peer{Version: "R"})

	rec := lookUp(t.Context(), known, "alpha")

	want := map[string]string{"name": "alpha", "version": "R"}
	if got := body(t, rec); rec.Code != http.StatusOK || !maps.Equal(got, want) {
		t.Errorf("GET /nodes/alpha = %d %v; want 200 %v", rec.Code, got, want)
	}
	id := rec.Header().Get("X-Request-Id")
	if asked := known.Asked(nodestest.Name(t, "alpha")); id == "" || !slices.Equal(asked, []string{id}) {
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
		// Pipeline: Lookup with an invalid name.
		{name: "invalid_name", node: "Alpha.1", ctx: t.Context(), status: http.StatusBadRequest, error: "invalid node name"},
		// Pipeline: Lookup of an absent node.
		{name: "absent", node: "beta", ctx: t.Context(), status: http.StatusNotFound, error: "node not found"},
		// Pipeline: Lookup of a node that replies with an error.
		{name: "remote_error", node: "gamma", ctx: t.Context(), status: http.StatusBadGateway, error: "node error: boom"},
		{name: "request_ended", node: "alpha", ctx: ended, status: http.StatusInternalServerError, error: "node lookup failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			known := nodestest.New()
			known.Connect(nodestest.Name(t, "alpha"), nodestest.Peer{Version: "R"})
			known.Connect(nodestest.Name(t, "gamma"), nodestest.Peer{Cause: "boom"})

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
	h := api.Core(slog.New(slog.NewJSONHandler(&log, nil)), func(context.Context) error { return nil }, "R", nesttest.New(), nodestest.New())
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

func TestLookupNest(t *testing.T) {
	t.Parallel()
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for _, c := range []struct {
		name   string
		nest   *nesttest.Memory
		ctx    context.Context //nolint:containedctx // the context of the row's request: one has ended.
		status int
		body   map[string]string
	}{
		{
			name:   "connected",
			nest:   func() *nesttest.Memory { m := nesttest.New(); m.Connect(nesttest.Peer{Version: "R"}); return m }(),
			ctx:    t.Context(),
			status: http.StatusOK,
			body:   map[string]string{"version": "R"},
		},
		{
			name:   "absent",
			nest:   nesttest.New(),
			ctx:    t.Context(),
			status: http.StatusServiceUnavailable,
			body:   map[string]string{"error": "nest not connected"},
		},
		{
			name:   "remote_error",
			nest:   func() *nesttest.Memory { m := nesttest.New(); m.Connect(nesttest.Peer{Cause: "boom"}); return m }(),
			ctx:    t.Context(),
			status: http.StatusBadGateway,
			body:   map[string]string{"error": "nest error: boom"},
		},
		{
			name:   "request_ended",
			nest:   func() *nesttest.Memory { m := nesttest.New(); m.Connect(nesttest.Peer{Version: "R"}); return m }(),
			ctx:    ended,
			status: http.StatusInternalServerError,
			body:   map[string]string{"error": "nest lookup failed"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return nil }, "R", c.nest, nodestest.New())
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(c.ctx, http.MethodGet, "/nest", nil))
			got := body(t, rec)
			if rec.Code != c.status || !maps.Equal(got, c.body) {
				t.Errorf("GET /nest = %d %v; want %d %v", rec.Code, got, c.status, c.body)
			}
		})
	}
	h := api.Core(slog.New(slog.DiscardHandler), func(context.Context) error { return nil }, "R", nil, nodestest.New())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nest", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /nest with nil nest = %d, want 503", rec.Code)
	}
}

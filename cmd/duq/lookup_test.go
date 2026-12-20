package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

// lookUp serves GET /nodes/<name> by the core's handler on nodes and returns the response.
func lookUp(t *testing.T, nodes *nodestest.Memory, name string) *httptest.ResponseRecorder {
	t.Helper()
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	mux := http.NewServeMux()
	mux.Handle("GET /nodes/{name}", &lookupHandler{log: log, nodes: nodes})
	rec := httptest.NewRecorder()
	withRequestID(log, mux).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nodes/"+name, nil))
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
	nodes := nodestest.NewMemory()
	nodes.Hold("alpha", "R")

	rec := lookUp(t, nodes, "alpha")

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %q; want 200", rec.Code, rec.Body.String())
	}
	if got := body(t, rec); len(got) != 2 || got["name"] != "alpha" || got["version"] != "R" {
		t.Errorf("body %v, want {name: alpha, version: R}", got)
	}
	id := rec.Header().Get("X-Request-Id")
	if asked := nodes.Asked("alpha"); id == "" || !slices.Equal(asked, []string{id}) {
		t.Errorf("the node was asked with %v, want once with the response's X-Request-Id %q", asked, id)
	}
}

// assertError checks the status, the content type application/json and the body {"error": want}.
func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("status %d, want %d", rec.Code, status)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q, want application/json", ct)
	}
	if got := body(t, rec); len(got) != 1 || got["error"] != want {
		t.Errorf("body %v, want {error: %s}", got, want)
	}
}

func TestLookupWithAnInvalidName(t *testing.T) {
	t.Parallel()
	nodes := nodestest.NewMemory()

	assertError(t, lookUp(t, nodes, "Alpha.1"), http.StatusBadRequest, "invalid node name")
	if asked := nodes.Asked("Alpha.1"); len(asked) != 0 {
		t.Errorf("the node was asked with %v, want not asked", asked)
	}
}

func TestLookupOfAnAbsentNode(t *testing.T) {
	t.Parallel()
	assertError(t, lookUp(t, nodestest.NewMemory(), "beta"), http.StatusNotFound, "node not found")
}

func TestLookupOfANodeThatRepliesWithAnError(t *testing.T) {
	t.Parallel()
	nodes := nodestest.NewMemory()
	nodes.Fail("gamma", "boom")

	rec := lookUp(t, nodes, "gamma")

	if rec.Code != http.StatusBadGateway {
		t.Errorf("status %d, want 502", rec.Code)
	}
	if got := body(t, rec); len(got) != 1 || got["error"] != "node error: boom" {
		t.Errorf("body %v, want {error: node error: boom}", got)
	}
}

func TestLookupWhoseRequestEndedIsNotAnswered200(t *testing.T) {
	t.Parallel()
	nodes := nodestest.NewMemory()
	nodes.Hold("alpha", "R")
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	mux := http.NewServeMux()
	mux.Handle("GET /nodes/{name}", &lookupHandler{log: log, nodes: nodes})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	rec := httptest.NewRecorder()

	withRequestID(log, mux).ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/nodes/alpha", nil))

	assertError(t, rec, http.StatusInternalServerError, context.Canceled.Error())
}

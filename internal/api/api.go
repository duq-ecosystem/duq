// Package api is the inbound HTTP adapter of the core: the identifier of every request, the health check, the lookup
// of a node and the routes of the public address.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
)

// HealthPath is the path of the core's health check.
const HealthPath = "/health"

// healthRoute is the route of the health check, whose answer 200 is not logged.
const healthRoute = "GET " + HealthPath

// requestIDHeader is the header that carries the identifier of a request in its response.
const requestIDHeader = "X-Request-Id"

// Core returns the routes of the core's HTTP listener, each request with its identifier: the health check of the
// build revision and of the database ping pings, and the lookup of a node of nodes.
func Core(log *slog.Logger, ping func(ctx context.Context) error, revision string, nodes informer) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(healthRoute, health(log, ping, revision))
	mux.Handle("GET /nodes/{name}", lookup(nodes))
	return withRequestID(log, mux, healthRoute)
}

// withRequestID gives every request a fresh identifier, returns it in X-Request-Id, and writes the "http request"
// line before the response goes out, except for an answer 200 of the route quiet, when it is not empty.
func withRequestID(log *slog.Logger, next http.Handler, quiet string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw [16]byte
		rand.Read(raw[:])
		id := hex.EncodeToString(raw[:])
		w.Header().Set(requestIDHeader, id)
		rec := &recorder{ResponseWriter: w, log: log, request: r, id: id, quiet: quiet}
		next.ServeHTTP(rec, r)
		if !rec.wroteHeader {
			rec.WriteHeader(http.StatusOK)
		}
	})
}

// requestID returns the identifier withRequestID gave the request whose response w writes.
func requestID(w http.ResponseWriter) string {
	return w.Header().Get(requestIDHeader)
}

// recorder writes the "http request" line on the first WriteHeader or Write, except for the route quiet answered with
// 200, and logs a write that fails.
type recorder struct {
	http.ResponseWriter
	log         *slog.Logger
	request     *http.Request
	id          string
	quiet       string
	wroteHeader bool
}

func (rec *recorder) WriteHeader(status int) {
	// The mux sets the pattern of the request it routes before its handler writes.
	silent := rec.quiet != "" && rec.request.Pattern == rec.quiet && status == http.StatusOK
	if !rec.wroteHeader && !silent {
		rec.log.Info("http request", "request_id", rec.id, "method", rec.request.Method,
			"path", rec.request.URL.Path, "status", status)
	}
	rec.wroteHeader = true
	rec.ResponseWriter.WriteHeader(status)
}

func (rec *recorder) Write(b []byte) (int, error) {
	if !rec.wroteHeader {
		rec.WriteHeader(http.StatusOK)
	}
	n, err := rec.ResponseWriter.Write(b)
	if err != nil {
		rec.log.Error("http write failed", "request_id", rec.id, "error", err)
	}
	return n, err
}

// Unwrap returns the response writer the recorder wraps, for http.ResponseController.
func (rec *recorder) Unwrap() http.ResponseWriter { return rec.ResponseWriter }

// writeJSON writes body as JSON with the given status; the recorder logs a failed write.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck,errchkjson,gosec // the recorder logs a failed write; nobody else is told.
}

// health returns the handler of the health check: the build revision and whether the database answers ping, whose
// error is logged to log.
func health(log *slog.Logger, ping func(ctx context.Context) error, revision string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := healthBody{Revision: revision, Postgres: true}
		status := http.StatusOK
		if err := ping(r.Context()); err != nil {
			log.Error("database ping", "error", err)
			body.Postgres, status = false, http.StatusServiceUnavailable
		}
		writeJSON(w, status, body)
	})
}

type healthBody struct {
	Revision string `json:"version"`
	Postgres bool   `json:"postgres"`
}

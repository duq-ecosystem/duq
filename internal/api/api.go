// Package api is the inbound HTTP adapter of the core: the identifier of every request, the health check, the lookup
// of a node and the routes of the public address.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/felixge/httpsnoop"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/programs"
)

// healthRoute is the route of the health check, whose answer 200 is not logged.
const healthRoute = "GET " + programs.HealthPath

// requestIDHeader is the header that carries the identifier of a request in its response.
const requestIDHeader = "X-Request-Id"

// Core returns the routes of the core's HTTP listener, each request with its identifier: the health check of the
// build revision and of the database ping pings, and the lookup of a node of known.
func Core(log *slog.Logger, ping func(ctx context.Context) error, revision string, known nodes.Nodes) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(healthRoute, health(log, ping, revision))
	mux.Handle("GET "+programs.NodePath("{name}"), lookup(known))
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
		wrote := false
		// sent writes the "http request" line once, for the status the response goes out with.
		sent := func(status int) {
			// The mux sets the pattern of the request it routes before its handler writes.
			if !wrote && (quiet == "" || r.Pattern != quiet || status != http.StatusOK) {
				log.Info("http request", "request_id", id, "method", r.Method, "path", r.URL.Path, "status", status)
			}
			wrote = true
		}
		rec := httpsnoop.Wrap(w, httpsnoop.Hooks{
			WriteHeader: func(next httpsnoop.WriteHeaderFunc) httpsnoop.WriteHeaderFunc {
				return func(status int) { sent(status); next(status) }
			},
			Write: func(next httpsnoop.WriteFunc) httpsnoop.WriteFunc {
				return func(b []byte) (int, error) {
					sent(http.StatusOK)
					n, err := next(b)
					if err != nil {
						log.Error("http write failed", "request_id", id, "error", err)
					}
					return n, err
				}
			},
			Flush: func(next httpsnoop.FlushFunc) httpsnoop.FlushFunc {
				return func() { sent(http.StatusOK); next() }
			},
			ReadFrom: func(next httpsnoop.ReadFromFunc) httpsnoop.ReadFromFunc {
				return func(src io.Reader) (int64, error) { sent(http.StatusOK); return next(src) }
			},
		})
		next.ServeHTTP(rec, r)
		if !wrote {
			rec.WriteHeader(http.StatusOK)
		}
	})
}

// requestID returns the identifier withRequestID gave the request whose response w writes.
func requestID(w http.ResponseWriter) string {
	return w.Header().Get(requestIDHeader)
}

// writeJSON writes body as JSON with the given status; withRequestID logs a failed write.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck,errchkjson,gosec // withRequestID logs a failed write; nobody else is told.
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

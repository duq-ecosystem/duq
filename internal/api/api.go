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

type requestIDKey struct{}

// requestID returns the identifier WithRequestID stored in ctx.
func requestID(ctx context.Context) string {
	id, ok := ctx.Value(requestIDKey{}).(string)
	if !ok {
		panic("request without an identifier")
	}
	return id
}

// WithRequestID gives every request a fresh identifier, returns it in X-Request-Id, and writes the "http request"
// line before the response goes out.
func WithRequestID(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		id := hex.EncodeToString(b)
		w.Header().Set("X-Request-Id", id)
		rec := &recorder{ResponseWriter: w, log: log, request: r, id: id}
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
		if !rec.wroteHeader {
			rec.WriteHeader(http.StatusOK)
		}
	})
}

// recorder writes the "http request" line on the first WriteHeader or Write, except for a GET /health answered
// with 200.
type recorder struct {
	http.ResponseWriter
	log         *slog.Logger
	request     *http.Request
	id          string
	wroteHeader bool
}

func (rec *recorder) WriteHeader(status int) {
	healthy := rec.request.Method == http.MethodGet && rec.request.URL.Path == "/health" && status == http.StatusOK
	if !rec.wroteHeader && !healthy {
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
	return rec.ResponseWriter.Write(b)
}

// Unwrap returns the writer the recorder wraps, so that http.ResponseController reaches its other interfaces.
func (rec *recorder) Unwrap() http.ResponseWriter {
	return rec.ResponseWriter
}

// writeJSON writes body as JSON with the given status, and logs a failed write.
func writeJSON(log *slog.Logger, w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Error("http write failed", "request_id", requestID(r.Context()), "error", err)
	}
}

// Health returns the handler of the health check: the build revision and whether the database answers ping, whose
// error it logs.
func Health(log *slog.Logger, ping func(ctx context.Context) error, revision string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := health{Version: revision, Postgres: true}
		status := http.StatusOK
		if err := ping(r.Context()); err != nil {
			log.Error("database ping", "error", err)
			body.Postgres, status = false, http.StatusServiceUnavailable
		}
		writeJSON(log, w, r, status, body)
	})
}

type health struct {
	Version  string `json:"version"`
	Postgres bool   `json:"postgres"`
}

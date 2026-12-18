package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/nats-io/nats.go"
)

type requestIDKey struct{}

// requestID returns the identifier withRequestID stored in ctx.
func requestID(ctx context.Context) string {
	id, ok := ctx.Value(requestIDKey{}).(string)
	if !ok {
		panic("request without an identifier")
	}
	return id
}

// withRequestID gives every request a fresh identifier, returns it in X-Request-Id, and writes the "http request"
// line before the response goes out.
func withRequestID(log *slog.Logger, next http.Handler) http.Handler {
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

// writeJSON writes body as JSON with the given status, and logs a failed write.
func writeJSON(log *slog.Logger, w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Error("http write failed", "request_id", requestID(r.Context()), "error", err)
	}
}

type healthHandler struct {
	log *slog.Logger
	// ping checks that the database answers.
	ping func(ctx context.Context) error
	nc   *nats.Conn
	// revision is the build revision the core reports.
	revision string
}

type health struct {
	Version  string `json:"version"`
	Postgres bool   `json:"postgres"`
	NATS     bool   `json:"nats"`
}

func (h *healthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body := health{
		Version:  h.revision,
		Postgres: h.ping(r.Context()) == nil,
		NATS:     h.nc.IsConnected(),
	}
	status := http.StatusOK
	if !body.Postgres || !body.NATS {
		status = http.StatusServiceUnavailable
	}
	writeJSON(h.log, w, r, status, body)
}

// Package httpapi serves the /api/isolated/* HTTP endpoints with Bearer SHA-256 auth and request bounds.
package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/isolated"
)

const (
	// MaxBodyBytes bounds incoming isolated API payloads to 1 MiB.
	MaxBodyBytes = 1 << 20
	tokenPrefix  = "iso_"
)

// KeyStore reads the stored SHA-256 hash ("sha256:<hex>") for an isolated agent.
type KeyStore interface {
	GetIsolatedKeyHash(ctx context.Context, agent string) (string, error)
}

// Handler returns the HTTP handler for /api/isolated/healthz and /api/isolated/v1/*.
func Handler(svc *isolated.Service, keys KeyStore, log *slog.Logger) http.Handler {
	h := &handler{svc: svc, keys: keys, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/isolated/healthz", h.healthz)
	mux.HandleFunc("GET /api/isolated/v1/health", h.withAuth(h.health))
	mux.HandleFunc("POST /api/isolated/v1/turns", h.withAuth(h.turn))
	mux.HandleFunc("POST /api/isolated/v1/turns/batch", h.withAuth(h.batch))
	mux.HandleFunc("DELETE /api/isolated/v1/sessions/{id}", h.withAuth(h.deleteSession))
	mux.HandleFunc("GET /api/isolated/v1/usage", h.withAuth(h.usage))
	return mux
}

type handler struct {
	svc  *isolated.Service
	keys KeyStore
	log  *slog.Logger
}

func (h *handler) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.Healthz())
}

func (h *handler) health(w http.ResponseWriter, r *http.Request, agent string) {
	resp, err := h.svc.Health(agent)
	if err != nil {
		h.writeErr(w, r.Header.Get("X-Request-Id"), err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handler) turn(w http.ResponseWriter, r *http.Request, agent string) {
	var req isolated.TurnRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}
	rid, ok := correlateRequestID(w, r, req.RequestID)
	if !ok {
		return
	}
	resp, err := h.svc.Turn(r.Context(), agent, req)
	if err != nil {
		h.writeErr(w, rid, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handler) batch(w http.ResponseWriter, r *http.Request, agent string) {
	var req isolated.BatchRequest
	if !h.decodeJSON(w, r, &req) {
		return
	}
	rid, ok := correlateRequestID(w, r, req.RequestID)
	if !ok {
		return
	}
	resp, err := h.svc.Batch(r.Context(), agent, req)
	if err != nil {
		h.writeErr(w, rid, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handler) deleteSession(w http.ResponseWriter, r *http.Request, agent string) {
	sessionID := r.PathValue("id")
	branch := r.URL.Query().Get("branch")
	if err := h.svc.DeleteSession(r.Context(), agent, branch, sessionID); err != nil {
		h.writeErr(w, r.Header.Get("X-Request-Id"), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"protocol": isolated.ProtocolVersion, "ok": true})
}

func (h *handler) usage(w http.ResponseWriter, r *http.Request, agent string) {
	hours := 1
	if raw := r.URL.Query().Get("hours"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			writeProtoError(w, r.Header.Get("X-Request-Id"), http.StatusBadRequest, "invalid_request", "hours must be an integer")
			return
		}
		hours = parsed
	}
	rep, err := h.svc.Usage(r.Context(), agent, hours)
	if err != nil {
		h.writeErr(w, r.Header.Get("X-Request-Id"), err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *handler) withAuth(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get("X-Request-Id")
		if rid != "" {
			w.Header().Set("X-Request-Id", rid)
		}
		if hasQueryToken(r) {
			writeProtoError(w, rid, http.StatusUnauthorized, "unauthorized", "token must be passed in Authorization header")
			return
		}
		agent, token, ok := parseBearer(r.Header.Get("Authorization"))
		if !ok || !h.verifyToken(r.Context(), agent, token) {
			writeProtoError(w, rid, http.StatusUnauthorized, "unauthorized", "invalid or missing bearer token")
			return
		}
		next(w, r, agent)
	}
}

func (h *handler) verifyToken(ctx context.Context, agent, token string) bool {
	stored, err := h.keys.GetIsolatedKeyHash(ctx, agent)
	if err != nil || stored == "" {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	computed := "sha256:" + hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(stored), []byte(computed)) == 1
}

func (h *handler) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeProtoError(w, r.Header.Get("X-Request-Id"), http.StatusRequestEntityTooLarge, "too_large", "request body exceeds 1 MiB")
			return false
		}
		writeProtoError(w, r.Header.Get("X-Request-Id"), http.StatusBadRequest, "invalid_request", "failed to read request body")
		return false
	}
	if err := json.Unmarshal(body, dst); err != nil {
		writeProtoError(w, r.Header.Get("X-Request-Id"), http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return false
	}
	return true
}

func (h *handler) writeErr(w http.ResponseWriter, rid string, err error) {
	var pe *isolated.Error
	if errors.As(err, &pe) {
		writeProtoError(w, rid, pe.Status, pe.Code, pe.Message)
		return
	}
	if h.log != nil {
		h.log.Error("isolated request failed", "request_id", rid, "error", err)
	}
	writeProtoError(w, rid, http.StatusServiceUnavailable, "engine_unavailable", "internal error")
}

func correlateRequestID(w http.ResponseWriter, r *http.Request, bodyID string) (string, bool) {
	hdr := r.Header.Get("X-Request-Id")
	if hdr != "" && bodyID != "" && hdr != bodyID {
		writeProtoError(w, hdr, http.StatusBadRequest, "invalid_request", "X-Request-Id does not match request_id")
		return "", false
	}
	rid := bodyID
	if rid == "" {
		rid = hdr
	}
	if rid != "" {
		w.Header().Set("X-Request-Id", rid)
	}
	return rid, true
}

func hasQueryToken(r *http.Request) bool {
	q := r.URL.Query()
	return q.Has("key") || q.Has("token") || q.Has("api_key")
}

func parseBearer(header string) (agent, token string, ok bool) {
	token, found := strings.CutPrefix(header, "Bearer ")
	if !found {
		return "", "", false
	}
	rest, found := strings.CutPrefix(token, tokenPrefix)
	if !found {
		return "", "", false
	}
	agent, secret, found := strings.Cut(rest, "_")
	if !found || agent == "" || secret == "" {
		return "", "", false
	}
	return agent, token, true
}

func writeProtoError(w http.ResponseWriter, rid string, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"protocol":   isolated.ProtocolVersion,
		"request_id": rid,
		"error":      isolated.ErrorBody{Code: code, Message: msg},
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	raw, err := json.Marshal(body)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(raw); err != nil {
		return
	}
}

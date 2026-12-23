package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/isolated"
)

type stubKeyStore map[string]string

func (s stubKeyStore) GetIsolatedKeyHash(_ context.Context, agent string) (string, error) {
	return s[agent], nil
}

type stubStores struct {
	mu       sync.Mutex
	sessions map[string][]dialog.Message
	idem     map[string]isolated.ClaimResult
	usage    []isolated.UsageRecord
}

func newStubStores() *stubStores {
	return &stubStores{
		sessions: map[string][]dialog.Message{},
		idem:     map[string]isolated.ClaimResult{},
	}
}

func (s *stubStores) GetSession(_ context.Context, agent, branch, id string) ([]dialog.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions[agent+"|"+branch+"|"+id], nil
}

func (s *stubStores) SaveSession(_ context.Context, agent, branch, id string, msgs []dialog.Message, _ int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[agent+"|"+branch+"|"+id] = msgs
	return nil
}

func (s *stubStores) DeleteSession(_ context.Context, agent, branch, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, agent+"|"+branch+"|"+id)
	return nil
}

func (s *stubStores) Claim(_ context.Context, agent, id string, _ time.Time) (isolated.ClaimResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := agent + "|" + id
	if cur, ok := s.idem[k]; ok {
		return cur, nil
	}
	s.idem[k] = isolated.ClaimResult{State: isolated.IdempotencyInFlight}
	return isolated.ClaimResult{State: isolated.IdempotencyClaimed}, nil
}

func (s *stubStores) Complete(_ context.Context, agent, id string, raw json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.idem[agent+"|"+id] = isolated.ClaimResult{State: isolated.IdempotencyDone, Response: raw}
	return nil
}

func (s *stubStores) Release(_ context.Context, agent, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.idem, agent+"|"+id)
	return nil
}

func (s *stubStores) RecordUsage(_ context.Context, rec isolated.UsageRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usage = append(s.usage, rec)
	return nil
}

func (s *stubStores) QueryUsage(_ context.Context, _ string, _ time.Time) (isolated.UsageReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return isolated.UsageReport{Turns: int64(len(s.usage))}, nil
}

type stubEngine struct{}

func (stubEngine) Step(_ context.Context, _ engine.Request) (engine.Reply, error) {
	return engine.Reply{
		Message: dialog.TextMessage(dialog.Assistant, "ok"),
		Usage:   dialog.Usage{InputTokens: 3, OutputTokens: 1},
	}, nil
}

func (stubEngine) Close() error { return nil }

func newTestHandler(t *testing.T) (http.Handler, string) {
	t.Helper()
	token := "iso_demo_secret123"
	sum := sha256.Sum256([]byte(token))
	keys := stubKeyStore{"demo": "sha256:" + hex.EncodeToString(sum[:])}
	stores := newStubStores()
	svc, err := isolated.New(isolated.Dependencies{
		Configs:     map[string]isolated.AgentConfig{"demo": {Name: "demo", Model: "m1"}},
		Engines:     map[string]map[string]engine.Engine{"demo": {"": stubEngine{}}},
		Sessions:    stores,
		Idempotency: stores,
		Usage:       stores,
	})
	if err != nil {
		t.Fatalf("isolated.New() error = %v", err)
	}
	return Handler(svc, keys, nil), token
}

func TestHandlerRoutesAndAuth(t *testing.T) {
	t.Parallel()
	h, token := newTestHandler(t)

	// Unauthenticated healthz succeeds.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/isolated/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}

	// Missing auth and query token return 401.
	for _, target := range []string{"/api/isolated/v1/health", "/api/isolated/v1/health?key=" + token} {
		r := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		if strings.Contains(target, "?") {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(r, req)
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("%s status = %d, want 401", target, r.Code)
		}
	}

	// Authenticated turn succeeds and echoes X-Request-Id.
	body := `{"request_id":"r1","deadline_ms":1000,"system":"s","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/isolated/v1/turns", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Request-Id", "r1")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Request-Id") != "r1" {
		t.Fatalf("turn status=%d hdr=%q body=%s", rec.Code, rec.Header().Get("X-Request-Id"), rec.Body.String())
	}

	// Mismatched X-Request-Id returns 400.
	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/isolated/v1/turns", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Request-Id", "other")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("mismatch status = %d, want 400", rec.Code)
	}

	// Oversized body returns 413.
	big := bytes.Repeat([]byte("a"), MaxBodyBytes+10)
	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/isolated/v1/turns", bytes.NewReader(big))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize status = %d, want 413", rec.Code)
	}

	// Delete session and query usage succeed.
	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodDelete, "/api/isolated/v1/sessions/s1"},
		{http.MethodGet, "/api/isolated/v1/usage?hours=1"},
	} {
		req = httptest.NewRequestWithContext(context.Background(), tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d", tc.method, tc.path, rec.Code)
		}
	}

	// Authenticated health, batch, invalid JSON, bad usage hours, and malformed auth.
	req = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/isolated/v1/health", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}

	batchBody := `{"request_id":"b1","turns":[{"request_id":"bt1","deadline_ms":1000,"system":"s","messages":[{"role":"user","content":"hi"}]}]}`
	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/isolated/v1/turns/batch", strings.NewReader(batchBody))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("batch status = %d body=%s", rec.Code, rec.Body.String())
	}

	for _, tc := range []struct {
		method, path, body, auth string
		want                     int
	}{
		{http.MethodPost, "/api/isolated/v1/turns", "{not-json", "Bearer " + token, http.StatusBadRequest},
		{http.MethodPost, "/api/isolated/v1/turns/batch", `{"request_id":"b2","turns":[]}`, "Bearer " + token, http.StatusBadRequest},
		{http.MethodGet, "/api/isolated/v1/usage?hours=abc", "", "Bearer " + token, http.StatusBadRequest},
		{http.MethodGet, "/api/isolated/v1/usage?hours=999", "", "Bearer " + token, http.StatusBadRequest},
		{http.MethodDelete, "/api/isolated/v1/sessions/s1", "", "Bearer iso_unknown_xyz", http.StatusUnauthorized},
		{http.MethodGet, "/api/isolated/v1/health", "", "Basic xyz", http.StatusUnauthorized},
	} {
		req = httptest.NewRequestWithContext(context.Background(), tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", tc.auth)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s %s got %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

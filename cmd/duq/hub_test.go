package main

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors/hub"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

type hubRoundTrip func(*http.Request) (*http.Response, error)

func (f hubRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReportToHubRegistersThenHeartbeats(t *testing.T) {
	t.Parallel()
	var regCalls, hbCalls int
	var gotAuth string
	client := hub.NewClient(hubRoundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case hub.PeersRegisterPath:
			regCalls++
			return &http.Response{
				StatusCode: http.StatusCreated,
				Status:     "201 Created",
				Body:       io.NopCloser(strings.NewReader(`{"peer_id":"peer_1","key":"duq_peer_key"}`)),
			}, nil
		case hub.PeersHeartbeatPath:
			hbCalls++
			gotAuth = r.Header.Get("Authorization")
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			}, nil
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		}
	}), "https://duq.example", 1<<20)

	store := secretstest.New()
	log := slog.New(slog.DiscardHandler)
	metrics := hub.PeerMetrics{Version: "0.5.0", OS: "linux", Arch: "amd64", Engine: "antigravity"}

	reportToHub(t.Context(), log, client, store, metrics)
	if regCalls != 1 || hbCalls != 0 {
		t.Fatalf("after first report: reg=%d hb=%d, want 1/0", regCalls, hbCalls)
	}
	saved, err := store.Get(t.Context(), secrets.Hub())
	if err != nil || saved != "duq_peer_key" {
		t.Fatalf("store.Get(hub) = (%q, %v), want duq_peer_key", saved, err)
	}

	reportToHub(t.Context(), log, client, store, metrics)
	if regCalls != 1 || hbCalls != 1 || gotAuth != "Bearer duq_peer_key" {
		t.Fatalf("after second report: reg=%d hb=%d auth=%q", regCalls, hbCalls, gotAuth)
	}
}

func TestReportToHubHandlesErrorsGracefully(t *testing.T) {
	t.Parallel()
	failing := hub.NewClient(hubRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Status: "503 Service Unavailable", Body: http.NoBody}, nil
	}), "https://duq.example", 1<<20)
	log := slog.New(slog.DiscardHandler)
	store := secretstest.New()

	reportToHub(t.Context(), log, failing, store, hub.PeerMetrics{})
	if err := store.Put(t.Context(), secrets.Hub(), "duq_existing"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	reportToHub(t.Context(), log, failing, store, hub.PeerMetrics{})
	reportToHub(t.Context(), log, nil, nil, hub.PeerMetrics{})
}

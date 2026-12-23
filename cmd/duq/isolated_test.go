package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func tempFileWith(t *testing.T, content string) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "io-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	if content != "" {
		if _, err := f.WriteString(content); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestIsolatedCLIAndHandlerBuild(t *testing.T) {
	t.Parallel()
	mem := secretstest.New()
	inProv := tempFileWith(t, "prov-key-123\n")
	outKey := tempFileWith(t, "")
	errFile := tempFileWith(t, "")

	p := program{
		revision: "test",
		environ: []string{
			"DUQ_POSTGRES_DSN=postgres://x",
			"DUQ_STORE_KEY=" + strings.Repeat("0", 64),
			"DUQ_ENGINE_TIMEOUT=30",
			"DUQ_ENGINE_URL=https://api.example.com",
		},
		in:  inProv,
		out: outKey,
		err: errFile,
		open: outside{
			database: func(_ context.Context, _, _ string) (database, error) {
				return database{
					secrets: mem,
					ping:    func(context.Context) error { return nil },
					migrate: func(context.Context) error { return nil },
					close:   func() {},
				}, nil
			},
		},
	}

	if err := p.isolatedCommand(context.Background(), []string{"provider", "--name", "alt"}); err != nil {
		t.Fatalf("isolated provider error = %v", err)
	}
	gotProv, err := mem.Get(context.Background(), secrets.IsolatedProvider("alt"))
	if err != nil || gotProv != "prov-key-123" {
		t.Fatalf("IsolatedProvider() = %q, err=%v", gotProv, err)
	}

	if err := p.isolatedCommand(context.Background(), []string{"key", "--agent", "demo"}); err != nil {
		t.Fatalf("isolated key error = %v", err)
	}
	rawToken, err := os.ReadFile(outKey.Name())
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(rawToken))
	if !strings.HasPrefix(token, "iso_demo_") {
		t.Fatalf("generated token = %q", token)
	}
	sum := sha256.Sum256([]byte(token))
	wantHash := "sha256:" + hex.EncodeToString(sum[:])
	gotHash, err := mem.Get(context.Background(), secrets.IsolatedKey("demo"))
	if err != nil || gotHash != wantHash {
		t.Fatalf("stored hash = %q, want %q, err=%v", gotHash, wantHash, err)
	}

	cfg := setup{
		config: config{
			IsolatedAgents: `{"demo":{"model":"m1","tools":["do"],"branches":{"alt":{"model":"m2","url":"https://alt.example.com","provider":"alt"}}}}`,
		},
	}
	h, built, err := p.buildIsolatedHandler(cfg, database{secrets: mem}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("buildIsolatedHandler() error = %v", err)
	}
	defer func() {
		for _, eng := range built {
			if err := eng.Close(); err != nil {
				t.Error(err)
			}
		}
	}()
	if h == nil || len(built) != 2 {
		t.Fatalf("handler=%v built=%d", h, len(built))
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/isolated/v1/health", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, body=%s", rec.Code, rec.Body.String())
	}

	// Error paths for CLI and handler builder.
	for _, args := range [][]string{nil, {"unknown"}, {"key", "--agent", "bad_name"}, {"provider", "--name", ""}} {
		if err := p.isolatedCommand(context.Background(), args); err == nil {
			t.Fatalf("expected error for args %v", args)
		}
	}
	for _, rawCfg := range []string{"{bad", `{"demo":{}}`, `{"demo":{"model":"m1","branches":{"b":{}}}}`} {
		if _, _, err := p.buildIsolatedHandler(setup{config: config{IsolatedAgents: rawCfg}}, database{secrets: mem}, slog.New(slog.DiscardHandler)); err == nil {
			t.Fatalf("expected error for IsolatedAgents=%s", rawCfg)
		}
	}
	if hEmpty, _, err := p.buildIsolatedHandler(setup{}, database{secrets: mem}, slog.New(slog.DiscardHandler)); err != nil || hEmpty != nil {
		t.Fatalf("empty IsolatedAgents got h=%v err=%v", hEmpty, err)
	}
}

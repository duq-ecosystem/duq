package integration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/isolated"
	isolatedpg "github.com/duq-ecosystem/duq/internal/isolated/postgres"
)

func TestIsolatedPostgresStore(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	store := isolatedpg.New(pool)
	ctx := context.Background()

	// Sessions are isolated by (agent, branch, session_id).
	msgs := []dialog.Message{dialog.TextMessage(dialog.User, "hello")}
	if err := store.SaveSession(ctx, "demo", "", "s1", msgs, 12); err != nil {
		t.Fatalf("SaveSession() error = %v", err)
	}
	got, err := store.GetSession(ctx, "demo", "", "s1")
	if err != nil || len(got) != 1 || got[0].Text() != "hello" {
		t.Fatalf("GetSession() = %+v, err=%v", got, err)
	}
	alt, err := store.GetSession(ctx, "demo", "alt", "s1")
	if err != nil || len(alt) != 0 {
		t.Fatalf("alt GetSession() = %+v, err=%v", alt, err)
	}
	if err := store.DeleteSession(ctx, "demo", "", "s1"); err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}

	// Idempotency claim -> done -> replay; release allows fresh claim.
	exp := time.Now().Add(5 * time.Minute)
	c1, err := store.Claim(ctx, "demo", "req-pg-1", exp)
	if err != nil || c1.State != isolated.IdempotencyClaimed {
		t.Fatalf("Claim 1 = %+v, err=%v", c1, err)
	}
	c2, err := store.Claim(ctx, "demo", "req-pg-1", exp)
	if err != nil || c2.State != isolated.IdempotencyInFlight {
		t.Fatalf("Claim 2 = %+v, err=%v", c2, err)
	}
	if err := store.Complete(ctx, "demo", "req-pg-1", json.RawMessage(`{"text":"ok"}`)); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	c3, err := store.Claim(ctx, "demo", "req-pg-1", exp)
	if err != nil || c3.State != isolated.IdempotencyDone {
		t.Fatalf("Claim 3 = %+v, err=%v", c3, err)
	}
	var gotResp map[string]string
	if err := json.Unmarshal(c3.Response, &gotResp); err != nil || gotResp["text"] != "ok" {
		t.Fatalf("Claim 3 = %+v, unmarshal=%v err=%v", c3, gotResp, err)
	}

	if _, err := store.Claim(ctx, "demo", "req-pg-2", exp); err != nil {
		t.Fatalf("Claim release setup = %v", err)
	}
	if err := store.Release(ctx, "demo", "req-pg-2"); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	c4, err := store.Claim(ctx, "demo", "req-pg-2", exp)
	if err != nil || c4.State != isolated.IdempotencyClaimed {
		t.Fatalf("Claim after Release = %+v, err=%v", c4, err)
	}

	// Usage aggregation.
	if err := store.RecordUsage(ctx, isolated.UsageRecord{
		Agent: "demo", Model: "m1", InputTokens: 10, OutputTokens: 5, LatencyMS: 100,
	}); err != nil {
		t.Fatalf("RecordUsage() error = %v", err)
	}
	rep, err := store.QueryUsage(ctx, "demo", time.Now().Add(-time.Hour))
	if err != nil || rep.Turns != 1 || rep.InputTokens != 10 {
		t.Fatalf("QueryUsage() = %+v, err=%v", rep, err)
	}
}

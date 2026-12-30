package integration

import (
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/nodes"
	nodespg "github.com/duq-ecosystem/duq/internal/nodes/postgres"
)

// Pipeline: Paired node user title is stored and preserved across reconnects
func TestNodesPostgresStore(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := nodespg.New(migratedPool(t))

	name, err := nodes.ParseName("kitchen")
	if err != nil {
		t.Fatalf("ParseName() error = %v", err)
	}
	if err := store.SetMeta(ctx, name, "", "Умная колонка в ванной", nil); err != nil {
		t.Fatalf("SetMeta() error = %v", err)
	}
	seen1 := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	rec := nodes.Record{
		Name:       name,
		AudioIn:    true,
		AudioOut:   true,
		WakeWord:   true,
		Version:    "0.1.0",
		LastSeenAt: seen1,
	}
	if err := store.Upsert(ctx, rec); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}

	seen2 := seen1.Add(5 * time.Minute)
	if err := store.Touch(ctx, name, seen2); err != nil {
		t.Fatalf("Touch() error = %v", err)
	}

	// Upsert with empty or stale Title preserves existing non-empty Title, while updating capabilities.
	rec.WakeWord = false
	rec.AudioOut = false
	rec.Title = "Другое"
	rec.LastSeenAt = seen2
	if err := store.Upsert(ctx, rec); err != nil {
		t.Fatalf("Upsert(update) error = %v", err)
	}

	list, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("len(List()) = %d, want 1", len(list))
	}
	if list[0].ID == "" {
		t.Fatalf("List()[0].ID = %q, want generated UUID", list[0].ID)
	}
	if list[0].Name != name || list[0].Title != "Умная колонка в ванной" || !list[0].AudioIn || list[0].AudioOut || list[0].WakeWord || list[0].Version != "0.1.0" {
		t.Fatalf("List()[0] = %+v, unexpected fields", list[0])
	}
	origID := list[0].ID

	// SetMeta updates Title and Description explicitly while preserving ID.
	desc := "На столе в кухне"
	if err := store.SetMeta(ctx, name, "", "Кухня", &desc); err != nil {
		t.Fatalf("SetMeta(Кухня) error = %v", err)
	}
	list, err = store.List(ctx)
	if err != nil {
		t.Fatalf("List(after title) error = %v", err)
	}
	if len(list) != 1 || list[0].Title != "Кухня" || list[0].Description != desc || list[0].ID != origID {
		t.Fatalf("List(after title) = %+v, want Title %q Desc %q ID %q", list, "Кухня", desc, origID)
	}

	// PutInvite, GetInvite (valid + expired), ClaimInvite (single-use).
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	invID, err := nodes.NewID()
	if err != nil {
		t.Fatalf("NewID() error = %v", err)
	}
	inv := nodes.Invite{
		TokenHash:   "hash-invite-1",
		ID:          invID,
		Name:        name,
		Title:       "Кухня",
		Description: desc,
		ExpiresAt:   now.Add(15 * time.Minute),
	}
	if err := store.PutInvite(ctx, inv); err != nil {
		t.Fatalf("PutInvite() error = %v", err)
	}
	if got, ok, err := store.GetInvite(ctx, "hash-invite-1", now.Add(20*time.Minute)); err != nil || ok {
		t.Fatalf("GetInvite(expired) = (%+v, %v, %v), want false", got, ok, err)
	}
	if got, ok, err := store.GetInvite(ctx, "hash-invite-1", now); err != nil || !ok || got.Name != name || got.ID != invID || got.Description != desc {
		t.Fatalf("GetInvite(valid) = (%+v, %v, %v), want ok", got, ok, err)
	}
	if got, ok, err := store.ClaimInvite(ctx, "hash-invite-1", now); err != nil || !ok || got.Title != "Кухня" || got.ID != invID || got.Description != desc {
		t.Fatalf("ClaimInvite(1st) = (%+v, %v, %v), want ok", got, ok, err)
	}
	if _, ok, err := store.ClaimInvite(ctx, "hash-invite-1", now); err != nil || ok {
		t.Fatalf("ClaimInvite(2nd) = (%v, %v), want false", ok, err)
	}

	// Delete removes the node row.
	if err := store.Delete(ctx, name); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	list, err = store.List(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("List(after Delete) = (%+v, %v), want empty", list, err)
	}
}

// Pipeline: Postgres transfer store persists updates and lists running transfers
func TestPipelinePostgresTransferStorePersistsUpdatesAndListsRunningTransfers(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := nodespg.New(migratedPool(t))

	src, err := nodes.ParseName("laptop")
	if err != nil {
		t.Fatal(err)
	}
	dst, err := nodes.ParseName("pc")
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 26, 7, 0, 0, 0, time.UTC)
	r1 := nodes.TransferRecord{
		ID: "tr-0001", SourceNode: src, SourcePath: "/sims/game", DestNode: dst, DestPath: `D:\Sims`,
		Overwrite: false, Recursive: true, State: "running", CreatedAt: t0, UpdatedAt: t0,
	}
	r2 := nodes.TransferRecord{
		ID: "tr-0002", SourceNode: src, SourcePath: "/sims/mods", DestNode: dst, DestPath: `C:\Mods`,
		Overwrite: true, Recursive: true, State: "waiting", CreatedAt: t0.Add(time.Minute), UpdatedAt: t0.Add(time.Minute),
	}
	rDone := nodes.TransferRecord{
		ID: "tr-0003", SourceNode: src, SourcePath: "/done.bin", DestNode: dst, DestPath: `C:\done.bin`,
		State: "completed", CreatedAt: t0.Add(-time.Minute), UpdatedAt: t0,
	}
	for _, r := range []nodes.TransferRecord{r2, r1, rDone} {
		if err := store.SaveTransfer(ctx, r); err != nil {
			t.Fatalf("SaveTransfer(%s) = %v", r.ID, err)
		}
	}
	// Upsert updates existing row.
	r1.Overwrite = true
	if err := store.SaveTransfer(ctx, r1); err != nil {
		t.Fatalf("SaveTransfer(upsert) = %v", err)
	}
	running, err := store.ListRunningTransfers(ctx)
	if err != nil {
		t.Fatalf("ListRunningTransfers() = %v", err)
	}
	if len(running) != 2 || running[0].ID != "tr-0001" || !running[0].Overwrite || !running[0].Recursive || running[1].ID != "tr-0002" || running[1].State != "waiting" {
		t.Fatalf("ListRunningTransfers() = %+v", running)
	}
	if err := store.UpdateTransferState(ctx, "tr-0001", "canceled", t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("UpdateTransferState() = %v", err)
	}
	running, err = store.ListRunningTransfers(ctx)
	if err != nil || len(running) != 1 || running[0].ID != "tr-0002" {
		t.Fatalf("ListRunningTransfers(after cancel) = (%+v, %v)", running, err)
	}
}

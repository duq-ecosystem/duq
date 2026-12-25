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
	if err := store.SetTitle(ctx, name, "Умная колонка в ванной"); err != nil {
		t.Fatalf("SetTitle() error = %v", err)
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

	// Upsert with empty Title preserves existing Title, while updating capabilities.
	rec.WakeWord = false
	rec.AudioOut = false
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
	if list[0].Name != name || list[0].Title != "Умная колонка в ванной" || !list[0].AudioIn || list[0].AudioOut || list[0].WakeWord || list[0].Version != "0.1.0" {
		t.Fatalf("List()[0] = %+v, unexpected fields", list[0])
	}

	// Upsert with non-empty Title updates it.
	rec.Title = "Кухня"
	if err := store.Upsert(ctx, rec); err != nil {
		t.Fatalf("Upsert(title) error = %v", err)
	}
	list, err = store.List(ctx)
	if err != nil {
		t.Fatalf("List(after title) error = %v", err)
	}
	if len(list) != 1 || list[0].Title != "Кухня" {
		t.Fatalf("List(after title) = %+v, want Title %q", list, "Кухня")
	}
}

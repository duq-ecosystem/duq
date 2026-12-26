package triggerstest

import (
	"errors"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/triggers"
)

// Contract verifies the triggers.Store behavioral contract against any adapter implementation.
func Contract(t *testing.T, newStore func(*testing.T) triggers.Store) {
	t.Helper()

	t.Run("create_list_update_delete", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()
		base := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
		next1 := base.Add(5 * time.Minute)

		t1, err := store.Create(ctx, triggers.Trigger{
			Name:      "one",
			Prompt:    "p1",
			Kind:      triggers.KindAt,
			Schedule:  next1.Format(time.RFC3339),
			Once:      true,
			Enabled:   true,
			NextRunAt: &next1,
			CreatedAt: base,
		})
		if err != nil || t1.ID == "" {
			t.Fatalf("Create(1) = (%+v, %v)", t1, err)
		}

		t2, err := store.Create(ctx, triggers.Trigger{
			Name:          "two",
			Prompt:        "p2",
			Kind:          triggers.KindEvent,
			Connector:     "duq-hub",
			URI:           "board://*",
			Match:         "urgent",
			WindowSeconds: 15,
			Once:          false,
			Enabled:       true,
			CreatedAt:     base.Add(time.Second),
		})
		if err != nil || t2.ID == "" {
			t.Fatalf("Create(2) = (%+v, %v)", t2, err)
		}

		list, err := store.List(ctx)
		if err != nil || len(list) != 2 || list[0].ID != t1.ID || list[1].ID != t2.ID {
			t.Fatalf("List() = (%+v, %v); want [t1, t2]", list, err)
		}

		// Update missing ID returns ErrNotFound.
		_, err = store.Update(ctx, "missing-id", func(cur triggers.Trigger) (triggers.Trigger, error) {
			return cur, nil
		})
		if !errors.Is(err, triggers.ErrNotFound) {
			t.Fatalf("Update(missing) = %v, want ErrNotFound", err)
		}

		// Update callback error rolls back without mutating stored row.
		boom := errors.New("validation failed")
		_, err = store.Update(ctx, t2.ID, func(cur triggers.Trigger) (triggers.Trigger, error) {
			cur.Name = "mutated"
			return cur, boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("Update(rollback) = %v, want %v", err, boom)
		}
		listAfterRollback, err := store.List(ctx)
		if err != nil || listAfterRollback[1].Name != "two" {
			t.Fatalf("after rollback got %+v, %v; want name=two", listAfterRollback, err)
		}

		// Valid update persists modified fields.
		updated, err := store.Update(ctx, t2.ID, func(cur triggers.Trigger) (triggers.Trigger, error) {
			cur.Name = "two-updated"
			cur.Prompt = "p2-updated"
			cur.Enabled = false
			return cur, nil
		})
		if err != nil || updated.Name != "two-updated" || updated.Prompt != "p2-updated" || updated.Enabled {
			t.Fatalf("Update(valid) = (%+v, %v)", updated, err)
		}

		// Delete existing and missing.
		if ok, err := store.Delete(ctx, "missing-id"); err != nil || ok {
			t.Fatalf("Delete(missing) = (%v, %v), want (false, nil)", ok, err)
		}
		if ok, err := store.Delete(ctx, t1.ID); err != nil || !ok {
			t.Fatalf("Delete(t1) = (%v, %v), want (true, nil)", ok, err)
		}
		if ok, err := store.Delete(ctx, t1.ID); err != nil || ok {
			t.Fatalf("Delete(t1 again) = (%v, %v), want (false, nil)", ok, err)
		}
		remaining, err := store.List(ctx)
		if err != nil || len(remaining) != 1 || remaining[0].ID != t2.ID {
			t.Fatalf("List after delete = (%+v, %v)", remaining, err)
		}
	})

	t.Run("claim_due_oneshot_recurring_and_future", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()
		t0 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

		dueOneShot := t0.Add(-2 * time.Minute)
		oneShot, err := store.Create(ctx, triggers.Trigger{
			Name: "oneshot", Prompt: "once", Kind: triggers.KindAt,
			Schedule: dueOneShot.Format(time.RFC3339), Once: true, Enabled: true, NextRunAt: &dueOneShot, CreatedAt: t0,
		})
		if err != nil {
			t.Fatal(err)
		}

		dueEvery := t0.Add(-25 * time.Minute)
		recurring, err := store.Create(ctx, triggers.Trigger{
			Name: "every10m", Prompt: "tick", Kind: triggers.KindEvery,
			Schedule: "10m", Enabled: true, NextRunAt: &dueEvery, CreatedAt: t0.Add(time.Second),
		})
		if err != nil {
			t.Fatal(err)
		}

		futureAt := t0.Add(30 * time.Minute)
		future, err := store.Create(ctx, triggers.Trigger{
			Name: "future", Prompt: "later", Kind: triggers.KindAt,
			Schedule: futureAt.Format(time.RFC3339), Once: true, Enabled: true, NextRunAt: &futureAt, CreatedAt: t0.Add(2 * time.Second),
		})
		if err != nil {
			t.Fatal(err)
		}

		disabledDue := t0.Add(-5 * time.Minute)
		_, err = store.Create(ctx, triggers.Trigger{
			Name: "disabled", Prompt: "off", Kind: triggers.KindAt,
			Schedule: disabledDue.Format(time.RFC3339), Once: true, Enabled: false, NextRunAt: &disabledDue, CreatedAt: t0.Add(3 * time.Second),
		})
		if err != nil {
			t.Fatal(err)
		}

		claimed, err := store.ClaimDue(ctx, t0, triggers.Advance)
		if err != nil {
			t.Fatalf("ClaimDue: %v", err)
		}
		if len(claimed) != 2 {
			t.Fatalf("len(claimed) = %d, want 2 (%+v)", len(claimed), claimed)
		}
		// Ordered by next_run_at: dueEvery (-25m) before dueOneShot (-2m).
		if claimed[0].Trigger.ID != recurring.ID || !claimed[0].DueAt.Equal(dueEvery) {
			t.Fatalf("claimed[0] = %+v, want recurring due at %v", claimed[0], dueEvery)
		}
		wantNextEvery := t0.Add(5 * time.Minute)
		if !claimed[0].Trigger.Enabled || claimed[0].Trigger.NextRunAt == nil || !claimed[0].Trigger.NextRunAt.Equal(wantNextEvery) {
			t.Fatalf("claimed[0] advanced = %+v, want NextRunAt=%v", claimed[0].Trigger, wantNextEvery)
		}
		if claimed[1].Trigger.ID != oneShot.ID || !claimed[1].DueAt.Equal(dueOneShot) || claimed[1].Trigger.Enabled || claimed[1].Trigger.NextRunAt != nil {
			t.Fatalf("claimed[1] = %+v, want disabled one-shot", claimed[1])
		}

		// Calling ClaimDue again at t0 claims nothing.
		again, err := store.ClaimDue(ctx, t0, triggers.Advance)
		if err != nil || len(again) != 0 {
			t.Fatalf("ClaimDue(again) = (%+v, %v), want empty", again, err)
		}

		// Verify future trigger remained untouched.
		all, err := store.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		foundFuture := false
		for _, item := range all {
			if item.ID == future.ID {
				foundFuture = item.Enabled && item.NextRunAt != nil && item.NextRunAt.Equal(futureAt)
			}
		}
		if !foundFuture {
			t.Fatalf("future trigger mutated: %+v", all)
		}
	})
}

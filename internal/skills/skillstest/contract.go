package skillstest

import (
	"errors"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/skills"
)

// Contract verifies the skills.Store behavioral contract against any adapter implementation.
func Contract(t *testing.T, makeStore func(*testing.T) skills.Store) {
	t.Helper()

	t.Run("empty_list_and_missing_ops", func(t *testing.T) {
		t.Parallel()
		store := makeStore(t)
		ctx := t.Context()

		list, err := store.List(ctx)
		if err != nil || len(list) != 0 {
			t.Fatalf("List(empty) = (%+v, %v), want ([], nil)", list, err)
		}
		if _, err := store.Get(ctx, "missing"); !errors.Is(err, skills.ErrNotFound) {
			t.Fatalf("Get(missing) = %v, want ErrNotFound", err)
		}
		if _, err := store.Get(ctx, "   "); !errors.Is(err, skills.ErrNotFound) {
			t.Fatalf("Get(blank) = %v, want ErrNotFound", err)
		}
		if ok, err := store.Delete(ctx, "missing"); err != nil || ok {
			t.Fatalf("Delete(missing) = (%v, %v), want (false, nil)", ok, err)
		}
		if ok, err := store.Delete(ctx, "   "); err != nil || ok {
			t.Fatalf("Delete(blank) = (%v, %v), want (false, nil)", ok, err)
		}
	})

	t.Run("invalid_save_rejected_without_persisting", func(t *testing.T) {
		t.Parallel()
		store := makeStore(t)
		ctx := t.Context()

		bad := []skills.Skill{
			{Name: "Bad_Name", Description: "desc", Content: "body"},
			{Name: "good-name", Description: "", Content: "body"},
			{Name: "good-name", Description: "desc", Content: "body", References: map[string]string{"../x.md": "1"}},
			{Name: "good-name", Description: "desc", Content: "body", References: map[string]string{"scripts/run.sh": "echo"}},
		}
		for i, tc := range bad {
			if _, err := store.Save(ctx, tc); !errors.Is(err, skills.ErrInvalid) {
				t.Fatalf("case %d: Save(%+v) = %v, want ErrInvalid", i, tc, err)
			}
		}
		list, err := store.List(ctx)
		if err != nil || len(list) != 0 {
			t.Fatalf("List after invalid saves = (%+v, %v), want empty", list, err)
		}
		if _, err := store.Get(ctx, "good-name"); !errors.Is(err, skills.ErrNotFound) {
			t.Fatalf("Get(good-name) = %v, want ErrNotFound", err)
		}
	})

	t.Run("create_get_sorted_list_upsert_delete", func(t *testing.T) {
		t.Parallel()
		store := makeStore(t)
		ctx := t.Context()

		createdZeta, err := store.Save(ctx, skills.Skill{
			Name:        "zeta",
			Description: "Zeta\n  skill",
			Content:     "# Zeta\nRun step 1.",
			References: map[string]string{
				"b.md":            "beta",
				"references/a.md": "alpha",
			},
		})
		if err != nil {
			t.Fatalf("Save(zeta) = %v", err)
		}
		if createdZeta.Name != "zeta" || createdZeta.Description != "Zeta skill" ||
			createdZeta.CreatedAt.IsZero() || createdZeta.UpdatedAt.IsZero() {
			t.Fatalf("Save(zeta) = %+v", createdZeta)
		}
		wantZetaRefs := []string{"references/a.md", "references/b.md"}
		if !slices.Equal(createdZeta.Summary().References, wantZetaRefs) {
			t.Fatalf("zeta refs = %v, want %v", createdZeta.Summary().References, wantZetaRefs)
		}

		gotZeta, err := store.Get(ctx, " zeta ")
		if err != nil {
			t.Fatalf("Get(zeta) = %v", err)
		}
		if gotZeta.Content != createdZeta.Content || gotZeta.References["references/a.md"] != "alpha" || gotZeta.References["references/b.md"] != "beta" {
			t.Fatalf("Get(zeta) = %+v, want %+v", gotZeta, createdZeta)
		}

		if _, err := store.Save(ctx, skills.Skill{
			Content: "---\nname: alpha\ndescription: Alpha skill\n---\n# Alpha\nStep 1.",
		}); err != nil {
			t.Fatalf("Save(alpha) = %v", err)
		}

		list, err := store.List(ctx)
		if err != nil || len(list) != 2 {
			t.Fatalf("List() = (%+v, %v), want 2 items", list, err)
		}
		if list[0].Name != "alpha" || list[0].References != nil ||
			list[1].Name != "zeta" || !slices.Equal(list[1].References, wantZetaRefs) {
			t.Fatalf("List() = %+v, want sorted [alpha, zeta]", list)
		}

		// Upsert preserves CreatedAt and replaces references.
		updatedZeta, err := store.Save(ctx, skills.Skill{
			Name:        "zeta",
			Description: "Zeta v2",
			Content:     "# Zeta v2\nRun step 2.",
			References:  map[string]string{"c.md": "gamma"},
		})
		if err != nil {
			t.Fatalf("Save(upsert zeta) = %v", err)
		}
		if !updatedZeta.CreatedAt.Equal(createdZeta.CreatedAt) {
			t.Errorf("upsert CreatedAt = %v, want preserved %v", updatedZeta.CreatedAt, createdZeta.CreatedAt)
		}
		if updatedZeta.UpdatedAt.Before(createdZeta.UpdatedAt) {
			t.Errorf("upsert UpdatedAt = %v < previous %v", updatedZeta.UpdatedAt, createdZeta.UpdatedAt)
		}
		if !slices.Equal(updatedZeta.Summary().References, []string{"references/c.md"}) {
			t.Errorf("upsert refs = %v, want [references/c.md]", updatedZeta.Summary().References)
		}
		gotUpdated, err := store.Get(ctx, "zeta")
		if err != nil || gotUpdated.Description != "Zeta v2" || len(gotUpdated.References) != 1 || gotUpdated.References["references/c.md"] != "gamma" {
			t.Fatalf("Get(updated zeta) = (%+v, %v)", gotUpdated, err)
		}

		// Delete true then false, followed by ErrNotFound on Get.
		if ok, err := store.Delete(ctx, "zeta"); err != nil || !ok {
			t.Fatalf("Delete(zeta) = (%v, %v), want (true, nil)", ok, err)
		}
		if ok, err := store.Delete(ctx, "zeta"); err != nil || ok {
			t.Fatalf("Delete(zeta again) = (%v, %v), want (false, nil)", ok, err)
		}
		if _, err := store.Get(ctx, "zeta"); !errors.Is(err, skills.ErrNotFound) {
			t.Fatalf("Get(deleted zeta) = %v, want ErrNotFound", err)
		}
		remaining, err := store.List(ctx)
		if err != nil || len(remaining) != 1 || remaining[0].Name != "alpha" {
			t.Fatalf("List after delete = (%+v, %v), want [alpha]", remaining, err)
		}
	})
}

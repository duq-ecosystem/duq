package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/skills"
	"github.com/duq-ecosystem/duq/internal/skills/skillstest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type failingSkillsStore struct {
	err error
}

func (f failingSkillsStore) Save(context.Context, skills.Skill) (skills.Skill, error) {
	return skills.Skill{}, f.err
}

func (f failingSkillsStore) Get(context.Context, string) (skills.Skill, error) {
	return skills.Skill{}, f.err
}

func (f failingSkillsStore) List(context.Context) ([]skills.Summary, error) {
	return nil, f.err
}

func (f failingSkillsStore) Delete(context.Context, string) (bool, error) {
	return false, f.err
}

func TestAppendSkillToolsAndClientSkillsAdapter(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	if got := newClientSkills(nil); got != nil {
		t.Fatalf("newClientSkills(nil) = %v, want nil", got)
	}
	baseExtra := []tools.Tool{{Name: "bash"}}
	baseExt := []tools.Tool{{Name: "chat_action"}}
	gotExtra, gotExt, err := appendSkillTools(baseExtra, baseExt, nil)
	if err != nil || len(gotExtra) != 1 || len(gotExt) != 1 {
		t.Fatalf("appendSkillTools(nil) = (%v, %v, %v), want unchanged slices", gotExtra, gotExt, err)
	}

	mem := skillstest.New()
	gotExtra, gotExt, err = appendSkillTools(baseExtra, baseExt, mem)
	if err != nil {
		t.Fatalf("appendSkillTools(mem): %v", err)
	}
	toolNames := func(in []tools.Tool) []string {
		names := make([]string, len(in))
		for i, tl := range in {
			names[i] = tl.Name
		}
		return names
	}
	wantAll := []string{"bash", "skill_save", "skill_list", "skill_read", "skill_delete"}
	if got := toolNames(gotExtra); !slices.Equal(got, wantAll) {
		t.Fatalf("extra tool names = %v, want %v", got, wantAll)
	}
	wantRO := []string{"chat_action", "skill_list", "skill_read"}
	if got := toolNames(gotExt); !slices.Equal(got, wantRO) {
		t.Fatalf("externalExtra tool names = %v, want %v", got, wantRO)
	}

	// Verify skill_save and skill_delete go through approval.Gate before mutating store, while skill_list/skill_read execute directly.
	var pending []approval.Pending
	gate := approval.NewGate(staticToolSource{list: gotExtra})
	turnSrc := gate.ForTurn(func(p approval.Pending) { pending = append(pending, p) })
	turnList, err := turnSrc.List(ctx)
	if err != nil {
		t.Fatalf("turnSrc.List: %v", err)
	}
	byName := make(map[string]tools.Tool, len(turnList))
	for _, tl := range turnList {
		byName[tl.Name] = tl
	}
	gatedSave, err := byName["skill_save"].Call(ctx, json.RawMessage(`{"name":"morning-brief","description":"Morning brief","content":"1. Weather\n2. Calendar"}`))
	if err != nil || gatedSave.IsError || !strings.Contains(gatedSave.Content, "Confirmation requested") {
		t.Fatalf("gated skill_save = (%+v, %v); want confirmation requested", gatedSave, err)
	}
	if listedBefore, lErr := mem.List(ctx); lErr != nil || len(listedBefore) != 0 {
		t.Fatalf("store mutated before approval: (%+v, %v)", listedBefore, lErr)
	}
	if len(pending) != 1 || pending[0].Tool != "skill_save" || !strings.Contains(pending[0].Description, `"morning-brief"`) {
		t.Fatalf("pending = %+v; want skill_save card for morning-brief", pending)
	}
	if execRes, execErr := gate.ExecuteApproved(ctx, pending[0]); execErr != nil || execRes.IsError {
		t.Fatalf("ExecuteApproved(skill_save) = (%+v, %v)", execRes, execErr)
	}
	readDirect, err := byName["skill_read"].Call(ctx, json.RawMessage(`{"name":"morning-brief"}`))
	if err != nil || readDirect.IsError || !strings.Contains(readDirect.Content, "1. Weather") {
		t.Fatalf("direct skill_read = (%+v, %v)", readDirect, err)
	}
	pending = nil
	gatedDel, err := byName["skill_delete"].Call(ctx, json.RawMessage(`{"name":"morning-brief"}`))
	if err != nil || gatedDel.IsError || !strings.Contains(gatedDel.Content, "Confirmation requested") || len(pending) != 1 {
		t.Fatalf("gated skill_delete = (%+v, %v), pending=%+v", gatedDel, err, pending)
	}
	if execDel, execErr := gate.ExecuteApproved(ctx, pending[0]); execErr != nil || execDel.IsError {
		t.Fatalf("ExecuteApproved(skill_delete) = (%+v, %v)", execDel, execErr)
	}

	acts := newClientSkills(mem)
	saved, err := acts.Save(ctx, client.Skill{
		Name:        "weekly-digest",
		Description: "Compile weekly digest",
		Content:     "1. Fetch items\n2. Summarize",
		References:  map[string]string{"format.md": "# Digest"},
	})
	if err != nil || saved.Name != "weekly-digest" || saved.References["references/format.md"] != "# Digest" {
		t.Fatalf("Save() = (%+v, %v)", saved, err)
	}

	listed, err := acts.List(ctx)
	if err != nil || len(listed) != 1 || listed[0].Name != "weekly-digest" {
		t.Fatalf("List() = (%+v, %v)", listed, err)
	}

	loaded, err := acts.Get(ctx, "weekly-digest")
	if err != nil || loaded.Name != "weekly-digest" {
		t.Fatalf("Get() = (%+v, %v)", loaded, err)
	}

	if _, err := acts.Get(ctx, "   "); !errors.Is(err, client.ErrInvalidSkill) {
		t.Fatalf("Get(empty) = %v, want ErrInvalidSkill", err)
	}
	if _, err := acts.Get(ctx, "missing"); !errors.Is(err, client.ErrSkillNotFound) {
		t.Fatalf("Get(missing) = %v, want ErrSkillNotFound", err)
	}
	if _, err := acts.Save(ctx, client.Skill{Name: "BAD_SLUG", Description: "d", Content: "b"}); !errors.Is(err, client.ErrInvalidSkill) {
		t.Fatalf("Save(invalid) = %v, want ErrInvalidSkill", err)
	}
	if _, err := acts.Delete(ctx, "  "); !errors.Is(err, client.ErrInvalidSkill) {
		t.Fatalf("Delete(empty) = %v, want ErrInvalidSkill", err)
	}
	if _, err := acts.Delete(ctx, "missing"); !errors.Is(err, client.ErrSkillNotFound) {
		t.Fatalf("Delete(missing) = %v, want ErrSkillNotFound", err)
	}
	if ok, err := acts.Delete(ctx, "weekly-digest"); err != nil || !ok {
		t.Fatalf("Delete(weekly-digest) = (%v, %v), want (true, nil)", ok, err)
	}

	boom := errors.New("db down")
	failing := newClientSkills(failingSkillsStore{err: boom})
	if _, err := failing.List(ctx); !errors.Is(err, boom) {
		t.Fatalf("List(err) = %v, want %v", err, boom)
	}
	if _, err := failing.Get(ctx, "x"); !errors.Is(err, boom) {
		t.Fatalf("Get(err) = %v, want %v", err, boom)
	}
	if _, err := failing.Save(ctx, client.Skill{Name: "x", Description: "d", Content: "c"}); !errors.Is(err, boom) {
		t.Fatalf("Save(err) = %v, want %v", err, boom)
	}
	if _, err := failing.Delete(ctx, "x"); !errors.Is(err, boom) {
		t.Fatalf("Delete(err) = %v, want %v", err, boom)
	}
}

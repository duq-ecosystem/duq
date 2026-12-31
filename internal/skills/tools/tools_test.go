package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/skills"
	skillstools "github.com/duq-ecosystem/duq/internal/skills/tools"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type fakeSkillStore struct {
	mu      sync.Mutex
	items   map[string]skills.Skill
	now     time.Time
	saveErr error
	getErr  error
	listErr error
	delErr  error
}

func newFakeSkillStore() *fakeSkillStore {
	return &fakeSkillStore{
		items: make(map[string]skills.Skill),
		now:   time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
	}
}

func (s *fakeSkillStore) Save(_ context.Context, sk skills.Skill) (skills.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return skills.Skill{}, s.saveErr
	}
	if sk.Name == "" || strings.ContainsAny(sk.Name, " /\\") || strings.Contains(sk.Name, "..") || strings.HasPrefix(sk.Name, "invalid") {
		return skills.Skill{}, fmt.Errorf("%w: bad skill name %q", skills.ErrInvalid, sk.Name)
	}
	prepared, err := skills.Prepare(sk, s.now)
	if err != nil {
		return skills.Skill{}, err
	}
	s.now = s.now.Add(time.Minute)
	now := s.now
	if prev, ok := s.items[prepared.Name]; ok {
		prepared.CreatedAt = prev.CreatedAt
	} else {
		prepared.CreatedAt = now
	}
	prepared.UpdatedAt = now
	if len(prepared.References) > 0 {
		refs := make(map[string]string, len(prepared.References))
		for k, v := range prepared.References {
			if strings.HasPrefix(k, "scripts/") {
				return skills.Skill{}, fmt.Errorf("%w: executable scripts/ are forbidden", skills.ErrInvalid)
			}
			if !strings.HasPrefix(k, "references/") {
				k = "references/" + k
			}
			refs[k] = v
		}
		prepared.References = refs
	}
	s.items[prepared.Name] = prepared
	return prepared, nil
}

func (s *fakeSkillStore) Get(_ context.Context, name string) (skills.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getErr != nil {
		return skills.Skill{}, s.getErr
	}
	if strings.HasPrefix(name, "invalid") {
		return skills.Skill{}, fmt.Errorf("%w: invalid name %q", skills.ErrInvalid, name)
	}
	sk, ok := s.items[name]
	if !ok {
		return skills.Skill{}, fmt.Errorf("%w: %q", skills.ErrNotFound, name)
	}
	return sk, nil
}

func (s *fakeSkillStore) List(_ context.Context) ([]skills.Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	names := slices.Sorted(maps.Keys(s.items))
	if len(names) == 0 {
		return nil, nil
	}
	out := make([]skills.Summary, 0, len(names))
	for _, n := range names {
		out = append(out, s.items[n].Summary())
	}
	return out, nil
}

func (s *fakeSkillStore) Delete(_ context.Context, name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.delErr != nil {
		return false, s.delErr
	}
	if strings.HasPrefix(name, "invalid") {
		return false, fmt.Errorf("%w: invalid name %q", skills.ErrInvalid, name)
	}
	if _, ok := s.items[name]; !ok {
		return false, nil
	}
	delete(s.items, name)
	return true, nil
}

func findTool(t *testing.T, list []tools.Tool, name string) tools.Tool {
	t.Helper()
	for _, tl := range list {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("tool %q not found in %v", name, list)
	return tools.Tool{}
}

// Pipeline: Static core skill tools preserve descriptions and manage skills end to end
func TestPipelineStaticCoreSkillToolsPreserveDescriptionsAndManageSkillsEndToEnd(t *testing.T) {
	t.Parallel()

	if _, err := skillstools.Tools(nil); err == nil {
		t.Fatal("Tools(nil) = nil; want error")
	}
	if _, err := skillstools.ReadOnlyTools(nil); err == nil {
		t.Fatal("ReadOnlyTools(nil) = nil; want error")
	}

	store := newFakeSkillStore()
	before, err := skillstools.Tools(store)
	if err != nil {
		t.Fatalf("Tools() = %v", err)
	}
	ro, err := skillstools.ReadOnlyTools(store)
	if err != nil {
		t.Fatalf("ReadOnlyTools() = %v", err)
	}
	gotNames := make([]string, 0, len(before))
	gotRONames := make([]string, 0, len(ro))
	for _, tl := range before {
		gotNames = append(gotNames, tl.Name)
		wantConseq := tl.Name == "skill_save" || tl.Name == "skill_delete"
		if tl.Consequences != wantConseq {
			t.Errorf("tool %q has Consequences=%v; want %v", tl.Name, tl.Consequences, wantConseq)
		}
		if wantConseq && tl.Card == nil {
			t.Errorf("consequential tool %q has nil Card", tl.Name)
		}
		if !wantConseq && tl.Card != nil {
			t.Errorf("read-only tool %q has non-nil Card", tl.Name)
		}
	}
	for _, tl := range ro {
		gotRONames = append(gotRONames, tl.Name)
		if tl.Consequences || tl.Card != nil {
			t.Errorf("read-only tool %q has Consequences=%v Card=%v; want false, nil", tl.Name, tl.Consequences, tl.Card != nil)
		}
	}
	if !slices.Equal(gotNames, []string{"skill_save", "skill_list", "skill_read", "skill_delete"}) {
		t.Fatalf("Tools() names = %v; want [skill_save skill_list skill_read skill_delete]", gotNames)
	}
	if !slices.Equal(gotRONames, []string{"skill_list", "skill_read"}) {
		t.Fatalf("ReadOnlyTools() names = %v; want [skill_list skill_read]", gotRONames)
	}

	saveTl := findTool(t, before, "skill_save")
	listTl := findTool(t, before, "skill_list")
	readTl := findTool(t, before, "skill_read")
	delTl := findTool(t, before, "skill_delete")

	// Empty list returns {"skills":[]} instead of null.
	emptyRes, err := listTl.Call(t.Context(), nil)
	if err != nil || emptyRes.IsError || emptyRes.Content != `{"skills":[]}` {
		t.Fatalf("empty skill_list = (%+v, %v); want {\"skills\":[]}", emptyRes, err)
	}

	// Save skill with reference file: Card pre-validates, trims, and formats description + reference count.
	savePayload := json.RawMessage(`{
		"name": " weekly-digest ",
		"description": "Compile a weekly team digest",
		"content": "# Weekly Digest\n1. Check notes.\n2. Summarize.",
		"references": {"format.md": "## Digest Format\n- Bullets"}
	}`)
	saveCard, saveFrozen, saveRefused, err := saveTl.Card(t.Context(), savePayload)
	if err != nil || saveRefused != "" {
		t.Fatalf("skill_save.Card = (card=%q, refused=%q, err=%v); want valid card", saveCard, saveRefused, err)
	}
	if !strings.Contains(saveCard, `"weekly-digest"`) || !strings.Contains(saveCard, "1 reference") || !strings.Contains(saveCard, "Compile a weekly team digest") {
		t.Errorf("skill_save.Card = %q; want skill name, reference count, and description", saveCard)
	}
	// Also verify zero-reference and multi-reference card formatting and frontmatter-derived description.
	zeroCard, _, zeroRefused, err := saveTl.Card(t.Context(), json.RawMessage(`{"name":"quick-flow","description":"Quick flow","content":"Steps"}`))
	if err != nil || zeroRefused != "" || zeroCard != `Save skill "quick-flow" — Quick flow` {
		t.Errorf("zero-ref skill_save.Card = (%q, %q, %v)", zeroCard, zeroRefused, err)
	}
	multiCard, _, multiRefused, err := saveTl.Card(t.Context(), json.RawMessage(`{
		"name": "morning-brief",
		"content": "---\nname: morning-brief\ndescription: Morning summary\n---\nSteps",
		"references": {"a.md": "1", "b.md": "2"}
	}`))
	if err != nil || multiRefused != "" || !strings.Contains(multiCard, "2 references") || !strings.Contains(multiCard, "Morning summary") {
		t.Errorf("multi-ref skill_save.Card = (%q, %q, %v)", multiCard, multiRefused, err)
	}
	// Invalid payloads are refused by Card before showing an approval prompt.
	for _, badSave := range []string{
		`{bad`,
		`{"name":"a"}`,
		`{"name":"BAD SLUG","description":"d","content":"b"}`,
		`{"name":"ok","description":"d","content":"b","references":{"scripts/run.sh":"echo"}}`,
		`{"name":"ok","content":"---\nname: ok\ndescription: \"a\\x00b\"\n---\nbody"}`,
		`{"name":"ok","description":"d","content":"b","references":{"references/Scripts/run.sh":"echo"}}`,
	} {
		if _, _, refused, cErr := saveTl.Card(t.Context(), json.RawMessage(badSave)); cErr != nil || refused == "" {
			t.Errorf("skill_save.Card(%s) = (refused=%q, err=%v); want non-empty refusal", badSave, refused, cErr)
		}
	}

	saveRes, err := saveTl.Call(t.Context(), saveFrozen)
	if err != nil || saveRes.IsError {
		t.Fatalf("skill_save = (%+v, %v); want success", saveRes, err)
	}
	if !strings.Contains(saveRes.Content, `"name":"weekly-digest"`) {
		t.Errorf("skill_save response = %q; want trimmed name weekly-digest", saveRes.Content)
	}

	// Fresh Tools(store) after saving keeps byte-identical Description and InputSchema.
	afterSave, err := skillstools.Tools(store)
	if err != nil {
		t.Fatalf("Tools() after save = %v", err)
	}
	for i := range before {
		if before[i].Description != afterSave[i].Description {
			t.Errorf("tool %q Description mutated after save", before[i].Name)
		}
		if !bytes.Equal(before[i].InputSchema, afterSave[i].InputSchema) {
			t.Errorf("tool %q InputSchema mutated after save", before[i].Name)
		}
	}

	// List reflects saved skill.
	listRes, err := listTl.Call(t.Context(), json.RawMessage(`{}`))
	if err != nil || listRes.IsError || !strings.Contains(listRes.Content, `"weekly-digest"`) {
		t.Fatalf("skill_list = (%+v, %v); want weekly-digest", listRes, err)
	}

	// Read full SKILL.md body.
	readBodyRes, err := readTl.Call(t.Context(), json.RawMessage(`{"name":" weekly-digest "}`))
	if err != nil || readBodyRes.IsError || !strings.Contains(readBodyRes.Content, "# Weekly Digest") || !strings.Contains(readBodyRes.Content, `"references":["references/format.md"]`) {
		t.Fatalf("skill_read body = (%+v, %v); want Weekly Digest and references/format.md", readBodyRes, err)
	}

	// Read reference file via canonical and shorthand paths.
	for _, refReq := range []string{`{"name":"weekly-digest","file":"references/format.md"}`, `{"name":"weekly-digest","file":"format.md"}`} {
		refRes, refErr := readTl.Call(t.Context(), json.RawMessage(refReq))
		if refErr != nil || refRes.IsError || !strings.Contains(refRes.Content, `"## Digest Format\n- Bullets"`) || !strings.Contains(refRes.Content, `"file":"references/format.md"`) {
			t.Fatalf("skill_read(%s) = (%+v, %v); want reference content", refReq, refRes, refErr)
		}
	}

	// Delete skill: Card pre-validates slug and freezes trimmed name.
	delCard, delFrozen, delRefused, err := delTl.Card(t.Context(), json.RawMessage(`{"name":" weekly-digest "}`))
	if err != nil || delRefused != "" || delCard != `Delete skill "weekly-digest"` {
		t.Fatalf("skill_delete.Card = (%q, %q, %v); want Delete skill \"weekly-digest\"", delCard, delRefused, err)
	}
	for _, badDel := range []string{`{bad`, `{}`, `{"name":"   "}`, `{"name":"BAD SLUG"}`, `{"name":"missing-skill"}`, `{"name":"invalid-x"}`} {
		if _, _, refused, cErr := delTl.Card(t.Context(), json.RawMessage(badDel)); cErr != nil || refused == "" {
			t.Errorf("skill_delete.Card(%s) = (refused=%q, err=%v); want non-empty refusal", badDel, refused, cErr)
		}
	}
	delRes, err := delTl.Call(t.Context(), delFrozen)
	if err != nil || delRes.IsError || delRes.Content != `{"deleted":true,"name":"weekly-digest"}` {
		t.Fatalf("skill_delete = (%+v, %v); want deleted=true", delRes, err)
	}
	afterDel, err := skillstools.Tools(store)
	if err != nil {
		t.Fatalf("Tools() after delete = %v", err)
	}
	for i := range before {
		if before[i].Description != afterDel[i].Description {
			t.Errorf("tool %q Description mutated after delete", before[i].Name)
		}
		if !bytes.Equal(before[i].InputSchema, afterDel[i].InputSchema) {
			t.Errorf("tool %q InputSchema mutated after delete", before[i].Name)
		}
	}
}

func TestSkillToolsValidationErrorsAndStoreFailurePropagation(t *testing.T) {
	t.Parallel()

	t.Run("schema and domain tool errors", func(t *testing.T) {
		t.Parallel()
		store := newFakeSkillStore()
		list, err := skillstools.Tools(store)
		if err != nil {
			t.Fatal(err)
		}
		saveTl := findTool(t, list, "skill_save")
		listTl := findTool(t, list, "skill_list")
		readTl := findTool(t, list, "skill_read")
		delTl := findTool(t, list, "skill_delete")

		// Schema errors become IsError tool results with nil Go error.
		cases := []struct {
			name string
			tl   tools.Tool
			raw  string
		}{
			{"list extra property", listTl, `{"extra":true}`},
			{"save missing required content", saveTl, `{"name":"a"}`},
			{"save bad json", saveTl, `{bad`},
			{"read missing required name", readTl, `{}`},
			{"read bad json", readTl, `{bad`},
			{"read empty name", readTl, `{"name":"  "}`},
			{"read missing skill", readTl, `{"name":"missing"}`},
			{"read invalid skill", readTl, `{"name":"invalid-x"}`},
			{"save invalid skill", saveTl, `{"name":"invalid-x","content":"body"}`},
			{"delete missing required name", delTl, `{}`},
			{"delete bad json", delTl, `{bad`},
			{"delete empty name", delTl, `{"name":"  "}`},
			{"delete missing skill", delTl, `{"name":"missing"}`},
			{"delete invalid skill", delTl, `{"name":"invalid-x"}`},
		}
		for _, tc := range cases {
			res, callErr := tc.tl.Call(t.Context(), json.RawMessage(tc.raw))
			if callErr != nil {
				t.Errorf("%s returned Go error %v; want nil", tc.name, callErr)
			}
			if !res.IsError {
				t.Errorf("%s returned IsError=false (%+v); want true", tc.name, res)
			}
		}

		// Missing reference file returns IsError=true.
		if _, err := store.Save(t.Context(), skills.Skill{Name: "ref-test", Description: "Ref test", Content: "body", References: map[string]string{"a.md": "ok"}}); err != nil {
			t.Fatal(err)
		}
		res, callErr := readTl.Call(t.Context(), json.RawMessage(`{"name":"ref-test","file":"references/nope.md"}`))
		if callErr != nil || !res.IsError {
			t.Errorf("read missing ref = (%+v, %v); want IsError=true, err=nil", res, callErr)
		}
		badRefRes, badRefErr := readTl.Call(t.Context(), json.RawMessage(`{"name":"ref-test","file":"../secret.md"}`))
		if badRefErr != nil || !badRefRes.IsError {
			t.Errorf("read invalid ref = (%+v, %v); want IsError=true, err=nil", badRefRes, badRefErr)
		}
	})

	t.Run("underlying store errors propagate", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("db unavailable")
		store := newFakeSkillStore()
		store.saveErr = boom
		store.listErr = boom
		store.getErr = boom
		store.delErr = boom

		list, err := skillstools.Tools(store)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := findTool(t, list, "skill_save").Call(t.Context(), json.RawMessage(`{"name":"ok","content":"body"}`)); !errors.Is(err, boom) {
			t.Errorf("skill_save err = %v; want %v", err, boom)
		}
		if _, err := findTool(t, list, "skill_list").Call(t.Context(), json.RawMessage(`{}`)); !errors.Is(err, boom) {
			t.Errorf("skill_list err = %v; want %v", err, boom)
		}
		if _, err := findTool(t, list, "skill_read").Call(t.Context(), json.RawMessage(`{"name":"ok"}`)); !errors.Is(err, boom) {
			t.Errorf("skill_read err = %v; want %v", err, boom)
		}
		if _, err := findTool(t, list, "skill_delete").Call(t.Context(), json.RawMessage(`{"name":"ok"}`)); !errors.Is(err, boom) {
			t.Errorf("skill_delete err = %v; want %v", err, boom)
		}
		if _, _, _, err := findTool(t, list, "skill_delete").Card(t.Context(), json.RawMessage(`{"name":"ok"}`)); !errors.Is(err, boom) {
			t.Errorf("skill_delete.Card err = %v; want %v", err, boom)
		}
	})
}

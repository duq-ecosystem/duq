package skills_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/skills"
)

// Pipeline: Agent Skills validation enforces name frontmatter references and forbids scripts
func TestPrepareAndResolveReference(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

	t.Run("valid_with_frontmatter_and_references", func(t *testing.T) {
		t.Parallel()
		got, err := skills.Prepare(skills.Skill{
			Content: "---\r\nname: pr-review\r\ndescription: \"Step 1: review #PRs and 'diffs'\"\r\n---\r\n\r\n# Procedure\r\n\r\n1. Inspect diff.\r\n",
			References: map[string]string{
				"format.md":            "Use bullet points.",
				"references/sub/ex.md": "Example output.",
			},
		}, now)
		if err != nil {
			t.Fatalf("Prepare() = %v, want nil", err)
		}
		if got.Name != "pr-review" {
			t.Errorf("Name = %q, want %q", got.Name, "pr-review")
		}
		wantDesc := "Step 1: review #PRs and 'diffs'"
		if got.Description != wantDesc {
			t.Errorf("Description = %q, want %q", got.Description, wantDesc)
		}
		wantContent := "---\nname: pr-review\ndescription: \"Step 1: review #PRs and 'diffs'\"\n---\n\n# Procedure\n\n1. Inspect diff."
		if got.Content != wantContent {
			t.Errorf("Content =\n%s\nwant:\n%s", got.Content, wantContent)
		}
		if !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) {
			t.Errorf("timestamps = (%v, %v), want (%v, %v)", got.CreatedAt, got.UpdatedAt, now, now)
		}

		sum := got.Summary()
		wantRefs := []string{"references/format.md", "references/sub/ex.md"}
		if !slices.Equal(sum.References, wantRefs) {
			t.Errorf("Summary().References = %v, want %v", sum.References, wantRefs)
		}

		p1, c1, err := skills.ResolveReference(got, "format.md")
		if err != nil || p1 != "references/format.md" || c1 != "Use bullet points." {
			t.Errorf("ResolveReference(shorthand) = (%q, %q, %v)", p1, c1, err)
		}
		p2, c2, err := skills.ResolveReference(got, "references/format.md")
		if err != nil || p2 != "references/format.md" || c2 != "Use bullet points." {
			t.Errorf("ResolveReference(canonical) = (%q, %q, %v)", p2, c2, err)
		}
		p3, c3, err := skills.ResolveReference(got, "references/sub/ex.md")
		if err != nil || p3 != "references/sub/ex.md" || c3 != "Example output." {
			t.Errorf("ResolveReference(nested) = (%q, %q, %v)", p3, c3, err)
		}

		// Round-trip idempotency.
		later := now.Add(time.Hour)
		again, err := skills.Prepare(got, later)
		if err != nil {
			t.Fatalf("Prepare(round-trip) = %v", err)
		}
		if again.Content != got.Content || again.Name != got.Name || again.Description != got.Description {
			t.Errorf("round-trip changed skill: got %+v, want %+v", again, got)
		}
		if !again.CreatedAt.Equal(now) || !again.UpdatedAt.Equal(later) {
			t.Errorf("round-trip timestamps = (%v, %v), want (%v, %v)", again.CreatedAt, again.UpdatedAt, now, later)
		}
	})

	t.Run("valid_without_frontmatter_and_single_quoted_frontmatter", func(t *testing.T) {
		t.Parallel()
		noFM, err := skills.Prepare(skills.Skill{
			Name:        "  deploy-check ",
			Description: "  Verify   service\n\thealth  ",
			Content:     "Run health check.",
		}, now)
		if err != nil {
			t.Fatalf("Prepare(noFM) = %v", err)
		}
		if noFM.Name != "deploy-check" || noFM.Description != "Verify service health" {
			t.Errorf("noFM = (%q, %q)", noFM.Name, noFM.Description)
		}
		if noFM.Summary().References != nil {
			t.Errorf("Summary().References = %v, want nil", noFM.Summary().References)
		}
		if !strings.HasPrefix(noFM.Content, "---\nname: deploy-check\ndescription: Verify service health\n---\n\nRun health check.") {
			t.Errorf("noFM.Content = %q", noFM.Content)
		}

		singleQ, err := skills.Prepare(skills.Skill{
			Content: "---\nname: 'single-q'\ndescription: 'It''s valid: YAML'\n---\nBody text",
		}, now)
		if err != nil {
			t.Fatalf("Prepare(singleQ) = %v", err)
		}
		if singleQ.Name != "single-q" || singleQ.Description != "It's valid: YAML" {
			t.Errorf("singleQ = (%q, %q)", singleQ.Name, singleQ.Description)
		}

		crOnly, err := skills.Prepare(skills.Skill{
			Content: "---\rname: cr-only\rdescription: CR normalized\r---\rBody",
		}, now)
		if err != nil {
			t.Fatalf("Prepare(crOnly) = %v", err)
		}
		wantCR := "---\nname: cr-only\ndescription: CR normalized\n---\n\nBody"
		if crOnly.Name != "cr-only" || crOnly.Description != "CR normalized" || crOnly.Content != wantCR {
			t.Errorf("crOnly = (%q, %q, %q), want content %q", crOnly.Name, crOnly.Description, crOnly.Content, wantCR)
		}
	})

	t.Run("resolve_reference_errors", func(t *testing.T) {
		t.Parallel()
		sk, err := skills.Prepare(skills.Skill{
			Name:        "ref-test",
			Description: "desc",
			Content:     "body",
			References:  map[string]string{"a.md": "alpha"},
		}, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := skills.ResolveReference(sk, "missing.md"); !errors.Is(err, skills.ErrNotFound) {
			t.Errorf("ResolveReference(missing) = %v, want ErrNotFound", err)
		}
		for _, bad := range []string{
			"", "../a.md", "/references/a.md", `references\a.md`, "scripts/run.sh", "assets/a.md",
			"Scripts/run.sh", "references/Scripts/run.sh", "references/SCRIPTS/run.sh", "Scripts",
			"references/a\nb.md",
		} {
			if _, _, err := skills.ResolveReference(sk, bad); !errors.Is(err, skills.ErrInvalid) {
				t.Errorf("ResolveReference(%q) = %v, want ErrInvalid", bad, err)
			}
		}
	})

	t.Run("invalid_cases", func(t *testing.T) {
		t.Parallel()
		tooManyRefs := make(map[string]string, skills.MaxReferenceFiles+1)
		for i := range skills.MaxReferenceFiles + 1 {
			tooManyRefs[strings.Repeat("a", 1)+string(rune('a'+i/26))+string(rune('a'+i%26))+".md"] = "x"
		}
		tooBigTotal := map[string]string{
			"1.md": strings.Repeat("a", skills.MaxReferenceBytes),
			"2.md": strings.Repeat("b", skills.MaxReferenceBytes),
			"3.md": strings.Repeat("c", skills.MaxReferenceBytes),
			"4.md": strings.Repeat("d", skills.MaxReferenceBytes),
			"5.md": "e",
		}
		cases := []struct {
			name  string
			skill skills.Skill
		}{
			{name: "empty_name", skill: skills.Skill{Description: "d", Content: "body"}},
			{name: "uppercase_name", skill: skills.Skill{Name: "MySkill", Description: "d", Content: "body"}},
			{name: "underscore_name", skill: skills.Skill{Name: "my_skill", Description: "d", Content: "body"}},
			{name: "space_name", skill: skills.Skill{Name: "my skill", Description: "d", Content: "body"}},
			{name: "leading_hyphen", skill: skills.Skill{Name: "-skill", Description: "d", Content: "body"}},
			{name: "trailing_hyphen", skill: skills.Skill{Name: "skill-", Description: "d", Content: "body"}},
			{name: "double_hyphen", skill: skills.Skill{Name: "my--skill", Description: "d", Content: "body"}},
			{name: "oversized_name", skill: skills.Skill{Name: strings.Repeat("a", skills.MaxNameLen+1), Description: "d", Content: "body"}},
			{name: "mismatched_frontmatter_name", skill: skills.Skill{Name: "alpha", Content: "---\nname: beta\ndescription: d\n---\nbody"}},
			{name: "unclosed_frontmatter", skill: skills.Skill{Name: "alpha", Description: "d", Content: "---\nname: alpha\nbody"}},
			{name: "lone_frontmatter_fence", skill: skills.Skill{Name: "alpha", Description: "d", Content: "---"}},
			{name: "bad_double_quote_fm", skill: skills.Skill{Content: "---\nname: alpha\ndescription: \"unclosed\n---\nbody"}},
			{name: "bad_single_quote_fm", skill: skills.Skill{Content: "---\nname: alpha\ndescription: 'bad'quote'\n---\nbody"}},
			{name: "missing_description", skill: skills.Skill{Name: "alpha", Description: "   \n\t ", Content: "body"}},
			{name: "oversized_description", skill: skills.Skill{Name: "alpha", Description: strings.Repeat("d", skills.MaxDescriptionLen+1), Content: "body"}},
			{name: "empty_body", skill: skills.Skill{Name: "alpha", Description: "d", Content: "---\nname: alpha\ndescription: d\n---\n   \n"}},
			{name: "oversized_content", skill: skills.Skill{Name: "alpha", Description: "d", Content: strings.Repeat("x", skills.MaxContentBytes+1)}},
			{name: "traversal_parent", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"../secret.md": "x"}}},
			{name: "traversal_nested", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"references/../secret.md": "x"}}},
			{name: "dot_segment", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"./a.md": "x"}}},
			{name: "leading_slash_ref", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"/references/a.md": "x"}}},
			{name: "trailing_slash_ref", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"references/a.md/": "x"}}},
			{name: "backslash_ref", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{`references\a.md`: "x"}}},
			{name: "scripts_dir_forbidden", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"scripts/run.sh": "echo hi"}}},
			{name: "scripts_single_forbidden", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"scripts": "echo hi"}}},
			{name: "non_references_dir", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"assets/x.txt": "x"}}},
			{name: "duplicate_canonical_ref", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"foo.md": "1", "references/foo.md": "2"}}},
			{name: "too_many_refs", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: tooManyRefs}},
			{name: "oversized_single_ref", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"big.md": strings.Repeat("x", skills.MaxReferenceBytes+1)}}},
			{name: "oversized_total_refs", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: tooBigTotal}},
			{name: "invalid_utf8_name", skill: skills.Skill{Name: "\xff", Description: "d", Content: "b"}},
			{name: "nul_byte_content", skill: skills.Skill{Name: "alpha", Description: "d", Content: "hello\x00world"}},
			{name: "nul_byte_ref_content", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"a.md": "bad\x00"}}},
			{name: "invalid_utf8_ref_path", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"\xff.md": "ok"}}},
			{name: "block_scalar_frontmatter", skill: skills.Skill{Content: "---\nname: alpha\ndescription: |\n---\nbody"}},
			{name: "indented_frontmatter_line", skill: skills.Skill{Content: "---\nname: alpha\ndescription: ok\n  extra\n---\nbody"}},
			{name: "bare_references_segment", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"references": "x"}}},
			{name: "nested_scripts_segment", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"references/scripts/run.sh": "echo"}}},
			{name: "quoted_fm_hex_nul", skill: skills.Skill{Content: "---\nname: alpha\ndescription: \"a\\x00b\"\n---\nbody"}},
			{name: "quoted_fm_unicode_nul", skill: skills.Skill{Content: "---\nname: alpha\ndescription: \"a\\u0000b\"\n---\nbody"}},
			{name: "quoted_fm_invalid_utf8", skill: skills.Skill{Content: "---\nname: alpha\ndescription: \"\\xff\"\n---\nbody"}},
			{name: "quoted_fm_bell_ctrl", skill: skills.Skill{Content: "---\nname: alpha\ndescription: \"a\\x07b\"\n---\nbody"}},
			{name: "description_esc_ctrl", skill: skills.Skill{Name: "alpha", Description: "a\x1bb", Content: "body"}},
			{name: "description_del_ctrl", skill: skills.Skill{Name: "alpha", Description: "a\x7fb", Content: "body"}},
			{name: "block_scalar_indent_fm", skill: skills.Skill{Content: "---\nname: alpha\ndescription: |2\n---\nbody"}},
			{name: "folded_block_scalar_indent_fm", skill: skills.Skill{Content: "---\nname: alpha\ndescription: >2\n---\nbody"}},
			{name: "scripts_capitalized_dir", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"Scripts/run.sh": "echo"}}},
			{name: "references_scripts_capitalized", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"references/Scripts/run.sh": "echo"}}},
			{name: "references_scripts_uppercase", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"references/SCRIPTS/run.sh": "echo"}}},
			{name: "scripts_capitalized_single", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"Scripts": "echo"}}},
			{name: "ref_path_control_char", skill: skills.Skill{Name: "alpha", Description: "d", Content: "b", References: map[string]string{"references/a\nb.md": "ok"}}},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if _, err := skills.Prepare(tc.skill, now); !errors.Is(err, skills.ErrInvalid) {
					t.Errorf("Prepare(%s) = %v, want ErrInvalid", tc.name, err)
				}
			})
		}
	})
}

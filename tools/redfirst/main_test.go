package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	oldCode = "package sum\n\nfunc Add(a, b int) int { return a - b }\n"
	newCode = "package sum\n\nfunc Add(a, b int) int { return a + b }\n"
	added   = "package sum\n\nfunc Add(a, b int) int { return a - b }\n\nfunc Twice(a int) int { return 2 * a }\n"
	oldTest = "package sum\n\nimport \"testing\"\n\nfunc TestZero(t *testing.T) {\n\tif Add(0, 0) != 0 {\n\t\tt.Fatal()\n\t}\n}\n"
	redTest = oldTest + "\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal()\n\t}\n}\n"
	idle    = oldTest + "\nfunc TestNothing(*testing.T) {}\n"
	ofNew   = oldTest + "\nfunc TestTwice(t *testing.T) {\n\tif Twice(2) != 4 {\n\t\tt.Fatal()\n\t}\n}\n"
	code    = "internal/sum/sum.go"
	tested  = "internal/sum/sum_test.go"
)

// repository returns a new repository whose first commit has a module with the package sum, and commits to it.
func repository(t *testing.T) (dir string, commit func(message string, files map[string]string)) {
	t.Helper()
	dir = t.TempDir()
	git := func(args ...string) {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t.test", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commit = func(message string, files map[string]string) {
		for name, content := range files {
			path := filepath.Join(dir, name)
			if content == "" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "-A")
		git("commit", "-q", "--allow-empty", "-m", message)
	}
	git("init", "-q", "-b", "master")
	commit("chore(x): start", map[string]string{"go.mod": "module sum.test\n\ngo 1.24\n", code: oldCode, tested: oldTest})
	git("tag", "base")
	return dir, commit
}

func TestPipelineCodeIsAcceptedOnlyWithATestThatFailsWithoutIt(t *testing.T) {
	t.Parallel()
	type commit struct {
		message string
		files   map[string]string
	}
	for _, c := range []struct {
		scenario string
		commits  []commit
		// refused is what the refusal says; "" is no refusal.
		refused string
	}{
		{scenario: "a test that fails on the old code", commits: []commit{{"fix(x): y", map[string]string{code: newCode, tested: redTest}}}},
		{scenario: "a test of what the old code does not have", commits: []commit{{"feat(x): y", map[string]string{code: added, tested: ofNew}}}},
		{scenario: "the test in a commit before the code", commits: []commit{{"test(x): y", map[string]string{tested: redTest}}, {"fix(x): y", map[string]string{code: newCode}}}},
		{scenario: "code without a test", commits: []commit{{"fix(x): y", map[string]string{code: newCode}}}, refused: "without a test"},
		{scenario: "a test that passes on the old code", commits: []commit{{"improve(x): y", map[string]string{code: newCode, tested: idle}}}, refused: "pass on the old code"},
		{scenario: "a test that is only deleted", commits: []commit{{"fix(x): y", map[string]string{code: newCode, tested: ""}}}, refused: "without a test"},
		{scenario: "code of a refactoring", commits: []commit{{"refactor(x): y", map[string]string{code: newCode}}}},
		{scenario: "a fix without code", commits: []commit{{"fix(x): y", map[string]string{"README.md": "x"}}}},
	} {
		t.Run(c.scenario, func(t *testing.T) {
			t.Parallel()
			dir, commit := repository(t)
			for _, m := range c.commits {
				commit(m.message, m.files)
			}

			err := check(t.Context(), dir, "base", "HEAD", "", t.Output())

			if c.refused == "" && err != nil {
				t.Errorf("check() = %v; want nil", err)
			}
			if c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)) {
				t.Errorf("check() = %v; want an error with %q", err, c.refused)
			}
			if out, err := exec.CommandContext(context.WithoutCancel(t.Context()), "git", "-C", dir, "worktree", "list").Output(); err != nil || strings.Count(string(out), "\n") != 1 {
				t.Errorf("the worktrees after the check are %q, %v; want the repository alone", out, err)
			}
		})
	}
}

func TestPipelineACommitIsCheckedByItsMessageBeforeItIsMade(t *testing.T) {
	t.Parallel()
	dir, commit := repository(t)
	commit("wip", map[string]string{code: newCode})

	if err := check(t.Context(), dir, "base", "HEAD^{tree}", "fix(x): y", t.Output()); err == nil {
		t.Error("check() of the tree of a fix without a test = nil; want an error")
	}
	if err := check(t.Context(), dir, "base", "HEAD^{tree}", "refactor(x): y", t.Output()); err != nil {
		t.Errorf("check() of the tree of a refactoring = %v; want nil", err)
	}
}

func TestPipelineAFileIsCodeOrATestOfItsPart(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]struct {
		part string
		kind kind
	}{
		"internal/connectors/manager/link.go":           {"go", production},
		"cmd/duq/main.go":                               {"go", production},
		"internal/connectors/manager/link_test.go":      {"go", test},
		"internal/connectors/connectorstest/store.go":   {"go", support},
		"internal/engine/claude/testdata/a.json":        {"go", support},
		"test/integration/core_test.go":                 {"go", unrun},
		"internal/gen/duq/client/v1/client.pb.go":       {"go", other},
		"web/src/App.tsx":                               {"web", production},
		"web/src/App.test.tsx":                          {"web", test},
		"web/src/styles.css":                            {"web", other},
		"web/src/gen/duq/client_pb.ts":                  {"web", other},
		"voice/src/duq_voice/gen/voice_pb2.py":          {"voice", other},
		"voice/src/duq_voice/server.py":                 {"voice", production},
		"voice/tests/test_server.py":                    {"voice", unrun},
		"README.md":                                     {"go", other},
		"openspec/specs/external-connectors/spec.md":    {"go", other},
		"internal/connectors/postgres/migrations/1.sql": {"go", other},
	} {
		if got := parts[want.part].kind(path); got != want.kind {
			t.Errorf("the kind of %s in %s = %v; want %v", path, want.part, got, want.kind)
		}
	}
}

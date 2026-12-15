// Package spec ties the scenarios of the specs to the tests that execute them.
package spec

import (
	"bufio"
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// requirements maps a requirement name of one capability to the titles of its scenarios.
type requirements map[string][]string

// section is a part of a spec delta.
type section int

const (
	none section = iota
	added
	modified
	removed
)

// parse reads a spec or a spec delta and returns its requirements by section; a main spec has only the section none.
func parse(t *testing.T, path string) map[section]requirements {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[section]requirements{}
	current, requirement := none, ""
	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		line := lines.Text()
		switch {
		case line == "## ADDED Requirements":
			current = added
		case line == "## MODIFIED Requirements":
			current = modified
		case line == "## REMOVED Requirements":
			current = removed
		case strings.HasPrefix(line, "### Requirement: "):
			requirement = strings.TrimPrefix(line, "### Requirement: ")
			if out[current] == nil {
				out[current] = requirements{}
			}
			out[current][requirement] = []string{}
		case strings.HasPrefix(line, "#### Scenario: "):
			out[current][requirement] = append(out[current][requirement], strings.TrimPrefix(line, "#### Scenario: "))
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// scenarios returns the scenario titles of the main specs, with the requirements every change outside the archive
// adds, modifies or removes applied.
func scenarios(t *testing.T, root string) []string {
	t.Helper()
	specs := map[string]requirements{}
	mains, err := filepath.Glob(filepath.Join(root, "openspec", "specs", "*", "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range mains {
		specs[filepath.Base(filepath.Dir(path))] = parse(t, path)[none]
	}
	deltas, err := filepath.Glob(filepath.Join(root, "openspec", "changes", "*", "specs", "*", "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range deltas {
		if strings.Contains(path, string(filepath.Separator)+"archive"+string(filepath.Separator)) {
			continue
		}
		capability := filepath.Base(filepath.Dir(path))
		if specs[capability] == nil {
			specs[capability] = requirements{}
		}
		for s, reqs := range parse(t, path) {
			for name, titles := range reqs {
				if s == removed {
					delete(specs[capability], name)
				} else {
					specs[capability][name] = titles
				}
			}
		}
	}
	var all []string
	for _, reqs := range specs {
		for _, titles := range reqs {
			all = append(all, titles...)
		}
	}
	return all
}

// testName is "Test" followed by every word of the title, without characters other than letters and digits and with
// its first letter in upper case.
func testName(title string) string {
	var b strings.Builder
	b.WriteString("Test")
	for word := range strings.SplitSeq(title, " ") {
		kept := []rune(strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return r
			}
			return -1
		}, word))
		if len(kept) > 0 {
			kept[0] = unicode.ToUpper(kept[0])
		}
		b.WriteString(string(kept))
	}
	return b.String()
}

// testFunctions returns the names of the top-level functions of every test file under test/.
func testFunctions(t *testing.T, root string) map[string]bool {
	t.Helper()
	names := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(root, "test"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
				names[fn.Name.Name] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestEveryScenarioIsExecutedByATest(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	functions := testFunctions(t, root)
	var missing []string
	for _, title := range scenarios(t, root) {
		if name := testName(title); !strings.HasPrefix(title, "Pipeline:") && !functions[name] {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 {
		t.Fatalf("scenarios without a test: %s", strings.Join(missing, ", "))
	}
}

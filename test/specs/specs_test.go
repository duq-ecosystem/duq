package specs_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

type scenario struct {
	title string
	norm  string
	file  string
	line  int
}

type duplicate struct {
	title  string
	first  scenario
	second scenario
}

var (
	scenarioRe     = regexp.MustCompile(`^####\s+Scenario:\s*(.+)$`)
	pipelinePrefRe = regexp.MustCompile(`^Pipeline:\s*(.+)$`)
	testFuncRe     = regexp.MustCompile(`\bfunc\s+TestPipeline([A-Za-z0-9_]+)\s*\(`)
	subtestRe      = regexp.MustCompile("[\"`]Pipeline_([^\"`\n]+)[\"`]")
	goCommentRe    = regexp.MustCompile(`//\s*Pipeline:\s*(.+)$`)
	yamlCommentRe  = regexp.MustCompile(`#\s*Pipeline:\s*(.+)$`)
)

func normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteByte(c)
		case c >= 'A' && c <= 'Z':
			b.WriteByte(c + ('a' - 'A'))
		}
	}
	return b.String()
}

func checkSpecs(fsys fs.FS) ([]scenario, []duplicate, error) {
	specFiles, err := fs.Glob(fsys, "openspec/specs/*/spec.md")
	if err != nil {
		return nil, nil, fmt.Errorf("glob specs: %w", err)
	}
	slices.Sort(specFiles)

	seen := make(map[string]scenario)
	var pipeline []scenario
	var duplicates []duplicate

	for _, file := range specFiles {
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", file, err)
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		lineNo := 0
		for sc.Scan() {
			lineNo++
			m := scenarioRe.FindStringSubmatch(strings.TrimSpace(sc.Text()))
			if m == nil {
				continue
			}
			raw := strings.TrimSpace(m[1])
			title := raw
			isPipeline := false
			if pm := pipelinePrefRe.FindStringSubmatch(raw); pm != nil {
				title = strings.TrimSpace(pm[1])
				isPipeline = true
			}
			cur := scenario{
				title: title,
				norm:  normalize(title),
				file:  file,
				line:  lineNo,
			}
			if prev, ok := seen[cur.norm]; ok {
				duplicates = append(duplicates, duplicate{
					title:  cur.title,
					first:  prev,
					second: cur,
				})
			} else {
				seen[cur.norm] = cur
			}
			if isPipeline {
				pipeline = append(pipeline, cur)
			}
		}
		if err := sc.Err(); err != nil {
			return nil, nil, fmt.Errorf("scan %s: %w", file, err)
		}
	}

	held, err := collectHeld(fsys)
	if err != nil {
		return nil, nil, err
	}

	var unheld []scenario
	for _, s := range pipeline {
		if _, ok := held[s.norm]; !ok {
			unheld = append(unheld, s)
		}
	}
	return unheld, duplicates, nil
}

func collectHeld(fsys fs.FS) (map[string]struct{}, error) {
	held := make(map[string]struct{})

	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		return scanGoTest(fsys, path, held)
	})
	if err != nil {
		return nil, fmt.Errorf("walk tests: %w", err)
	}

	for _, yamlPath := range []string{".golangci.yaml", ".github/workflows/ci.yaml"} {
		if err := scanYAML(fsys, yamlPath, held); err != nil {
			return nil, err
		}
	}

	return held, nil
}

func scanGoTest(fsys fs.FS, path string, held map[string]struct{}) error {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, "Pipeline") {
			continue
		}
		for _, m := range testFuncRe.FindAllStringSubmatch(line, -1) {
			held[normalize(m[1])] = struct{}{}
		}
		for _, m := range subtestRe.FindAllStringSubmatch(line, -1) {
			held[normalize(m[1])] = struct{}{}
		}
		if m := goCommentRe.FindStringSubmatch(line); m != nil {
			held[normalize(m[1])] = struct{}{}
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("scan %s: %w", path, err)
	}
	return nil
}

func scanYAML(fsys fs.FS, path string, held map[string]struct{}) error {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", path, err)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, "Pipeline") {
			continue
		}
		if m := yamlCommentRe.FindStringSubmatch(line); m != nil {
			held[normalize(m[1])] = struct{}{}
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("scan %s: %w", path, err)
	}
	return nil
}

// Pipeline: Every Pipeline scenario is held by a test, linter rule, or workflow step.
func TestScenariosHeld(t *testing.T) {
	t.Parallel()

	root := os.DirFS(filepath.Join("..", ".."))
	unheld, duplicates, err := checkSpecs(root)
	if err != nil {
		t.Fatalf("checkSpecs: %v", err)
	}
	for _, d := range duplicates {
		t.Errorf("duplicate scenario title %q at %s:%d and %s:%d",
			d.title, d.first.file, d.first.line, d.second.file, d.second.line)
	}
	for _, u := range unheld {
		t.Errorf("unheld Pipeline scenario %q at %s:%d", u.title, u.file, u.line)
	}
}

// Pipeline: Held forms, unheld scenarios, and duplicates are verified on synthetic inputs.
func TestCheckSpecs_HeldForms(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"openspec/specs/sample/spec.md": &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"# sample",
				"#### Scenario: Pipeline: Function name holds this",
				"#### Scenario: Pipeline: Subtest name holds this",
				"#### Scenario: Pipeline: Go comment holds this",
				"#### Scenario: Pipeline: Linter comment holds this",
				"#### Scenario: Pipeline: Workflow comment holds this",
			}, "\n") + "\n"),
		},
		"pkg/sample_test.go": &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"package pkg_test",
				"func TestPipelineFunctionNameHoldsThis(t *testing.T) {}",
				`var _ = "Pipeline_Subtest_name_holds_this"`,
				"// Pipeline: Go comment holds this.",
			}, "\n") + "\n"),
		},
		".golangci.yaml": &fstest.MapFile{
			Data: []byte("# Pipeline: Linter comment holds this\n"),
		},
		".github/workflows/ci.yaml": &fstest.MapFile{
			Data: []byte("# Pipeline: Workflow comment holds this\n"),
		},
	}

	unheld, duplicates, err := checkSpecs(fsys)
	if err != nil {
		t.Fatalf("checkSpecs: %v", err)
	}
	if len(unheld) != 0 {
		t.Errorf("checkSpecs unheld = %v, want empty", unheld)
	}
	if len(duplicates) != 0 {
		t.Errorf("checkSpecs duplicates = %v, want empty", duplicates)
	}
}

func TestCheckSpecs_UnheldNamedWithFileAndLine(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"openspec/specs/sample/spec.md": &fstest.MapFile{
			Data: []byte("# sample\n\n#### Scenario: Pipeline: Missing check\n"),
		},
	}

	unheld, duplicates, err := checkSpecs(fsys)
	if err != nil {
		t.Fatalf("checkSpecs: %v", err)
	}
	if len(duplicates) != 0 {
		t.Errorf("checkSpecs duplicates = %v, want empty", duplicates)
	}
	if len(unheld) != 1 {
		t.Fatalf("checkSpecs len(unheld) = %d, want 1 (%v)", len(unheld), unheld)
	}
	got := unheld[0]
	if got.title != "Missing check" || got.file != "openspec/specs/sample/spec.md" || got.line != 3 {
		t.Errorf("checkSpecs unheld[0] = %+v, want title=%q file=%q line=3",
			got, "Missing check", "openspec/specs/sample/spec.md")
	}
}

func TestCheckSpecs_DuplicateNamedWithBothFilesAndLines(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"openspec/specs/alpha/spec.md": &fstest.MapFile{
			Data: []byte("# alpha\n#### Scenario: Repeated title\n"),
		},
		"openspec/specs/beta/spec.md": &fstest.MapFile{
			Data: []byte("# beta\n\n\n#### Scenario: Repeated title\n"),
		},
	}

	_, duplicates, err := checkSpecs(fsys)
	if err != nil {
		t.Fatalf("checkSpecs: %v", err)
	}
	if len(duplicates) != 1 {
		t.Fatalf("checkSpecs len(duplicates) = %d, want 1 (%v)", len(duplicates), duplicates)
	}
	got := duplicates[0]
	if got.first.file != "openspec/specs/alpha/spec.md" || got.first.line != 2 ||
		got.second.file != "openspec/specs/beta/spec.md" || got.second.line != 4 {
		t.Errorf("checkSpecs duplicates[0] = %+v, want alpha:2 and beta:4", got)
	}
}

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
	pyTestFuncRe   = regexp.MustCompile(`\bdef\s+test_pipeline_([A-Za-z0-9_]+)\s*\(`)
	subtestRe      = regexp.MustCompile("[\"'`]Pipeline_([^\"'`\n]+)[\"'`]")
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
	completed, err := completedChanges(fsys)
	if err != nil {
		return nil, nil, err
	}
	doneSet := make(map[string]struct{}, len(completed))
	for _, c := range completed {
		doneSet[c] = struct{}{}
	}

	changes, err := activeChanges(fsys)
	if err != nil {
		return nil, nil, err
	}

	removed := make(map[string]struct{})
	changeDeltas := make(map[string][]string, len(changes))
	for _, change := range changes {
		deltaFiles, err := fs.Glob(fsys, "openspec/changes/"+change+"/specs/*/spec.md")
		if err != nil {
			return nil, nil, fmt.Errorf("glob change %s specs: %w", change, err)
		}
		slices.Sort(deltaFiles)
		changeDeltas[change] = deltaFiles
		if _, ok := doneSet[change]; ok {
			if err := collectRemoved(fsys, deltaFiles, removed); err != nil {
				return nil, nil, err
			}
		}
	}

	specFiles, err := fs.Glob(fsys, "openspec/specs/*/spec.md")
	if err != nil {
		return nil, nil, fmt.Errorf("glob specs: %w", err)
	}
	slices.Sort(specFiles)

	var pipeline []scenario
	var duplicates []duplicate

	mainSeen, err := scanSpecGroup(fsys, specFiles, removed, nil, true, &pipeline, &duplicates)
	if err != nil {
		return nil, nil, err
	}
	for _, change := range changes {
		_, isDone := doneSet[change]
		if _, err := scanSpecGroup(fsys, changeDeltas[change], nil, mainSeen, isDone, &pipeline, &duplicates); err != nil {
			return nil, nil, err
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

func collectRemoved(fsys fs.FS, files []string, removed map[string]struct{}) error {
	for _, file := range files {
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}
		capName := filepath.Base(filepath.Dir(file))
		inRemoved := false
		sc := bufio.NewScanner(bytes.NewReader(data))
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "## ") {
				inRemoved = line == "## REMOVED Requirements"
				continue
			}
			if inRemoved && strings.HasPrefix(line, "### Requirement: ") {
				req := strings.TrimSpace(strings.TrimPrefix(line, "### Requirement: "))
				removed[capName+"\x00"+req] = struct{}{}
			}
		}
		if err := sc.Err(); err != nil {
			return fmt.Errorf("scan %s: %w", file, err)
		}
	}
	return nil
}

func scanSpecGroup(
	fsys fs.FS,
	files []string,
	removed map[string]struct{},
	mainSeen map[string]scenario,
	collectPipeline bool,
	pipeline *[]scenario,
	duplicates *[]duplicate,
) (map[string]scenario, error) {
	seen := make(map[string]scenario)
	for _, file := range files {
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		capName := filepath.Base(filepath.Dir(file))
		curReq := ""
		section := ""
		sc := bufio.NewScanner(bytes.NewReader(data))
		lineNo := 0
		for sc.Scan() {
			lineNo++
			trimmed := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(trimmed, "## ") {
				section = trimmed
				continue
			}
			if strings.HasPrefix(trimmed, "### Requirement: ") {
				curReq = strings.TrimSpace(strings.TrimPrefix(trimmed, "### Requirement: "))
				continue
			}
			m := scenarioRe.FindStringSubmatch(trimmed)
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
				*duplicates = append(*duplicates, duplicate{
					title:  cur.title,
					first:  prev,
					second: cur,
				})
			} else {
				seen[cur.norm] = cur
				if section == "## ADDED Requirements" && mainSeen != nil {
					if prev, ok := mainSeen[cur.norm]; ok {
						*duplicates = append(*duplicates, duplicate{
							title:  cur.title,
							first:  prev,
							second: cur,
						})
					}
				}
			}
			if collectPipeline && isPipeline {
				if _, skip := removed[capName+"\x00"+curReq]; !skip {
					*pipeline = append(*pipeline, cur)
				}
			}
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("scan %s: %w", file, err)
		}
	}
	return seen, nil
}

func activeChanges(fsys fs.FS) ([]string, error) {
	specFiles, err := fs.Glob(fsys, "openspec/changes/*/specs/*/spec.md")
	if err != nil {
		return nil, fmt.Errorf("glob active change specs: %w", err)
	}
	seen := make(map[string]struct{})
	var changes []string
	for _, path := range specFiles {
		parts := strings.Split(path, "/")
		if len(parts) >= 3 && parts[2] != "archive" {
			if _, ok := seen[parts[2]]; !ok {
				seen[parts[2]] = struct{}{}
				changes = append(changes, parts[2])
			}
		}
	}
	slices.Sort(changes)
	return changes, nil
}

func completedChanges(fsys fs.FS) ([]string, error) {
	taskFiles, err := fs.Glob(fsys, "openspec/changes/*/tasks.md")
	if err != nil {
		return nil, fmt.Errorf("glob change tasks: %w", err)
	}
	slices.Sort(taskFiles)

	var changes []string
	for _, path := range taskFiles {
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		if codeTasksDone(data) {
			parts := strings.Split(path, "/")
			if len(parts) >= 3 && parts[2] != "archive" {
				changes = append(changes, parts[2])
			}
		}
	}
	return changes, nil
}

func codeTasksDone(data []byte) bool {
	sc := bufio.NewScanner(bytes.NewReader(data))
	inProd := false
	done := 0
	openCode := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "## ") {
			inProd = strings.HasPrefix(line, "## Production")
			continue
		}
		if inProd {
			continue
		}
		if strings.HasPrefix(line, "- [x]") || strings.HasPrefix(line, "- [X]") {
			done++
		} else if strings.HasPrefix(line, "- [ ]") {
			openCode++
		}
	}
	return done > 0 && openCode == 0
}

func collectHeld(fsys fs.FS) (map[string]struct{}, error) {
	held := make(map[string]struct{})

	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if (d.Name() != "." && strings.HasPrefix(d.Name(), ".")) ||
				d.Name() == "node_modules" || d.Name() == "vendor" {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case strings.HasSuffix(path, "_test.go"),
			strings.HasPrefix(path, "web/") && (strings.HasSuffix(path, ".test.ts") || strings.HasSuffix(path, ".test.tsx")):
			return scanGoTest(fsys, path, held)
		case strings.HasPrefix(path, "voice/tests/test_") && strings.HasSuffix(path, ".py"):
			return scanPythonTest(fsys, path, held)
		default:
			return nil
		}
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

func scanPythonTest(fsys fs.FS, path string, held map[string]struct{}) error {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		for _, m := range pyTestFuncRe.FindAllStringSubmatch(line, -1) {
			held[normalize(m[1])] = struct{}{}
		}
		if !strings.Contains(line, "Pipeline") {
			continue
		}
		for _, m := range subtestRe.FindAllStringSubmatch(line, -1) {
			held[normalize(m[1])] = struct{}{}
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
				"#### Scenario: Pipeline: TypeScript comment holds this",
				"#### Scenario: Pipeline: TypeScript subtest holds this",
				"#### Scenario: Pipeline: Python function holds this",
				"#### Scenario: Pipeline: Python comment holds this",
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
		"web/src/App.test.tsx": &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"// Pipeline: TypeScript comment holds this",
				`it('Pipeline_TypeScript_subtest_holds_this', () => {})`,
			}, "\n") + "\n"),
		},
		"voice/tests/test_server.py": &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"# Pipeline: Python comment holds this",
				"def test_pipeline_python_function_holds_this(): pass",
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

func TestCheckSpecs_CompletedChanges(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"openspec/specs/sample/spec.md": &fstest.MapFile{
			Data: []byte("### Requirement: Old rule\n#### Scenario: Pipeline: Removed old scenario\n"),
		},
		"openspec/changes/done-change/tasks.md": &fstest.MapFile{
			Data: []byte("- [x] code task\n"),
		},
		"openspec/changes/done-change/specs/sample/spec.md": &fstest.MapFile{
			Data: []byte("## ADDED Requirements\n#### Scenario: Pipeline: Done change unheld\n\n## REMOVED Requirements\n### Requirement: Old rule\n"),
		},
		"openspec/changes/open-change/tasks.md": &fstest.MapFile{
			Data: []byte("- [x] first\n- [ ] second\n"),
		},
		"openspec/changes/open-change/specs/sample/spec.md": &fstest.MapFile{
			Data: []byte("#### Scenario: Pipeline: Open change ignored\n"),
		},
		"openspec/changes/prod-pending/tasks.md": &fstest.MapFile{
			Data: []byte("- [x] code task\n\n## Production verification\n\n- [ ] prod check\n"),
		},
		"openspec/changes/prod-pending/specs/sample/spec.md": &fstest.MapFile{
			Data: []byte("#### Scenario: Pipeline: Prod pending still checked\n"),
		},
	}

	unheld, duplicates, err := checkSpecs(fsys)
	if err != nil {
		t.Fatalf("checkSpecs: %v", err)
	}
	if len(duplicates) != 0 {
		t.Errorf("checkSpecs duplicates = %v, want empty", duplicates)
	}
	if len(unheld) != 2 ||
		unheld[0].title != "Done change unheld" ||
		unheld[1].title != "Prod pending still checked" {
		t.Errorf("checkSpecs unheld = %+v, want Done change unheld and Prod pending still checked", unheld)
	}
}

func TestCheckSpecs_OpenChangeDuplicates(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"openspec/specs/alpha/spec.md": &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"# alpha",
				"### Requirement: Existing",
				"#### Scenario: Already taken",
				"### Requirement: Updating",
				"#### Scenario: Modified title",
			}, "\n") + "\n"),
		},
		"openspec/changes/open-change/tasks.md": &fstest.MapFile{
			Data: []byte("- [ ] pending code task\n"),
		},
		"openspec/changes/open-change/specs/alpha/spec.md": &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"## MODIFIED Requirements",
				"### Requirement: Updating",
				"#### Scenario: Modified title",
				"## ADDED Requirements",
				"### Requirement: New one",
				"#### Scenario: Already taken",
				"#### Scenario: Twice in delta",
				"#### Scenario: Twice in delta",
			}, "\n") + "\n"),
		},
	}

	unheld, duplicates, err := checkSpecs(fsys)
	if err != nil {
		t.Fatalf("checkSpecs: %v", err)
	}
	if len(unheld) != 0 {
		t.Errorf("checkSpecs unheld = %v, want empty", unheld)
	}
	if len(duplicates) != 2 {
		t.Fatalf("checkSpecs len(duplicates) = %d, want 2 (%v)", len(duplicates), duplicates)
	}
}

package version

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// form is the form of a version: four non-negative decimal integers joined by dots.
var form = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$`)

func TestVersionFileHoldsFourPartsAndANewline(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("read internal/version/VERSION: %v", err)
	}

	text, found := strings.CutSuffix(string(content), "\n")
	if !found || !form.MatchString(text) {
		t.Fatalf("internal/version/VERSION holds %q, want major.minor.patch.fix and one newline", content)
	}
}

func TestVersionIsTheFileWithoutItsNewline(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatal(err)
	}

	if want := strings.TrimSuffix(string(content), "\n"); Version() != want {
		t.Fatalf("Version is %q, want %q", Version(), want)
	}
}

func TestTheVersionHasItsNotes(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join("notes", strings.TrimSuffix(string(content), "\n")+".md")

	notes, err := os.ReadFile(name) //nolint:gosec // G304: the notes file of this package's VERSION.
	if err != nil {
		t.Fatalf("internal/version/%s: %v; every version has its notes", name, err)
	}
	if strings.TrimSpace(string(notes)) == "" {
		t.Fatalf("internal/version/%s is blank; it tells a user what the version brought", name)
	}
}

func TestNoLineOfTheNotesSignsTheEngineInInTheChat(t *testing.T) {
	t.Parallel()
	notes, err := NotesSince("")
	if err != nil {
		t.Fatal(err)
	}

	for line := range strings.Lines(notes[0].Text) {
		if lower := strings.ToLower(line); strings.Contains(lower, "sign") && strings.Contains(lower, "chat") {
			t.Errorf("the notes of %s hold %q; the engine is signed in on the installer's terminal", Version(), line)
		}
	}
}

func TestEveryNotesFileIsNamedByAVersion(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir("notes")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		v, found := strings.CutSuffix(e.Name(), ".md")
		if e.IsDir() || !found || !form.MatchString(v) {
			t.Errorf("internal/version/notes/%s is not named <major>.<minor>.<patch>.<fix>.md", e.Name())
		}
	}
}

func TestNotesSinceGivesTheNotesOfTheCurrentVersion(t *testing.T) {
	t.Parallel()
	notes, err := NotesSince("")
	if err != nil {
		t.Fatal(err)
	}

	if len(notes) != 1 || notes[0].Version != Version() || notes[0].Text == "" {
		t.Fatalf("NotesSince(\"\") returned %+v, want the notes of %s alone", notes, Version())
	}
}

func TestSince(t *testing.T) {
	t.Parallel()
	all := []Note{{"1.2.0.0", "c"}, {"1.0.0.0", "a"}, {"1.10.0.0", "e"}, {"1.1.0.0", "b"}, {"1.3.0.0", "d"}}
	for _, c := range []struct {
		name, current, last string
		want                []Note
	}{
		{"no version greeted", "1.2.0.0", "", []Note{{"1.2.0.0", "c"}}},
		{"the previous version greeted", "1.2.0.0", "1.1.0.0", []Note{{"1.2.0.0", "c"}}},
		{"two versions jumped over", "1.2.0.0", "1.0.0.0", []Note{{"1.1.0.0", "b"}, {"1.2.0.0", "c"}}},
		{"the current version greeted", "1.2.0.0", "1.2.0.0", []Note{{"1.2.0.0", "c"}}},
		{"an older version", "1.1.0.0", "1.2.0.0", []Note{{"1.1.0.0", "b"}}},
		{"parts compared as numbers", "1.10.0.0", "1.2.0.0", []Note{{"1.3.0.0", "d"}, {"1.10.0.0", "e"}}},
		{"a version without notes is absent", "1.3.0.0", "0.9.0.0", []Note{{"1.0.0.0", "a"}, {"1.1.0.0", "b"}, {"1.2.0.0", "c"}, {"1.3.0.0", "d"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := since(all, c.current, c.last)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("since(%s, %s) = %+v, want %+v", c.current, c.last, got, c.want)
			}
		})
	}
}

func TestSinceWithoutTheNotesOfTheCurrentVersion(t *testing.T) {
	t.Parallel()
	if _, err := since([]Note{{"1.0.0.0", "a"}}, "1.1.0.0", ""); err == nil {
		t.Fatal("since returned no error although the current version has no notes")
	}
}

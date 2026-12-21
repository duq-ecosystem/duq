package version_test

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/duq-ecosystem/duq/internal/version"
)

// notes returns the notes of the versions, as files <version>.md.
func notes(versions ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, v := range versions {
		files[v+".md"] = &fstest.MapFile{Data: []byte("note " + v + "\n")}
	}
	return files
}

// note is the note of the version v that notes holds.
func note(v string) version.Note { return version.Note{Version: v, Text: "note " + v} }

func TestTheNotesAfterTheLastGreetedVersionUpToTheCurrentAreGivenInOrder(t *testing.T) {
	t.Parallel()
	all := notes("1.2.0.0", "1.0.0.0", "1.10.0.0", "1.1.0.0", "1.3.0.0")
	for _, c := range []struct {
		name, current, last string
		want                []version.Note
	}{
		{"no version greeted", "1.2.0.0", "", []version.Note{note("1.2.0.0")}},
		{"the previous version greeted", "1.2.0.0", "1.1.0.0", []version.Note{note("1.2.0.0")}},
		{"two versions jumped over", "1.2.0.0", "1.0.0.0", []version.Note{note("1.1.0.0"), note("1.2.0.0")}},
		{"the current version greeted", "1.2.0.0", "1.2.0.0", []version.Note{note("1.2.0.0")}},
		{"an older version", "1.1.0.0", "1.2.0.0", []version.Note{note("1.1.0.0")}},
		{"parts compared as numbers", "1.10.0.0", "1.2.0.0", []version.Note{note("1.3.0.0"), note("1.10.0.0")}},
		{"a version without notes is absent", "1.3.0.0", "0.9.0.0", []version.Note{note("1.0.0.0"), note("1.1.0.0"), note("1.2.0.0"), note("1.3.0.0")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := version.Since(all, c.current, c.last)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Since(%s, %s) = %+v, %v; want %+v", c.current, c.last, got, err, c.want)
			}
		})
	}
}

func TestAVersionOfAWrongFormOrWithoutNotesIsAnError(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		notes         fstest.MapFS
		current, last string
	}{
		"a current version without notes": {notes("1.0.0.0"), "1.1.0.0", ""},
		"a note of three parts":           {notes("1.0.0.0", "1.1.0"), "1.0.0.0", ""},
		"a last version of three parts":   {notes("1.0.0.0"), "1.0.0.0", "0.9.0"},
	} {
		if got, err := version.Since(c.notes, c.current, c.last); err == nil {
			t.Errorf("%s: Since = %+v, want an error", name, got)
		}
	}
}

func TestTheShippedVersionHasItsNote(t *testing.T) {
	t.Parallel()
	got, err := version.NotesSince("")
	if err != nil || len(got) != 1 || got[0].Version != version.Version() {
		t.Errorf("NotesSince() = %+v, %v; want the note of %s", got, err, version.Version())
	}
}

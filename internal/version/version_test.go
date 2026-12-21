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
		{name: "no_version_greeted", current: "1.2.0.0", last: "", want: []version.Note{note("1.2.0.0")}},
		{name: "the_previous_version_greeted", current: "1.2.0.0", last: "1.1.0.0", want: []version.Note{note("1.2.0.0")}},
		{name: "two_versions_jumped_over", current: "1.2.0.0", last: "1.0.0.0", want: []version.Note{note("1.1.0.0"), note("1.2.0.0")}},
		{name: "the_current_version_greeted", current: "1.2.0.0", last: "1.2.0.0", want: []version.Note{note("1.2.0.0")}},
		{name: "an_older_version", current: "1.1.0.0", last: "1.2.0.0", want: []version.Note{note("1.1.0.0")}},
		{name: "parts_compared_as_numbers", current: "1.10.0.0", last: "1.2.0.0", want: []version.Note{note("1.3.0.0"), note("1.10.0.0")}},
		{name: "a_version_without_notes_is_absent", current: "1.3.0.0", last: "0.9.0.0", want: []version.Note{note("1.0.0.0"), note("1.1.0.0"), note("1.2.0.0"), note("1.3.0.0")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := version.Since(all, c.current, c.last)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("Since(%s, %s) = %+v, %v; want %+v, nil", c.current, c.last, got, err, c.want)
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
		"a current version without notes": {notes: notes("1.0.0.0"), current: "1.1.0.0", last: ""},
		"a note of three parts":           {notes: notes("1.0.0.0", "1.1.0"), current: "1.0.0.0", last: ""},
		"a last version of three parts":   {notes: notes("1.0.0.0"), current: "1.0.0.0", last: "0.9.0"},
	} {
		if got, err := version.Since(c.notes, c.current, c.last); err == nil {
			t.Errorf("%s: Since(%s, %s) = %+v, nil; want an error", name, c.current, c.last, got)
		}
	}
}

func TestTheShippedVersionHasItsNote(t *testing.T) {
	t.Parallel()
	got, err := version.NotesSince("")
	if err != nil || len(got) != 1 || got[0].Version != version.Version() {
		t.Errorf("NotesSince(\"\") = %+v, %v; want the note of %s alone, nil", got, err, version.Version())
	}
}

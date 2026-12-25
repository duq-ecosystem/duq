package version

import (
	"reflect"
	"testing"
	"testing/fstest"
)

// notesOf returns the notes of the versions, as files <version>.md.
func notesOf(versions ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, v := range versions {
		files[v+".md"] = &fstest.MapFile{Data: []byte("note " + v + "\n")}
	}
	return files
}

// note is the note of the version v that notesOf holds.
func note(v string) Note { return Note{Version: v, Text: "note " + v} }

// Pipeline: The notes since a version are the newer ones, oldest first.
func TestTheNotesAfterTheLastGreetedVersionUpToTheCurrentAreGivenInOrder(t *testing.T) {
	t.Parallel()
	all := notesOf("1.2.0.0", "1.0.0.0", "1.10.0.0", "1.1.0.0", "1.3.0.0")
	for _, c := range []struct {
		name, current, last string
		want                []Note
	}{
		// Pipeline: A journal without a greeted version gets the current notes.
		{name: "no_version_greeted", current: "1.2.0.0", last: "", want: []Note{note("1.2.0.0")}},
		{name: "the_previous_version_greeted", current: "1.2.0.0", last: "1.1.0.0", want: []Note{note("1.2.0.0")}},
		// Pipeline: Versions jumped over are told oldest first.
		{name: "two_versions_jumped_over", current: "1.2.0.0", last: "1.0.0.0", want: []Note{note("1.1.0.0"), note("1.2.0.0")}},
		{name: "the_current_version_greeted", current: "1.2.0.0", last: "1.2.0.0", want: []Note{note("1.2.0.0")}},
		// Pipeline: An older version gets its own notes.
		{name: "an_older_version", current: "1.1.0.0", last: "1.2.0.0", want: []Note{note("1.1.0.0")}},
		{name: "parts_compared_as_numbers", current: "1.10.0.0", last: "1.2.0.0", want: []Note{note("1.3.0.0"), note("1.10.0.0")}},
		{name: "a_version_without_notes_is_absent", current: "1.3.0.0", last: "0.9.0.0", want: []Note{note("1.0.0.0"), note("1.1.0.0"), note("1.2.0.0"), note("1.3.0.0")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := Since(all, c.current, c.last)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("Since(%s, %s) = %+v, %v; want %+v, nil", c.current, c.last, got, err, c.want)
			}
		})
	}
}

// Pipeline: A version of three parts fails the tests.
func TestAVersionOfAWrongFormOrWithoutNotesIsAnError(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		notes               fstest.MapFS
		current, last, want string
	}{
		// Pipeline: A version without its notes fails the tests.
		"a current version without notes": {notes: notesOf("1.0.0.0"), current: "1.1.0.0", last: "", want: "version 1.1.0.0 has no notes"},
		// Pipeline: A file of notes not named by a version fails the tests.
		"a note of three parts":         {notes: notesOf("1.0.0.0", "1.1.0"), current: "1.0.0.0", last: "", want: `version "1.1.0" is not major.minor.patch.fix`},
		"a last version of three parts": {notes: notesOf("1.0.0.0"), current: "1.0.0.0", last: "0.9.0", want: `version "0.9.0" is not major.minor.patch.fix`},
	} {
		if got, err := Since(c.notes, c.current, c.last); err == nil || err.Error() != c.want {
			t.Errorf("%s: Since(%s, %s) = %+v, %v; want %q", name, c.current, c.last, got, err, c.want)
		}
	}
}

func TestTheShippedVersionHasItsNote(t *testing.T) {
	t.Parallel()
	got, err := NotesSince("")
	if err != nil || len(got) != 1 || got[0].Version != Version() {
		t.Errorf("NotesSince(\"\") = %+v, %v; want the note of %s alone, nil", got, err, Version())
	}
}

func TestDisplayFormatsEdgeBuildMetadata(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, ver, rev, edge, want string
	}{
		{name: "release_build", ver: "0.5.12.0", rev: "2ed3d103abcdef", edge: "", want: "0.5.12.0"},
		{name: "edge_build_full_sha", ver: "0.5.11.1", rev: "2ed3d103abcdef0123456789", edge: "true", want: "0.5.11.1+2ed3d103"},
		{name: "edge_build_short_sha", ver: "0.5.11.1", rev: "abc", edge: "true", want: "0.5.11.1+abc"},
		{name: "edge_build_empty_rev", ver: "0.5.11.1", rev: "", edge: "true", want: "0.5.11.1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := display(c.ver, c.rev, c.edge); got != c.want {
				t.Errorf("display(%q, %q, %q) = %q; want %q", c.ver, c.rev, c.edge, got, c.want)
			}
		})
	}
}

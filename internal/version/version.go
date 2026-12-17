// Package version holds the build revision of the programs, the version of the source, and what each version brought.
package version

import (
	"cmp"
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

// Revision is the commit the programs were built from. The build sets it with
// -ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=<revision>"; it has no default.
var Revision string //nolint:gochecknoglobals // The linker sets it; a constant cannot be set by -X.

//go:embed VERSION
var file string

//go:embed notes
var notes embed.FS

// Version is the version of the source, the text of the file VERSION without its newline.
var Version = strings.TrimSuffix(file, "\n") //nolint:gochecknoglobals // Derived once from the embedded file.

// Note is what one version brought, told to a user.
type Note struct {
	Version string
	Text    string
}

// NotesSince returns the notes of every version after last up to Version, oldest first. With last empty, or with no
// version after last up to Version, it returns the note of Version alone.
func NotesSince(last string) ([]Note, error) {
	names, err := fs.Glob(notes, "notes/*")
	if err != nil {
		return nil, err
	}
	all := make([]Note, 0, len(names))
	for _, name := range names {
		text, err := fs.ReadFile(notes, name)
		if err != nil {
			return nil, err
		}
		v := strings.TrimSuffix(strings.TrimPrefix(name, "notes/"), ".md")
		all = append(all, Note{Version: v, Text: strings.TrimSuffix(string(text), "\n")})
	}
	return since(all, Version, last)
}

// since keeps the notes of the versions greater than last and not greater than current, ordered by version; when last
// is empty or none is kept, the note of current alone. A version that is not of four parts, or a current version
// without a note, is an error.
func since(all []Note, current, last string) ([]Note, error) {
	byVersion := map[string]Note{}
	parsed := map[string][4]int{}
	for _, n := range all {
		parts, err := parse(n.Version)
		if err != nil {
			return nil, err
		}
		byVersion[n.Version], parsed[n.Version] = n, parts
	}
	own, ok := byVersion[current]
	if !ok {
		return nil, fmt.Errorf("version %s has no notes", current)
	}
	if last == "" {
		return []Note{own}, nil
	}
	after, err := parse(last)
	if err != nil {
		return nil, err
	}
	upTo := parsed[current]
	var kept []Note
	for _, n := range all {
		if p := parsed[n.Version]; compare(p, after) > 0 && compare(p, upTo) <= 0 {
			kept = append(kept, n)
		}
	}
	if len(kept) == 0 {
		return []Note{own}, nil
	}
	slices.SortFunc(kept, func(a, b Note) int { return compare(parsed[a.Version], parsed[b.Version]) })
	return kept, nil
}

// parse returns the four parts of the version.
func parse(v string) ([4]int, error) {
	var parts [4]int
	fields := strings.Split(v, ".")
	if len(fields) != len(parts) {
		return parts, fmt.Errorf("version %q is not major.minor.patch.fix", v)
	}
	for i, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 {
			return parts, fmt.Errorf("version %q is not major.minor.patch.fix", v)
		}
		parts[i] = n
	}
	return parts, nil
}

// compare orders two versions part by part, major first.
func compare(a, b [4]int) int {
	for i := range a {
		if c := cmp.Compare(a[i], b[i]); c != 0 {
			return c
		}
	}
	return 0
}

// Package version holds the build revision of the programs, the version of the source, and what each version brought.
package version

import (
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

// Version returns the version of the source, the text of the file VERSION without its newline.
func Version() string {
	return strings.TrimSuffix(file, "\n")
}

// Note is what one version brought, told to a user.
type Note struct {
	Version string
	Text    string
}

// NotesSince returns the notes of every version after last up to Version, oldest first. With last empty, or with no
// version after last up to Version, it returns the note of Version alone.
func NotesSince(last string) ([]Note, error) {
	shipped, err := fs.Sub(notes, "notes")
	if err != nil {
		return nil, err
	}
	return Since(shipped, Version(), last)
}

// Since returns, of the notes <version>.md in the directory dir, those of the versions greater than last and not
// greater than current, ordered by version; when last is empty or none is kept, the note of current alone. A version
// that is not of four parts, or a current version without a note, is an error.
func Since(dir fs.FS, current, last string) ([]Note, error) {
	all, err := read(dir)
	if err != nil {
		return nil, err
	}
	byVersion := map[string]Note{}
	parsed := map[string][]int{}
	for _, n := range all {
		parts, err := parse(n.Version)
		if err != nil {
			return nil, err
		}
		byVersion[n.Version], parsed[n.Version] = n, parts[:]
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
		if p := parsed[n.Version]; slices.Compare(p, after[:]) > 0 && slices.Compare(p, upTo) <= 0 {
			kept = append(kept, n)
		}
	}
	if len(kept) == 0 {
		return []Note{own}, nil
	}
	slices.SortFunc(kept, func(a, b Note) int { return slices.Compare(parsed[a.Version], parsed[b.Version]) })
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

// read returns the notes <version>.md of the directory dir, in the order of their names.
func read(dir fs.FS) ([]Note, error) {
	names, err := fs.Glob(dir, "*.md")
	if err != nil {
		return nil, err
	}
	all := make([]Note, 0, len(names))
	for _, name := range names {
		text, err := fs.ReadFile(dir, name)
		if err != nil {
			return nil, err
		}
		all = append(all, Note{Version: strings.TrimSuffix(name, ".md"), Text: strings.TrimSuffix(string(text), "\n")})
	}
	return all, nil
}

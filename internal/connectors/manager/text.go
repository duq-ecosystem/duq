package manager

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// serverLine returns the line of a server in a search.
func serverLine(name, title, description string, key bool) string {
	line := name + " — " + title + ": " + description
	if key {
		line += " (needs a key)"
	}
	return line
}

// title returns the title of the registry entry e, or its name when it has none.
func title(e connectors.Entry) string {
	if e.Title == "" {
		return e.Name
	}
	return e.Title
}

// notConnected returns the answer about the connector name that is not kept.
func notConnected(name string) string {
	return "No MCP server is connected as " + name + "."
}

// names returns the names joined by commas, or none when there is none.
func names(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}

// toolCount returns the number of tools with its noun: "1 tool", or "<n> tools" for every other number.
func toolCount(n int) string {
	if n == 1 {
		return "1 tool"
	}
	return strconv.Itoa(n) + " tools"
}

// states returns the states of a tool as "asks, free or off".
func states() string {
	names := make([]string, 0, len(connectors.States()))
	for _, s := range connectors.States() {
		names = append(names, string(s))
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}

// said is a text of Duq in pieces: Duq's own words, and words of a server, of the registry or of an authorization
// server, which a text of the end of a sign-in quotes.
type said []piece

// piece is a piece of a text: Duq's own words, or theirs.
type piece struct {
	text   string
	theirs bool
}

// ours and theirs are a piece of Duq's own words and a piece of the words of a server, the registry or an authorization
// server.
func ours(text string) piece   { return piece{text: text} }
func theirs(text string) piece { return piece{text: text, theirs: true} }

// plain returns the text with every piece as it is.
func (s said) plain() string {
	var b strings.Builder
	for _, p := range s {
		b.WriteString(p.text)
	}
	return b.String()
}

// framed returns the text with their words quoted in Go's form, each in a frame of its own, in at most limit bytes: a
// longer text keeps Duq's words whole, cuts their words, the latest first, at a whole character before they are
// quoted, and ends with the length of the whole.
func (s said) framed(limit int) string {
	whole, fixed := 0, 0
	for _, p := range s {
		if p.theirs {
			whole, fixed = whole+len(strconv.Quote(p.text)), fixed+2
		} else {
			whole, fixed = whole+len(p.text), fixed+len(p.text)
		}
	}
	room, mark := whole, ""
	if whole > limit {
		mark = fmt.Sprintf("… (cut: the text was %d bytes)", whole)
		room = limit - fixed - len(mark)
	}
	var b strings.Builder
	for _, p := range s {
		if !p.theirs {
			b.WriteString(p.text)
			continue
		}
		end := 0
		for end < len(p.text) {
			_, size := utf8.DecodeRuneInString(p.text[end:])
			quoted := len(strconv.Quote(p.text[end:end+size])) - 2
			if quoted > room {
				break
			}
			room, end = room-quoted, end+size
		}
		b.WriteString(strconv.Quote(p.text[:end]))
	}
	return b.String() + mark
}

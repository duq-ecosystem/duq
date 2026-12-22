package telegram

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
)

// fence opens and closes a fenced code block of Markdown at the start of a line.
const fence = "```"

// fences reads the fenced code blocks of a Markdown text line by line. It is the one reader of a fence: the cut, the
// line breaks and a draft ask it.
type fences struct {
	// inside is whether the lines taken end inside a block, and opening the line that opened it.
	inside  bool
	opening string
}

// take takes the next line and reports whether it is a line of a fenced code block: a fence, or a line between two.
func (f *fences) take(line string) bool {
	if !strings.HasPrefix(line, fence) {
		return f.inside
	}
	f.inside, f.opening = !f.inside, line
	return true
}

// units returns s in UTF-16 code units, the units Telegram measures a text in.
func units(s string) []uint16 {
	return utf16.Encode([]rune(s))
}

// decode returns the text of UTF-16 code units u.
func decode(u []uint16) string {
	return string(utf16.Decode(u))
}

// cutMark ends the mark of a text shown in part, after the name of the text: how many of its characters are left out.
const cutMark = " cut to fit one message; characters not shown: %d"

// fit returns text as one message shows it within room UTF-16 code units, and the mark of its cut. A text that fits is
// returned whole with no mark. Of any other the beginning is returned, up to the room that mark leaves, whose own room
// is taken first, never cut inside a surrogate pair, with mark saying how many characters are not shown.
func fit(text string, room int, mark string) (shown, cut string) {
	u := units(text)
	if len(u) <= room {
		return text, ""
	}
	end := whole(u, max(room-len(units(fmt.Sprintf(mark, len(u)))), 0))
	return decode(u[:end]), fmt.Sprintf(mark, len(utf16.Decode(u[end:])))
}

// cutMarkdown returns the parts of text, Markdown, of at most richLimit UTF-16 code units each, one empty part for an
// empty text. A cut falls after the last line break inside the limit; when there is none, at the limit, never inside a
// surrogate pair. A part that a cut ends inside a fenced code block ends with a line of the fence, and the next part
// begins with the block's opening line, or with the fence alone when that line is longer than half of richLimit; the
// room for those lines is taken from richLimit.
func cutMarkdown(text string) []string {
	u := units(text)
	closing := len("\n" + fence)
	var parts []string
	var reopen []uint16
	for start := 0; ; {
		room := richLimit - len(reopen)
		end := cutAt(u, start, room)
		opening, inside := openBlock(u, end)
		if inside && end < len(u) {
			end = cutAt(u, start, room-closing)
			opening, inside = openBlock(u, end)
		}
		part := slices.Concat(reopen, u[start:end])
		if end == len(u) {
			return append(parts, decode(part))
		}
		reopen = nil
		if inside {
			if part[len(part)-1] != '\n' {
				part = append(part, '\n')
			}
			part = append(part, units(fence)...)
			if len(opening) > richLimit/2 {
				opening = units(fence)
			}
			reopen = slices.Concat(opening, []uint16{'\n'})
		}
		parts = append(parts, decode(part))
		start = end
	}
}

// cutAt returns where the part of units from start ends within room: the end of units when they fit, else after the
// last line break inside room, else at room, one unit earlier when that would fall inside a surrogate pair.
func cutAt(units []uint16, start, room int) int {
	if len(units)-start <= room {
		return len(units)
	}
	end := start + room
	for end > start && units[end-1] != '\n' {
		end--
	}
	if end > start {
		return end
	}
	return whole(units, start+room)
}

// whole returns end, or one unit earlier when end falls inside a surrogate pair of units.
func whole(units []uint16, end int) int {
	if end > 0 && utf16.IsSurrogate(rune(units[end-1])) && units[end-1] < 0xdc00 {
		return end - 1
	}
	return end
}

// openBlock returns the opening line of the fenced code block that the lines of u which begin before end end inside,
// and whether they end inside one.
func openBlock(u []uint16, end int) (opening []uint16, inside bool) {
	for end > 0 && end < len(u) && u[end-1] != '\n' {
		end++
	}
	var f fences
	for line := range strings.SplitSeq(decode(u[:end]), "\n") {
		f.take(line)
	}
	return units(f.opening), f.inside
}

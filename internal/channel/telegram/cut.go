package telegram

import (
	"slices"
	"unicode/utf16"
)

// fence opens and closes a fenced code block of Markdown at the start of a line.
const fence = "```"

// units returns s in UTF-16 code units, the units Telegram measures a text in.
func units(s string) []uint16 {
	return utf16.Encode([]rune(s))
}

// decode returns the text of UTF-16 code units u.
func decode(u []uint16) string {
	return string(utf16.Decode(u))
}

// cutText returns the parts of text of at most limit UTF-16 code units each, none for an empty text. A cut falls after
// the last line break inside the limit; when there is none, at the limit, never inside a surrogate pair.
func cutText(text string, limit int) []string {
	u := units(text)
	var parts []string
	for start := 0; start < len(u); {
		end := cutAt(u, start, limit)
		parts = append(parts, decode(u[start:end]))
		start = end
	}
	return parts
}

// cutMarkdown returns the parts of text, Markdown, cut as cutText cuts, one empty part for an empty text. A part that a
// cut ends inside a fenced code block ends with a line of the fence, and the next part begins with the block's opening
// line, or with the fence alone when that line leaves no room in the limit; the room for those lines is taken from the
// limit.
func cutMarkdown(text string, limit int) []string {
	u := units(text)
	closing := len("\n" + fence)
	var parts []string
	var reopen []uint16
	for start := 0; ; {
		room := limit - len(reopen)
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
			if len(opening)+1+closing >= limit {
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

// openBlock returns the opening line of the fenced code block that the units before end are inside, and whether they
// are: whether an odd number of the lines that begin before end begin with the fence.
func openBlock(units []uint16, end int) (opening []uint16, inside bool) {
	for start := range end {
		if start > 0 && units[start-1] != '\n' {
			continue
		}
		if decode(units[start:min(start+len(fence), len(units))]) != fence {
			continue
		}
		inside = !inside
		stop := len(units)
		if i := slices.Index(units[start:], '\n'); i >= 0 {
			stop = start + i
		}
		opening = units[start:stop]
	}
	return opening, inside
}

package telegram

import (
	"slices"
	"unicode/utf16"
)

// fence opens and closes a fenced code block of Markdown at the start of a line.
const fence = "```"

// cut returns the parts of text of at most limit UTF-16 code units each. A cut falls after the last line break inside
// the limit; when there is none, at the limit, never inside a surrogate pair. When fenced, a part that a cut ends inside
// a fenced code block ends with a line of the fence, and the next part begins with the block's opening line; the room
// for those lines, a line break and the fence, is taken from the limit.
func cut(text string, limit int, fenced bool) []string {
	units := utf16.Encode([]rune(text))
	var parts []string
	var reopen []uint16
	for start := 0; ; {
		room := limit - len(reopen)
		end := cutAt(units, start, room)
		opening, inside := openBlock(units, end)
		if fenced && inside && end < len(units) {
			end = cutAt(units, start, room-len("\n"+fence))
			opening, inside = openBlock(units, end)
		}
		part := slices.Concat(reopen, units[start:end])
		if end == len(units) {
			return append(parts, string(utf16.Decode(part)))
		}
		reopen = nil
		if fenced && inside {
			if part[len(part)-1] != '\n' {
				part = append(part, '\n')
			}
			part = append(part, utf16.Encode([]rune(fence))...)
			reopen = slices.Concat(opening, []uint16{'\n'})
		}
		parts = append(parts, string(utf16.Decode(part)))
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
		if string(utf16.Decode(units[start:min(start+len(fence), len(units))])) != fence {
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

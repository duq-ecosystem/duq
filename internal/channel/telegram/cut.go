package telegram

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
)

// fences reads the fenced code blocks of a Markdown text line by line, by the rule of CommonMark
// (https://spec.commonmark.org/0.31.2/#fenced-code-blocks) for a block that is inside no list item and no quotation.
// It is the one reader of a fence: the cut, the line breaks and a draft ask it.
type fences struct {
	// opening is the line that opened the block the lines taken end inside, and fence the fence of that line; both
	// are empty outside a block.
	opening, fence string
}

// take takes the next line and reports whether it is a line of a fenced code block: the line that opens one, a line
// inside it, or the line that closes it. A block is opened by a fence, one of backticks only when no backtick follows
// it on its line, and closed by a fence of the same character, at least as long, with only white space after it.
func (f *fences) take(line string) bool {
	fence, rest := fenceOf(line)
	switch {
	case f.fence == "" && (fence == "" || fence[0] == '`' && strings.Contains(rest, "`")):
		return false
	case f.fence == "":
		f.opening, f.fence = line, fence
	case strings.HasPrefix(fence, f.fence) && strings.Trim(rest, " \t") == "":
		f.opening, f.fence = "", ""
	}
	return true
}

// fenceOf returns the fence line begins with, at least three backticks or at least three tildes after at most three
// spaces, and the rest of the line; nothing for a line that begins with no fence.
func fenceOf(line string) (fence, rest string) {
	text := strings.TrimLeft(line, " ")
	run := len(text) - len(strings.TrimLeft(text, "`"))
	if run == 0 {
		run = len(text) - len(strings.TrimLeft(text, "~"))
	}
	if len(line)-len(text) > 3 || run < 3 {
		return "", ""
	}
	return text[:run], text[run:]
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
// surrogate pair. A part that a cut ends inside a fenced code block ends with a line of the block's fence, and the
// next part begins with the block's opening line, or with the fence alone when that line is longer than half of
// richLimit; the room for those lines is taken from richLimit.
func cutMarkdown(text string) []string {
	u := units(text)
	var parts []string
	var reopen []uint16
	for start := 0; ; {
		room := richLimit - len(reopen)
		end := cutAt(u, start, room)
		block := openBlock(u, end)
		for closing := 0; end < len(u) && closing < len(block.fence); block = openBlock(u, end) {
			closing = len(block.fence)
			end = cutAt(u, start, room-len("\n")-closing)
		}
		part := slices.Concat(reopen, u[start:end])
		if end == len(u) {
			return append(parts, decode(part))
		}
		reopen = nil
		if block.fence != "" {
			if part[len(part)-1] != '\n' {
				part = append(part, '\n')
			}
			part = append(part, units(block.fence)...)
			if len(units(block.opening)) > richLimit/2 {
				block.opening = block.fence
			}
			reopen = units(block.opening + "\n")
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

// openBlock returns the fenced code block that the lines of u which begin before end end inside, the one a cut at end
// carries into the next part; no block when they end outside one, or inside one whose fence is longer than a quarter
// of richLimit: a part begins and ends with the fence, and so long a one leaves little or no room for the lines.
func openBlock(u []uint16, end int) fences {
	for end > 0 && end < len(u) && u[end-1] != '\n' {
		end++
	}
	var f fences
	for line := range strings.SplitSeq(decode(u[:end]), "\n") {
		f.take(line)
	}
	if len(f.fence) > richLimit/4 {
		return fences{}
	}
	return f
}

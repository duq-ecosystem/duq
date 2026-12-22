// Package said is a text of Duq in pieces: Duq's own words, and the words of anything outside Duq, which the text
// quotes, each in a frame of its own, so that no line break or bracket of them can pose as a line of Duq.
package said

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Text is a text of Duq in pieces.
type Text []Piece

// Piece is a piece of a text: Duq's own words, or theirs.
type Piece struct {
	text   string
	theirs bool
}

// Ours is a piece of Duq's own words.
func Ours(text string) Piece { return Piece{text: text} }

// Theirs is a piece of words Duq did not write.
func Theirs(text string) Piece { return Piece{text: text, theirs: true} }

// Plain returns the text with every piece as it is.
func (s Text) Plain() string {
	var b strings.Builder
	for _, p := range s {
		b.WriteString(p.text)
	}
	return b.String()
}

// Framed returns the text with their words quoted in Go's form, each in a frame of its own.
func (s Text) Framed() string { return s.FramedWithin(math.MaxInt) }

// FramedWithin returns the framed text in at most limit bytes: a longer text keeps Duq's words whole, cuts their
// words, the latest first, at a whole character before they are quoted, and ends with the length of the whole.
func (s Text) FramedWithin(limit int) string {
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

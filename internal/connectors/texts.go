package connectors

import (
	"strings"
	"unicode"
)

// shownLength is the most characters of a text of a server or of the registry Duq shows in a line.
const shownLength = 200

// shown returns a text of a server or of the registry as Duq shows it to the owner: its first line, without the runes
// of the Unicode categories Cc, Cf, Zl and Zp, cut at shownLength characters.
func shown(text string) string {
	first, _, _ := strings.Cut(text, "\n")
	return cut(strings.Map(func(r rune) rune {
		if !plainRune(r) {
			return -1
		}
		return r
	}, first), shownLength)
}

// cut returns s cut at n characters.
func cut(s string, n int) string {
	if runes := []rune(s); len(runes) > n {
		return string(runes[:n])
	}
	return s
}

// plain reports whether the text holds no rune of the Unicode categories Cc, Cf, Zl and Zp, so that it is shown as it
// is.
func plain(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return !plainRune(r) })
}

// plainRune reports whether the rune r is of none of the Unicode categories Cc, Cf, Zl and Zp: a control, a format
// character, a line separator or a paragraph separator.
func plainRune(r rune) bool {
	return !unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

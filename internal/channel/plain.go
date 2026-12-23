package channel

import (
	"regexp"
	"strings"
)

// marks matches a character that writes a mark of Markdown, as CommonMark, GitHub and Telegram
// (https://core.telegram.org/bots/api#rich-markdown-style) know it: the backslash, the backtick and the tilde of code
// and of a fence, the marks of emphasis, of marked text, of a spoiler and of a formula, the brackets of a link, of
// media and of a footnote, the pipe of a table, and what opens a block at the start of a line: a heading, a quotation,
// a list, the full stop or the bracket after a list's number. A backslash before one makes it the character it is
// (https://spec.commonmark.org/0.31.2/#backslash-escapes).
var marks = regexp.MustCompile("[\\\\`~*_=|$\\[\\]#>+.)-]")

// indent matches the white space a line begins with, which Markdown drops or takes for code.
var indent = regexp.MustCompile(`(?m)^[ \t]+`)

// Plain returns the Markdown that shows text, which is not Markdown, as it is written: every mark escaped, what
// opens HTML, which Markdown may hold, as its entity, since Telegram shows the backslash put before '<', and each line
// indented by spaces that do not break. Every text of Duq that no model wrote is sent through it.
func Plain(text string) string {
	entities := strings.NewReplacer("&", "&amp;", "<", "&lt;")
	return indent.ReplaceAllStringFunc(entities.Replace(marks.ReplaceAllString(text, `\$0`)), func(blank string) string {
		return strings.Repeat("\u00a0", len(blank))
	})
}

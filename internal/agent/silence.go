package agent

import (
	"strings"
	"unicode"
)

// silence is the marker the model answers with, alone, to send its owner no message. Its rule is OpenClaw's
// (NO_REPLY, docs.openclaw.ai/concepts/messages).
const silence = "NO_REPLY"

// marker reports whether the line is the marker in any letter case with only white space around it. The last line of
// an unfinished answer is the marker also while it is no more than a beginning of it.
func marker(line string, unfinished bool) bool {
	line = strings.TrimSpace(line)
	return strings.EqualFold(line, silence) || unfinished && len(line) < len(silence) && strings.EqualFold(line, silence[:len(line)])
}

// visible returns what the owner sees of the model's answer, finished or still being written, and whether there is
// anything to see. It is the one place that decides it: the last non-blank line, when it is the marker, is left out
// with the white space before it; then the first non-blank line, when it is the marker, is left out with the blank
// lines before it; what is left is unchanged, and nothing is seen of white space alone. Any other marker is text.
func visible(answer string, unfinished bool) (string, bool) {
	body := strings.TrimRightFunc(answer, unicode.IsSpace)
	if last := strings.LastIndexAny(body, "\r\n") + 1; marker(body[last:], unfinished) {
		answer = strings.TrimRightFunc(body[:last], unicode.IsSpace)
	}
	if first, rest, _ := strings.Cut(strings.TrimLeftFunc(answer, unicode.IsSpace), "\n"); marker(first, false) {
		answer = rest
	}
	if strings.TrimSpace(answer) == "" {
		return "", false
	}
	return answer, true
}

// shown returns the text the owner is sent for the model's finished answer, and whether anything is sent.
func shown(answer string) (string, bool) {
	return visible(answer, false)
}

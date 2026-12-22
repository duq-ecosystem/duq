package agent

import (
	"regexp"
	"strings"
	"unicode"
)

// silence is the marker the model answers with, alone, to send its owner no message. Its rule is OpenClaw's
// (NO_REPLY, docs.openclaw.ai/concepts/messages).
const silence = "NO_REPLY"

// trailingSilence matches a last line that is the marker, with the line break before it.
var trailingSilence = regexp.MustCompile(`[\r\n]\s*(?i:` + regexp.QuoteMeta(silence) + `)\s*$`)

// held reports whether an answer being written may still be the marker alone, so that none of it may be shown yet:
// without its leading white space it is empty, a beginning of the marker in any letter case, or the marker with white
// space after it. The rule is OpenClaw's (src/auto-reply/reply/streaming-directives.ts).
func held(answer string) bool {
	written := strings.ToUpper(strings.TrimLeftFunc(answer, unicode.IsSpace))
	return strings.HasPrefix(silence, written) || strings.TrimSpace(written) == silence
}

// shown returns the text the owner is sent for the model's answer, and whether anything is sent. An answer that is
// empty, white space or the marker, in any letter case and with white space around it, sends nothing. Otherwise a
// first line that is the marker is removed and the rest sent unchanged; failing that, a last line that is the marker
// is removed. Any other marker is text.
func shown(answer string) (string, bool) {
	if trimmed := strings.TrimSpace(answer); trimmed == "" || strings.EqualFold(trimmed, silence) {
		return "", false
	}
	if first, rest, ok := strings.Cut(answer, "\n"); ok && strings.EqualFold(first, silence) {
		return rest, true
	}
	return trailingSilence.ReplaceAllString(answer, ""), true
}

package agent

import (
	"regexp"
	"strings"
)

// silence is the marker the model answers with, alone, to send its owner no message. Its rule is OpenClaw's
// (NO_REPLY, docs.openclaw.ai/concepts/messages).
const silence = "NO_REPLY"

// trailingSilence matches a last line that is the marker, with the line break before it.
var trailingSilence = regexp.MustCompile(`[\r\n]\s*(?i:` + regexp.QuoteMeta(silence) + `)\s*$`)

// shown returns the text the owner is sent for the model's answer, and whether anything is sent. An answer that is the
// marker, in any letter case and with white space around it, sends nothing. Otherwise a first line that is the marker
// is removed and the rest sent unchanged; failing that, a last line that is the marker is removed. Any other marker is
// text.
func shown(answer string) (string, bool) {
	if strings.EqualFold(strings.TrimSpace(answer), silence) {
		return "", false
	}
	if len(answer) > len(silence) && strings.EqualFold(answer[:len(silence)], silence) && answer[len(silence)] == '\n' {
		return answer[len(silence)+1:], true
	}
	return trailingSilence.ReplaceAllString(answer, ""), true
}

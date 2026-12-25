package agent

import "strings"

// silence is the marker the model answers with, alone, to send its owner no message. Its rule is OpenClaw's
// (NO_REPLY, docs.openclaw.ai/concepts/messages), but for a line that is the marker, which the owner never sees.
const silence = "NO_REPLY"

// marker reports whether the line is the marker in any letter case with only white space around it. The last line of
// an unfinished answer is the marker also while it is no more than a beginning of it.
func marker(line string, unfinished bool) bool {
	line = strings.TrimSpace(line)
	return strings.EqualFold(line, silence) || unfinished && len(line) < len(silence) && strings.EqualFold(line, silence[:len(line)])
}

// Visible returns what the owner sees of a finished model answer and whether anything is spoken or shown.
func Visible(answer string) (string, bool) {
	return visible(answer, false)
}

// visible returns what the owner sees of the model's answer, finished or still being written, and whether there is
// anything to see. It is the one place that decides it: every line that is the marker is left out, wherever it
// stands, and the rest is seen without the white space around it; an answer without such a line is seen as the model
// wrote it, and nothing is seen of white space alone. A marker with other text on its line is text.
func visible(answer string, unfinished bool) (string, bool) {
	var kept []string
	lines := strings.Split(answer, "\n")
	for i, line := range lines {
		if !marker(line, unfinished && i == len(lines)-1) {
			kept = append(kept, line)
		}
	}
	if len(kept) < len(lines) {
		answer = strings.TrimSpace(strings.Join(kept, "\n"))
	}
	if strings.TrimSpace(answer) == "" {
		return "", false
	}
	return answer, true
}

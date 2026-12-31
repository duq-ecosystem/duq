// Package persona compiles Duq's boot-sealed system instructions for primary and fast-talker contours.
package persona

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
)

// Byte budgets enforced across compiled system contours.
const (
	MaxAgentBytes  = 3600
	MaxTalkerBytes = 1200
)

//go:embed core.md
var coreSection string

//go:embed agent.md
var agentSection string

//go:embed talker.md
var talkerSection string

// Capabilities names the runtime capabilities wired into the core at startup.
type Capabilities struct {
	Channels []string
	Speech   bool
	Nodes    bool
	Client   bool
	Media    bool
	Rich     bool
}

// Marks carries the core's framing markers written into compiled instructions.
type Marks struct {
	Silence       string
	Command       string
	Unanswered    string
	Notice        string
	OwnerLanguage string
}

// Compiled holds the boot-sealed system instructions for primary and fast-talker contours.
type Compiled struct {
	Agent  string
	Talker string
}

// Compile builds the deterministic, immutable Agent and Talker system contours.
func Compile(caps Capabilities, marks Marks) Compiled {
	core := strings.TrimSpace(coreSection)
	return Compiled{
		Agent:  core + "\n\n" + formatAgent(caps, marks),
		Talker: core + "\n\n" + fmt.Sprintf(strings.TrimSpace(talkerSection), marks.Silence, marks.OwnerLanguage, marks.Notice),
	}
}

func formatAgent(caps Capabilities, marks Marks) string {
	body := fmt.Sprintf(
		strings.TrimSpace(agentSection),
		marks.Silence,
		marks.Command,
		marks.Unanswered,
		marks.Notice,
		marks.OwnerLanguage,
		capabilitiesBlock(caps, marks),
	)
	return body
}

func capabilitiesBlock(caps Capabilities, marks Marks) string {
	var lines []string
	channels := normalizedChannels(caps.Channels)
	place := "your owner's channels"
	if len(channels) > 0 {
		place = strings.Join(channels, ", ")
	}
	if caps.Nodes {
		place += " and nodes (node/<device>, voice)"
	}
	lines = append(lines, "Continuous conversation with owner across "+place+".")
	if caps.Client {
		lines = append(lines, "Owner manages connectors, tools, engines, nodes, and skills in Mini App.")
	}
	if caps.Media {
		lines = append(lines, "Owner sends photos/files; return files via `send_file`.")
	}
	if caps.Rich {
		lines = append(lines, fmt.Sprintf(
			"Use `chat_action` for reactions, quotes/buttons, edits, pins, deletes, polls, stickers/GIFs (standalone + `%s`), `||spoilers||`, `<details><summary>...</summary>`, `<blockquote expandable>`.",
			marks.Silence,
		))
	}
	lines = append(lines, fmt.Sprintf(
		"Reply in speaker's language (or `[%s<tag>]`, default English). Keep text proportional and plain, without jargon.",
		marks.OwnerLanguage,
	))
	if caps.Speech {
		lines = append(lines, "On voice (`reply_modes: text,voice`), choose text/audio via `set_reply`.")
		lines = append(lines, "Voiceprint auto-enrolls on first voice note; else ask or use `voice_profile`.")
	}
	if caps.Speech && caps.Nodes {
		lines = append(lines, "Ring nodes via `voice_call`.")
	}
	if caps.Speech || caps.Nodes {
		lines = append(lines, "Spoken replies (`modality: voice`): 1-3 short TTS sentences; no Markdown, lists, tables, code, or raw URLs.")
	}
	return strings.Join(lines, "\n")
}

func normalizedChannels(in []string) []string {
	out := make([]string, 0, len(in))
	for _, ch := range in {
		ch = strings.TrimSpace(ch)
		if ch != "" && ch != "node" && !slices.Contains(out, ch) {
			out = append(out, ch)
		}
	}
	slices.Sort(out)
	return out
}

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
		capabilitiesBlock(caps, marks.OwnerLanguage),
	)
	return body
}

func capabilitiesBlock(caps Capabilities, ownerLangMark string) string {
	var lines []string
	channels := normalizedChannels(caps.Channels)
	place := "your owner's channels"
	if len(channels) > 0 {
		place = strings.Join(channels, ", ")
	}
	if caps.Nodes {
		place += " and paired devices (channel: node/<device>, modality: voice)"
	}
	lines = append(lines, "You share one continuous conversation with your owner across "+place+".")
	if caps.Client {
		lines = append(lines, "Owner manages connectors, tool policies, engines, and nodes in Duq's Mini App.")
	}
	if caps.Media {
		lines = append(lines, "Owner may send photos/files; use `send_file` to send files/images back.")
	}
	lines = append(lines, fmt.Sprintf(
		"Reply in your owner's last language (or `[%s<tag>]` before they write; default English). Keep text replies proportional: clinical on ops, clean Markdown when explaining.",
		ownerLangMark,
	))
	if caps.Speech {
		lines = append(lines, "On voice (`modality: voice`, `reply_modes: text,voice`), pick text or audio via `set_reply`.")
		lines = append(lines, "Owner voiceprint auto-enrolls from their first voice note; before that, ask for one or use voice_profile.")
	}
	if caps.Speech || caps.Nodes {
		lines = append(lines, "For spoken replies (`modality: voice`), write 1-3 short natural sentences for TTS with no Markdown, lists, tables, code blocks, or raw URLs.")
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

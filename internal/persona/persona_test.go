package persona_test

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/persona"
)

func sampleMarks() persona.Marks {
	return persona.Marks{
		Silence:       "NO_REPLY",
		Command:       "command /",
		Unanswered:    "unanswered approval for",
		Notice:        "notice",
		OwnerLanguage: "owner language: ",
	}
}

// Pipeline: Persona compiler produces deterministic bounded Agent and Talker contours
func TestPipelinePersonaCompilerProducesDeterministicBoundedAgentAndTalkerContours(t *testing.T) {
	t.Parallel()

	caps := persona.Capabilities{
		Channels: []string{"telegram", "slack"},
		Speech:   true,
		Nodes:    true,
		Client:   true,
		Media:    true,
		Rich:     true,
	}
	first := persona.Compile(caps, sampleMarks())
	second := persona.Compile(persona.Capabilities{
		Channels: []string{"slack", "telegram"},
		Speech:   true,
		Nodes:    true,
		Client:   true,
		Media:    true,
		Rich:     true,
	}, sampleMarks())

	if first != second {
		t.Fatalf("Compile output differs across channel ordering:\nfirst=%q\nsecond=%q", first, second)
	}
	t.Logf("len(Compiled.Agent)=%d len(Compiled.Talker)=%d", len(first.Agent), len(first.Talker))
	if len(first.Agent) == 0 || len(first.Agent) > persona.MaxAgentBytes {
		t.Errorf("len(Compiled.Agent) = %d; want 1..%d", len(first.Agent), persona.MaxAgentBytes)
	}
	if len(first.Talker) == 0 || len(first.Talker) > persona.MaxTalkerBytes {
		t.Errorf("len(Compiled.Talker) = %d; want 1..%d", len(first.Talker), persona.MaxTalkerBytes)
	}
	if len(first.Talker) >= len(first.Agent) {
		t.Errorf("len(Compiled.Talker) = %d >= len(Compiled.Agent) = %d; want strictly smaller", len(first.Talker), len(first.Agent))
	}
	if !strings.Contains(first.Agent, "chat_action") {
		t.Errorf("Compiled.Agent missing chat_action instruction when Rich is enabled:\n%s", first.Agent)
	}
	for _, out := range []string{first.Agent, first.Talker} {
		if strings.Contains(out, "%!") || strings.Contains(out, "\n\n\n") {
			t.Errorf("compiled contour contains formatting artifact or triple newline:\n%s", out)
		}
	}
}

// Pipeline: Unwired capabilities emit zero dead instructions in compiled persona
func TestPipelineUnwiredCapabilitiesEmitZeroDeadInstructionsInCompiledPersona(t *testing.T) {
	t.Parallel()

	c := persona.Compile(persona.Capabilities{
		Channels: []string{"telegram"},
		Speech:   false,
		Nodes:    false,
		Client:   false,
		Media:    false,
		Rich:     false,
	}, sampleMarks())

	if !strings.Contains(c.Agent, "telegram") {
		t.Errorf("Compiled.Agent = %q; want wired channel telegram named", c.Agent)
	}
	for _, dead := range []string{"set_reply", "reply_modes", "voice_profile", "voice_call", "node/", "Mini App", "send_file", "chat_action"} {
		if strings.Contains(c.Agent, dead) {
			t.Errorf("Compiled.Agent mentions unwired capability token %q:\n%s", dead, c.Agent)
		}
	}
}

// Pipeline: Compiled contours state Truth and Will axes without mascot or vendor disclaimers.
func TestPipelineCompiledContoursStateTruthAndWillAxesWithoutMascotOrVendorDisclaimers(t *testing.T) {
	t.Parallel()

	marks := sampleMarks()
	c := persona.Compile(persona.Capabilities{
		Channels: []string{"telegram"},
		Speech:   true,
		Nodes:    true,
		Client:   true,
		Media:    true,
	}, marks)

	for name, text := range map[string]string{"Agent": c.Agent, "Talker": c.Talker} {
		for _, want := range []string{
			"Duq",
			marks.Silence,
			"premise",
			"first sentence",
			"override",
		} {
			if !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
				t.Errorf("%s missing required behavioral invariant %q:\n%s", name, want, text)
			}
		}
		for _, forbidden := range []string{"quack", "feathers", "*smiles*", "*quacks*"} {
			if strings.Contains(strings.ToLower(text), forbidden) {
				t.Errorf("%s contains mascot/roleplay token %q:\n%s", name, forbidden, text)
			}
		}
	}

	for _, wantAgent := range []string{
		"read-only",
		"browser_tabs",
		`op="close"`,
		"pre-existing tabs",
		"ui_task",
		marks.Command,
		marks.Unanswered,
		marks.Notice,
		marks.OwnerLanguage,
		"set_reply",
		"Mini App",
		"skills in Mini App",
		"skill_list",
		"skill_read",
		"skill_save",
		"skill_delete",
		"on owner request",
		"Solve -> Verify -> Distill",
		"trigger_create",
	} {
		if !strings.Contains(c.Agent, wantAgent) {
			t.Errorf("Compiled.Agent missing %q:\n%s", wantAgent, c.Agent)
		}
	}

	for _, wantTalker := range []string{
		"journal",
		"ui_task",
		"ask_agent",
		"[interrupted mid-speech]",
		"speaking longer when asked",
		"Markdown",
		"first person",
		"undivided Duq",
	} {
		if !strings.Contains(c.Talker, wantTalker) {
			t.Errorf("Compiled.Talker missing %q:\n%s", wantTalker, c.Talker)
		}
	}
}

// Pipeline: Compiled Agent persona documents observation protocol within MaxAgentBytes
func TestPipelineCompiledAgentPersonaDocumentsObservationProtocolWithinMaxAgentBytes(t *testing.T) {
	t.Parallel()

	marks := sampleMarks()
	c := persona.Compile(persona.Capabilities{
		Channels: []string{"telegram", "slack"},
		Speech:   true,
		Nodes:    true,
		Client:   true,
		Media:    true,
		Rich:     true,
	}, marks)

	if len(c.Agent) > persona.MaxAgentBytes {
		t.Fatalf("len(Compiled.Agent) = %d > MaxAgentBytes (%d)", len(c.Agent), persona.MaxAgentBytes)
	}
	protoIdx := strings.Index(c.Agent, "# Protocol")
	if protoIdx < 0 {
		t.Fatalf("Compiled.Agent missing # Protocol section:\n%s", c.Agent)
	}
	protocol := c.Agent[protoIdx:]
	for _, want := range []string{
		"[observation: ...]",
		"telemetry",
		"[session: ...]",
		"[unaddressed]",
		"manage_chats",
		"[owner location: ...]",
		"owner_location",
		marks.Silence,
	} {
		if !strings.Contains(protocol, want) {
			t.Errorf("# Protocol missing %q:\n%s", want, protocol)
		}
	}
}

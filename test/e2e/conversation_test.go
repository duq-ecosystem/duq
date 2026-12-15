package e2e

import (
	"slices"
	"testing"
)

func TestSecondMessageWaitsForTheFirst(t *testing.T) {
	w := running(t)
	held := w.hold("a")
	w.send("!hold a")
	release := held()
	w.send("second")
	w.core.waitFor("input received")
	w.core.waitFor("input received")
	if prompts := w.prompts(); !slices.Equal(prompts, []string{"!hold a"}) {
		t.Fatalf("the engine double has received %q, want only %q", prompts, "!hold a")
	}
	release()
	w.expect("echo: !hold a", "echo: second")
}

func TestSecondTurnSeesTheFirst(t *testing.T) {
	w := running(t)
	w.send("one")
	w.send("two")
	w.send("!history")
	w.expect("echo: one", "echo: two", "echo: one|two")
}

func TestConversationContinuesAfterACoreRestart(t *testing.T) {
	w := running(t)
	w.send("one")
	w.expect("echo: one")
	w.core.stop()
	w.startCore()
	w.send("!history")
	w.expect("echo: one")
}

func TestConversationSurvivesALostRuntimeSession(t *testing.T) {
	w := running(t)
	w.send("one")
	w.expect("echo: one")
	w.core.stop()
	w.forgetSessions()
	w.startCore()
	w.send("!history")
	w.expect("echo: one")
}

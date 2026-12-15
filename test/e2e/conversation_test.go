package e2e

import (
	"slices"
	"testing"
)

func TestSecondMessageWaitsForTheFirst(t *testing.T) {
	w := running(t)
	thoughts := w.watchThoughts()
	release := w.hold("a")
	w.send("!hold a")
	w.awaitThought(thoughts, "thinking: !hold a")
	w.send("!history")
	w.core.waitFor("turn stored")
	w.core.waitFor("turn stored")
	if prompts := w.prompts(); !slices.Equal(prompts, []string{"!hold a"}) {
		t.Fatalf("the engine double has received %q, want only %q", prompts, "!hold a")
	}
	release()
	w.expect("echo: !hold a", "echo: !hold a")
}

func TestSecondTurnSeesTheFirst(t *testing.T) {
	w := running(t)
	w.send("one")
	w.send("two")
	w.send("!history")
	w.expect("echo: one", "echo: two", "echo: one|two")
}

func TestConversationContinuesAfterANodeRestart(t *testing.T) {
	w := running(t)
	w.send("one")
	w.expect("echo: one")
	w.node.stop()
	w.startNode()
	w.send("!history")
	w.expect("echo: one")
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

func TestLostSessionIsReplaced(t *testing.T) {
	w := running(t)
	w.send("one")
	w.expect("echo: one")
	w.forgetSessions()
	w.node.stop()
	w.startNode()
	w.send("two")
	w.send("!history")
	w.expect("Turn failed: the conversation was lost; the next message starts a new one.", "echo: ")
}

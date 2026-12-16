package e2e

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// compacting returns a running world whose core has the context limit 1000 and keeps the latest keep turns.
func compacting(t *testing.T, keep int) *world {
	t.Helper()
	w := newWorld(t)
	w.coreEnv = withEnv(w.coreEnv, "DUQ_CONTEXT_LIMIT", ptr("1000"))
	w.coreEnv = withEnv(w.coreEnv, "DUQ_CONTEXT_KEEP_TURNS", ptr(strconv.Itoa(keep)))
	w.startCore()
	w.expect(greeting)
	return w
}

// say sends each text once the answer to the text before it has been delivered, and returns the answers.
func (w *world) say(texts ...string) []string {
	w.t.Helper()
	var answers []string
	for _, text := range texts {
		w.send(text)
		answers = append(answers, w.next())
		w.core.waitFor("answer delivered")
	}
	return answers
}

// ofType returns the rows of the type, by ascending seq.
func ofType(rows []row, eventType string) []row {
	var out []row
	for _, r := range rows {
		if r.Type == eventType {
			out = append(out, r)
		}
	}
	return out
}

// ofTurn returns the rows of the turn whose input.received has the seq, by ascending seq.
func ofTurn(rows []row, seq int64) []row {
	var out []row
	for _, r := range rows {
		if r.Seq == seq || r.Turn != nil && *r.Turn == seq {
			out = append(out, r)
		}
	}
	return out
}

// assertCompactions checks that the journal holds n context.compacted.
func (w *world) assertCompactions(n int) {
	w.t.Helper()
	if got := len(ofType(w.events(), "context.compacted")); got != n {
		w.t.Fatalf("the journal holds %d context.compacted, want %d", got, n)
	}
}

func TestContextUnderTheLimitIsNotCompacted(t *testing.T) {
	w := compacting(t, 1)
	w.say("one", "two")
	w.assertCompactions(0)
}

func TestContextOverTheLimitIsCompacted(t *testing.T) {
	w := compacting(t, 1)
	answers := w.say("one", "!usage 2000", "!summary")
	if want := "echo: summary: one"; answers[2] != want {
		t.Errorf("the third answer is %q, want %q", answers[2], want)
	}
	rows := w.events()
	third := ofType(rows, "input.received")[2].Seq
	want := []string{"input.received", "turn.started", "context.compacted", "model.replied", "turn.finished", "answer.delivered"}
	if got := types(ofTurn(rows, third)); !slices.Equal(got, want) {
		t.Errorf("the events of the third turn are %q, want %q", got, want)
	}
}

func TestCompactionWithNothingOlderSummarisesEveryEarlierTurn(t *testing.T) {
	w := compacting(t, 5)
	answers := w.say("!usage 2000", "!summary")
	if want := "echo: summary: !usage 2000"; answers[1] != want {
		t.Errorf("the second answer is %q, want %q", answers[1], want)
	}
}

func TestCompactionEventHoldsTheSummary(t *testing.T) {
	w := compacting(t, 1)
	w.say("one", "!usage 2000", "two")
	rows := w.events()
	inputs := ofType(rows, "input.received")
	compacted := ofType(rows, "context.compacted")
	if len(compacted) != 1 {
		t.Fatalf("the journal holds %d context.compacted, want 1", len(compacted))
	}
	c := compacted[0]
	assertJSON(t, "the summary", field(t, c, "summary"), `"summary: one"`)
	assertJSON(t, "through", field(t, c, "through"), strconv.FormatInt(inputs[0].Seq, 10))
	assertJSON(t, "the usage", field(t, c, "usage"), `{"input_tokens":100,"output_tokens":10}`)
	if c.Turn == nil || *c.Turn != inputs[2].Seq {
		t.Errorf("context.compacted has the turn %v, want %d", c.Turn, inputs[2].Seq)
	}
}

func TestModelGetsTheLatestTurnsWordForWord(t *testing.T) {
	w := compacting(t, 1)
	w.say("one", "!usage 2000", "!summary")
	w.send("!history")
	w.expect("echo: !usage 2000|!summary")
}

func TestSummarisedMessagesStayInTheJournal(t *testing.T) {
	w := compacting(t, 1)
	w.say("one", "!usage 2000", "!summary")
	w.assertCompactions(1)
	rows := w.events()
	if n := len(ofType(rows, "input.received")); n != 3 {
		t.Errorf("the journal holds %d input.received, want 3", n)
	}
	if n := len(ofType(rows, "model.replied")); n != 3 {
		t.Errorf("the journal holds %d model.replied, want 3", n)
	}
}

func TestCompactedConversationSurvivesARestart(t *testing.T) {
	w := compacting(t, 1)
	w.say("one", "!usage 2000", "two")
	w.core.stop()
	w.startCore()
	w.send("!summary")
	w.expect("echo: summary: one")
}

func TestSecondCompactionSummarisesThePreviousSummary(t *testing.T) {
	w := compacting(t, 1)
	w.say("one", "!usage 2000", "two", "!usage 2000")
	w.send("!summary")
	w.expect("echo: summary: summary: one|!usage 2000|two")
}

func TestFailedCompactionFailsTheTurn(t *testing.T) {
	w := compacting(t, 1)
	w.say("!unsummarisable", "!usage 2000")
	if answer := w.say("hello")[0]; !strings.HasPrefix(answer, "Turn failed: context compaction failed: ") {
		t.Errorf("the answer is %q, want one that starts with %q", answer, "Turn failed: context compaction failed: ")
	}
	w.assertCompactions(0)
	rows := w.events()
	third := ofType(rows, "input.received")[2].Seq
	if replied := ofType(ofTurn(rows, third), "model.replied"); len(replied) != 0 {
		t.Errorf("the third turn has %d model.replied, want none", len(replied))
	}
}

func TestEmptySummaryFailsTheTurn(t *testing.T) {
	w := compacting(t, 1)
	w.say("!blank", "!usage 2000")
	w.send("hello")
	w.expect("Turn failed: context compaction failed: the engine returned no text.")
}

package agent

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

// connectorCalls records the calls of the connectors' commands and answers each with its command and words.
type connectorCalls struct {
	mu    sync.Mutex
	calls []string
}

func (c *connectorCalls) run(_ context.Context, command string, words []string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	call := strings.Join(append([]string{command}, words...), " ")
	c.calls = append(c.calls, call)
	return "ran " + call, nil
}

func (c *connectorCalls) Calls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}

// newConnectorCore returns the agent of the owner of paired whose one channel is ch and whose connectors' commands
// calls records, and its journal.
func newConnectorCore(t *testing.T, calls *connectorCalls, ch channel.Channel) (*Agent, *journaltest.Journal) {
	t.Helper()
	j := journaltest.New()
	return newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Connectors: calls.run, Channels: []channel.Channel{ch}}), j
}

func TestTheConnectorCommandsAreAnsweredByTheCoreAndLeaveTheJournal(t *testing.T) {
	t.Parallel()
	calls := &connectorCalls{}
	ch := &plainChannel{name: "telegram"}
	a, j := newConnectorCore(t, calls, ch)

	for i, m := range []struct{ text, command string }{
		{"/connect", "connect"},
		{"/connectors a x free", "connectors"},
		{"/key a b", "key"},
	} {
		in := channel.Inbound{ID: string(rune('1' + i)), Sender: owner, Address: owner, Text: m.text, Command: m.command}
		if err := a.accept(t.Context(), ch, in); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{"connect", "connectors a x free", "key a b"}
	if got := calls.Calls(); !slices.Equal(got, want) {
		t.Fatalf("the connectors were called with %q, want %q", got, want)
	}
	wantSent := []sentText{{owner, "ran connect"}, {owner, "ran connectors a x free"}, {owner, "ran key a b"}}
	if got := ch.Sent(); !slices.Equal(got, wantSent) {
		t.Fatalf("the owner is sent %q, want %q", sentTexts(got), sentTexts(wantSent))
	}
	if events, err := j.Read(t.Context(), 0); err != nil || len(events) != 0 {
		t.Fatalf("the journal holds %+v, %v; want nothing", events, err)
	}
}

func TestAStrangerConnectsNothing(t *testing.T) {
	t.Parallel()
	calls := &connectorCalls{}
	ch := &plainChannel{name: "telegram"}
	a, _ := newConnectorCore(t, calls, ch)

	in := channel.Inbound{ID: "1", Sender: "13", Address: "13", Text: "/connect https://example.org/mcp", Command: "connect"}
	if err := a.accept(t.Context(), ch, in); err != nil {
		t.Fatal(err)
	}

	if got := ch.Sent(); !slices.Equal(got, []sentText{{"13", stranger}}) {
		t.Fatalf("the stranger is sent %q, want the stranger's reply", sentTexts(got))
	}
	if got := calls.Calls(); len(got) != 0 {
		t.Fatalf("the connectors were called with %q, want nothing", got)
	}
}

func TestTheOwnerIsToldATextInTheDefaultChannel(t *testing.T) {
	t.Parallel()
	ch := &approvalChannel{plainChannel: plainChannel{name: "telegram"}}
	a := newAgent(t, Parts{Journal: journaltest.New(), Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Connectors: (&connectorCalls{}).run, Channels: []channel.Channel{ch}})
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	err := a.Tell(t.Context(), "Srv is signed in.")

	if want := []sentText{{owner, "Srv is signed in."}}; err != nil || !slices.Equal(ch.Sent(), want) {
		t.Fatalf("Tell returned %v and sent %q, want %q", err, sentTexts(ch.Sent()), sentTexts(want))
	}
}

func TestAFailedTellKeepsTheTextOutOfItsError(t *testing.T) {
	t.Parallel()
	ch := newRefusingChannel()
	a := newAgent(t, Parts{Journal: journaltest.New(), Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Connectors: (&connectorCalls{}).run, Channels: []channel.Channel{ch}})
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	err := a.Tell(t.Context(), "Sign in at the link.")

	if err == nil || strings.Contains(err.Error(), "Sign in at the link.") {
		t.Fatalf("Tell returned %v, want an error without the text", err)
	}
}

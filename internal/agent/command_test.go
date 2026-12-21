package agent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

// probe is the command named probe: it records the words of every call and answers each with reply, or fails with
// err.
type probe struct {
	reply command.Reply
	err   error
	mu    sync.Mutex
	calls [][]string
	ids   []string
}

func (*probe) Name() string { return "probe" }

func (p *probe) Run(ctx context.Context, call command.Call) error {
	p.mu.Lock()
	p.calls = append(p.calls, call.Words)
	p.ids = append(p.ids, call.ID)
	p.mu.Unlock()
	if p.err != nil {
		return p.err
	}
	return call.Reply(ctx, p.reply)
}

// Calls returns the words of every call, in order.
func (p *probe) Calls() [][]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.calls)
}

// IDs returns the identifier of every call, in order.
func (p *probe) IDs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.ids)
}

// newProbeCore returns the agent of the owner of paired whose one channel is ch and whose one command is p, and its
// journal.
func newProbeCore(t *testing.T, p *probe, ch channel.Channel) (*Agent, *journaltest.Journal) {
	t.Helper()
	j := journaltest.New()
	return newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current,
		DefaultChannel: ch.Name(), Commands: []command.Command{p}, Channels: []channel.Channel{ch}}), j
}

// sentTexts returns the texts of sent, in order.
func sentTexts(sent []sentText) []string {
	out := make([]string, 0, len(sent))
	for _, s := range sent {
		out = append(out, s.text)
	}
	return out
}

func TestPipelineTheAgentRunsACommandItWasGiven(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "probed"}}
	ch := &plainChannel{name: "example"}
	a, j := newProbeCore(t, p, ch)

	in := channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/probe one two", Command: "probe"}
	if err := a.intake.accept(t.Context(), ch, in); err != nil {
		t.Fatal(err)
	}

	if got, ids := p.Calls(), p.IDs(); len(got) != 1 || !slices.Equal(got[0], []string{"one", "two"}) ||
		!slices.Equal(ids, []string{"example:7"}) {
		t.Errorf("probe ran with %q as %q, want once with one and two as example:7", got, ids)
	}
	if got, want := ch.Sent(), []sentText{{owner, "probed"}}; !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want %q", sentTexts(got), sentTexts(want))
	}
	if got := types(t, j); len(got) != 0 {
		t.Errorf("the journal holds %v, want nothing", got)
	}
}

func TestPipelineAPressOnAChoiceRunsItsCommand(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "probed"}}
	ch := &plainChannel{name: "example"}
	a, _ := newProbeCore(t, p, ch)

	in := channel.Inbound{ID: "7", Sender: owner, Address: owner, Choice: &channel.ChoicePress{ID: "probe:one"}}
	if err := a.intake.accept(t.Context(), ch, in); err != nil {
		t.Fatal(err)
	}

	if got := p.Calls(); len(got) != 1 || !slices.Equal(got[0], []string{"one"}) {
		t.Errorf("probe ran with %q, want once with one", got)
	}
}

func TestPipelineAStrangersPressRunsNothing(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "probed"}}
	ch := &plainChannel{name: "example"}
	a, j := newProbeCore(t, p, ch)

	in := channel.Inbound{ID: "7", Sender: "41", Address: "41", Choice: &channel.ChoicePress{ID: "probe:one"}}
	if err := a.intake.accept(t.Context(), ch, in); err != nil {
		t.Fatal(err)
	}

	if got := p.Calls(); len(got) != 0 {
		t.Errorf("probe ran with %q, want not run", got)
	}
	if sent := ch.Sent(); len(sent) != 0 {
		t.Errorf("sent %q, want nothing", sentTexts(sent))
	}
	if got := types(t, j); len(got) != 0 {
		t.Errorf("the journal holds %v, want nothing", got)
	}
}

func TestAPressOnAChoiceOfNoCommandIsIgnored(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "probed"}}
	ch := &plainChannel{name: "example"}
	a, j := newProbeCore(t, p, ch)

	for _, id := range []string{"other:1", "probe"} {
		in := channel.Inbound{ID: "7", Sender: owner, Address: owner, Choice: &channel.ChoicePress{ID: id}}
		if err := a.intake.accept(t.Context(), ch, in); err != nil {
			t.Errorf("accept of the press %q returned %v, want nil", id, err)
		}
	}

	if got := p.Calls(); len(got) != 0 {
		t.Errorf("probe ran with %q, want not run", got)
	}
	if sent := ch.Sent(); len(sent) != 0 {
		t.Errorf("sent %q, want nothing", sentTexts(sent))
	}
	if got := types(t, j); len(got) != 0 {
		t.Errorf("the journal holds %v, want nothing", got)
	}
}

func TestAStrangersCommandGetsTheStrangersReply(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "probed"}}
	ch := &plainChannel{name: "example"}
	a, _ := newProbeCore(t, p, ch)

	in := channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "/probe one", Command: "probe"}
	if err := a.intake.accept(t.Context(), ch, in); err != nil {
		t.Fatal(err)
	}

	if got, want := ch.Sent(), []sentText{{address: "41", text: stranger}}; !slices.Equal(got, want) {
		t.Errorf("the stranger is sent %q, want the stranger's reply", sentTexts(got))
	}
	if got := p.Calls(); len(got) != 0 {
		t.Errorf("probe ran with %q, want not run", got)
	}
}

func TestAMessageWithAnotherCommandEntersTheJournal(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "probed"}}
	ch := &plainChannel{name: "example"}
	a, j := newProbeCore(t, p, ch)

	in := channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/start", Command: "start"}
	if err := a.intake.accept(t.Context(), ch, in); err != nil {
		t.Fatal(err)
	}

	if got := types(t, j); !slices.Equal(got, []string{inputReceived}) {
		t.Errorf("the journal holds %v, want the input", got)
	}
	if got := p.Calls(); len(got) != 0 {
		t.Errorf("probe ran with %q, want not run", got)
	}
}

func TestTheErrorOfACommandNamesTheMessageAndTheCommand(t *testing.T) {
	t.Parallel()
	p := &probe{err: errors.New("boom")}
	ch := &plainChannel{name: "example"}
	a, _ := newProbeCore(t, p, ch)

	err := a.intake.accept(t.Context(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/probe", Command: "probe"})

	if err == nil || err.Error() != "message example:7: /probe: boom" {
		t.Fatalf("accept returned %v, want message example:7: /probe: boom", err)
	}
}

func TestAReplyWithoutChoicesInAChannelWithoutChoicesGetsItsPlainLine(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "Probe: one", Choices: []command.Choice{{Argument: "two", Label: "Two"}},
		Plain: "Other: /probe two"}}
	ch := &plainChannel{name: "example"}
	a, _ := newProbeCore(t, p, ch)

	if err := a.intake.accept(t.Context(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/probe", Command: "probe"}); err != nil {
		t.Fatal(err)
	}

	want := []sentText{{address: owner, text: "Probe: one\nOther: /probe two"}}
	if got := ch.Sent(); !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want %q", sentTexts(got), sentTexts(want))
	}
}

// shownChoices records one channel.Choices.SendChoices call.
type shownChoices struct {
	address string
	text    string
	choices []channel.Choice
}

// choiceChannel implements channel.Channel and channel.Choices.
type choiceChannel struct {
	plainChannel
	mu    sync.Mutex
	shown []shownChoices
}

func (c *choiceChannel) SendChoices(_ context.Context, address, text string, choices []channel.Choice) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.shown = append(c.shown, shownChoices{address: address, text: text, choices: choices})
	return nil
}

func (c *choiceChannel) Shown() []shownChoices {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.shown)
}

func TestAReplyWithChoicesInAChannelWithChoicesGetsAButtonForEach(t *testing.T) {
	t.Parallel()
	p := &probe{reply: command.Reply{Text: "Probe: one",
		Choices: []command.Choice{{Argument: "two", Label: "Two"}, {Argument: "three", Label: "Three"}},
		Plain:   "Other: /probe two, /probe three"}}
	ch := &choiceChannel{plainChannel: plainChannel{name: "example"}}
	a, _ := newProbeCore(t, p, ch)

	if err := a.intake.accept(t.Context(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/probe", Command: "probe"}); err != nil {
		t.Fatal(err)
	}

	shown := ch.Shown()
	want := []channel.Choice{{ID: "probe:two", Label: "Two"}, {ID: "probe:three", Label: "Three"}}
	if len(shown) != 1 || shown[0].address != owner || shown[0].text != "Probe: one" || !slices.Equal(shown[0].choices, want) {
		t.Errorf("the owner is shown %+v, want Probe: one with the choices %+v", shown, want)
	}
	if sent := ch.Sent(); len(sent) != 0 {
		t.Errorf("the owner is sent %q, want only the message with the choices", sentTexts(sent))
	}
}

func TestPipelineTwoCommandsOfOneNameAreRefused(t *testing.T) {
	t.Parallel()
	p := allParts(t, &plainChannel{name: "example"})
	p.Commands = []command.Command{&probe{}, &probe{}}

	a, err := New(p)

	if a != nil || err == nil || !strings.Contains(err.Error(), `"probe"`) {
		t.Fatalf("New returned %v, %v; want no agent and an error that names probe", a, err)
	}
}

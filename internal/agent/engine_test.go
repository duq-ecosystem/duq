package agent

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

// serverNode is the name of the node the engines of these tests switch through.
const serverNode = "server"

// switchingNode is the node of a core: the nodes in memory, and the request identifiers the core asked them with.
type switchingNode struct {
	*nodestest.Memory
	mu       sync.Mutex
	requests []string
}

// engines returns the engines of a core on native that switch through the node serverNode of n.
func (n *switchingNode) engines() Engines {
	return Engines{
		Current: "native",
		Names:   []string{"antigravity", "claude", "native"},
		Switch: func(ctx context.Context, requestID, engine string) error {
			n.mu.Lock()
			n.requests = append(n.requests, requestID)
			n.mu.Unlock()
			return n.SwitchEngine(ctx, serverNode, requestID, engine)
		},
	}
}

// Requests returns the request identifiers the core asked the node with, in order.
func (n *switchingNode) Requests() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.requests)
}

// newEngineCore returns the agent of the owner of paired on native whose one channel is ch and whose node is n.
func newEngineCore(t *testing.T, n *switchingNode, ch channel.Channel) (*Agent, *journaltest.Journal) {
	t.Helper()
	j := journaltest.New()
	return newAgent(t, Parts{Journal: j, Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Engines: n.engines(), Channels: []channel.Channel{ch}}), j
}

// sentTexts returns the texts of sent, in order.
func sentTexts(sent []sentText) []string {
	out := make([]string, 0, len(sent))
	for _, s := range sent {
		out = append(out, s.text)
	}
	return out
}

func TestAChannelWithoutButtonsGetsTheCommandsAsText(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	ch := &plainChannel{name: "telegram"}
	a, _ := newEngineCore(t, n, ch)

	if err := a.accept(t.Context(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/engine", Command: "engine"}); err != nil {
		t.Fatal(err)
	}
	want := []sentText{{address: owner, text: "Engine: native\nSwitch: /engine antigravity, /engine claude"}}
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

func TestAChannelWithButtonsGetsAButtonForEveryOtherEngine(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	ch := &choiceChannel{plainChannel: plainChannel{name: "telegram"}}
	a, _ := newEngineCore(t, n, ch)

	if err := a.accept(t.Context(), ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/engine", Command: "engine"}); err != nil {
		t.Fatal(err)
	}
	shown := ch.Shown()
	want := []channel.Choice{{ID: "engine:antigravity", Label: "antigravity"}, {ID: "engine:claude", Label: "claude"}}
	if len(shown) != 1 || shown[0].address != owner || shown[0].text != "Engine: native" ||
		!slices.Equal(shown[0].choices, want) {
		t.Errorf("the owner is shown %+v, want Engine: native with the choices %+v", shown, want)
	}
	if sent := ch.Sent(); len(sent) != 0 {
		t.Errorf("the owner is sent %q, want only the message with the choices", sentTexts(sent))
	}
}

// assertNodeNotAsked checks that the core asked the node nothing.
func assertNodeNotAsked(t *testing.T, n *switchingNode) {
	t.Helper()
	if requests := n.Requests(); len(requests) != 0 {
		t.Errorf("the node is asked %q, want nothing", requests)
	}
}

func TestTheEngineTheCoreRunsOnIsAnsweredWithoutTheNode(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	ch := &plainChannel{name: "telegram"}
	a, _ := newEngineCore(t, n, ch)

	for _, m := range []channel.Inbound{
		{ID: "7", Sender: owner, Address: owner, Text: "/engine native", Command: "engine"},
		{ID: "8", Sender: owner, Address: owner, Choice: &channel.ChoicePress{ID: "engine:native"}},
	} {
		if err := a.accept(t.Context(), ch, m); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"Engine: native", "Engine: native"}
	if got := sentTexts(ch.Sent()); !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want %q", got, want)
	}
	assertNodeNotAsked(t, n)
}

// switchToClaude has the owner send /engine claude to a and returns the error of accept.
func switchToClaude(ctx context.Context, a *Agent, ch channel.Channel) error {
	return a.accept(ctx, ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/engine claude", Command: "engine"})
}

func TestTheNodesErrorIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	n.Fail(serverNode, "boom")
	ch := &plainChannel{name: "telegram"}
	a, _ := newEngineCore(t, n, ch)

	if err := switchToClaude(t.Context(), a, ch); err != nil {
		t.Fatal(err)
	}
	want := []string{"Switching the engine to claude.", "Engine not switched: boom"}
	if got := sentTexts(ch.Sent()); !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want %q", got, want)
	}
	if requests, switched := n.Requests(), n.Switched(serverNode); !slices.Equal(requests, []string{"telegram:7"}) ||
		!slices.Equal(switched, []string{"claude"}) {
		t.Errorf("the node is asked %q to switch to %q, want telegram:7 and claude", requests, switched)
	}
}

func TestANodeThatIsNotConnectedIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	ch := &plainChannel{name: "telegram"}
	a, _ := newEngineCore(t, n, ch)

	if err := switchToClaude(t.Context(), a, ch); err != nil {
		t.Fatal(err)
	}
	want := []string{"Switching the engine to claude.", "Engine not switched: node not connected"}
	if got := sentTexts(ch.Sent()); !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want %q", got, want)
	}
}

func TestASwitchThatDidNotRestartTheCoreIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	n.Hold(serverNode, "R")
	ch := &plainChannel{name: "telegram"}
	a, _ := newEngineCore(t, n, ch)

	if err := switchToClaude(t.Context(), a, ch); err != nil {
		t.Fatal(err)
	}
	want := []string{"Switching the engine to claude.", "Engine not switched: the stack was not started again."}
	if got := sentTexts(ch.Sent()); !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want %q", got, want)
	}
}

func TestASwitchCutShortByTheEndOfTheCoreStaysUnconfirmed(t *testing.T) {
	t.Parallel()
	ch := &plainChannel{name: "telegram"}
	asked := make(chan struct{})
	engines := Engines{Current: "native", Names: []string{"antigravity", "claude", "native"},
		Switch: func(ctx context.Context, _, _ string) error {
			close(asked)
			<-ctx.Done()
			return ctx.Err()
		}}
	a := newAgent(t, Parts{Journal: journaltest.New(), Identity: paired(t), Limits: Limits{Tokens: 100}, Version: current, DefaultChannel: ch.Name(), Engines: engines, Channels: []channel.Channel{ch}})
	ctx, cancel := context.WithCancel(t.Context())
	accepted := make(chan error, 1)

	go func() { accepted <- switchToClaude(ctx, a, ch) }()
	<-asked
	cancel()

	if err := <-accepted; err == nil {
		t.Error("accept returned nil, want an error that leaves the message unconfirmed")
	}
	if got, want := sentTexts(ch.Sent()), []string{"Switching the engine to claude."}; !slices.Equal(got, want) {
		t.Errorf("the owner is sent %q, want %q", got, want)
	}
}

func TestTheEngineCommandLeavesTheJournalAsItWas(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	ch := &plainChannel{name: "telegram"}
	a, j := newEngineCore(t, n, ch)

	for _, m := range []channel.Inbound{
		{ID: "7", Sender: owner, Address: owner, Text: "/engine", Command: "engine"},
		{ID: "8", Sender: owner, Address: owner, Text: "/engine native", Command: "engine"},
	} {
		if err := a.accept(t.Context(), ch, m); err != nil {
			t.Fatal(err)
		}
	}
	if got := types(t, j); len(got) != 0 {
		t.Errorf("the journal holds %v, want nothing", got)
	}
}

func TestAStrangersEngineCommandGetsTheStrangersReply(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	ch := &plainChannel{name: "telegram"}
	a, _ := newEngineCore(t, n, ch)

	if err := a.accept(t.Context(), ch, channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "/engine claude", Command: "engine"}); err != nil {
		t.Fatal(err)
	}
	if got, want := ch.Sent(), []sentText{{address: "41", text: stranger}}; !slices.Equal(got, want) {
		t.Errorf("the stranger is sent %q, want the stranger's reply", sentTexts(got))
	}
	assertNodeNotAsked(t, n)
}

func TestAStrangersPressAndAnUnknownChoiceAreIgnored(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	ch := &plainChannel{name: "telegram"}
	a, j := newEngineCore(t, n, ch)

	for _, m := range []channel.Inbound{
		{ID: "7", Sender: "41", Address: "41", Choice: &channel.ChoicePress{ID: "engine:claude"}},
		{ID: "8", Sender: owner, Address: owner, Choice: &channel.ChoicePress{ID: "other:1"}},
	} {
		if err := a.accept(t.Context(), ch, m); err != nil {
			t.Errorf("accept of %+v returned %v, want nil", m.Choice, err)
		}
	}
	if sent := ch.Sent(); len(sent) != 0 {
		t.Errorf("sent %q, want nothing", sentTexts(sent))
	}
	if got := types(t, j); len(got) != 0 {
		t.Errorf("the journal holds %v, want nothing", got)
	}
	assertNodeNotAsked(t, n)
}

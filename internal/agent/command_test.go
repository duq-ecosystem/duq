package agent

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/commandtest"
)

// probeCall is the owner's call id of the command probe with the words.
func probeCall(id string, words ...string) channel.Inbound {
	m := message(id, "/probe")
	m.Command, m.Words = "probe", words
	return m
}

// commanding runs the agent on the channel whose one command is probe, has it take the messages, and returns the
// calls of probe and the journal's types after the greeting.
func commanding(t *testing.T, ch *channeltest.Channel, view channel.Channel, probe *commandtest.Command, messages ...channel.Inbound) ([]commandtest.Called, []string) {
	t.Helper()
	p := parts(t, view)
	p.Commands = []command.Command{probe}
	stop := running(t, p)
	for _, m := range messages {
		say(t, ch, m)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	return probe.Calls(), typesAfter(t, p.Journal, greeting)
}

// stopping is a command that stops the core while it is being run, as a switch of the engine does, and fails with the
// error of the ended context.
type stopping struct{ stop context.CancelFunc }

func (stopping) Name() string { return "probe" }

func (s stopping) Run(ctx context.Context, _ command.Call) error {
	s.stop()
	<-ctx.Done()
	return ctx.Err()
}

func TestACommandThatStopsTheCoreEndsTheRunWithoutAnError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		ctx, cancel := context.WithCancel(t.Context())
		p.Commands = []command.Command{stopping{cancel}}
		a := started(t, p)
		ran := make(chan error, 1)
		go func() { ran <- a.Run(ctx) }()
		synctest.Wait()

		if err := ch.Hand(probeCall("8")); !errors.Is(err, context.Canceled) {
			t.Errorf("Hand(/probe) = %v; want %v, which leaves it unconfirmed by the stop", err, context.Canceled)
		}
		if err := <-ran; err != nil {
			t.Errorf("Run() = %v; want nil for the stop of the core", err)
		}
	})
}

func TestPipelineTheAgentRunsACommandItWasGivenPastTheJournal(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")

		calls, kept := commanding(t, ch, ch.Approvals(), commandtest.New("probe", command.Reply{Text: "probed"}, nil), probeCall("7", "one", "two"))

		if want := []commandtest.Called{{ID: "example:7", Words: []string{"one", "two"}}}; !reflect.DeepEqual(calls, want) {
			t.Errorf("probe ran %+v; want %+v", calls, want)
		}
		if got, want := ch.Calls(), []string{"send 4242: probed"}; !slices.Equal(got, want) || len(kept) != 0 {
			t.Errorf("the channel was called %q and the journal holds %v; want %q and nothing", got, kept, want)
		}
	})
}

func TestPipelineAPressOnAChoiceRunsItsCommandForTheOwnerAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		choice := func(sender, id string) channel.Inbound {
			return channel.Inbound{ID: "7", Sender: sender, Address: sender, Press: channel.ChoicePress{ID: id}}
		}

		calls, kept := commanding(t, ch, ch.Approvals(), commandtest.New("probe", command.Reply{}, nil),
			choice("41", "probe:one"), choice(owner, "other:1"), choice(owner, "probe"), choice(owner, "probe:one"))

		if want := []commandtest.Called{{ID: "example:7", Words: []string{"one"}}}; !reflect.DeepEqual(calls, want) {
			t.Errorf("probe ran %+v; want only the owner's press %+v", calls, want)
		}
		if len(kept) != 0 {
			t.Errorf("the journal holds %v; want nothing", kept)
		}
	})
}

func TestTheErrorOfACommandNamesTheMessageAndTheCommand(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Commands = []command.Command{commandtest.New("probe", command.Reply{}, errors.New("boom"))}
		stop := running(t, p)

		err := ch.Hand(probeCall("7"))

		if err == nil || err.Error() != "message example:7: /probe: boom" {
			t.Errorf("Hand(/probe) = %v; want message example:7: /probe: boom", err)
		}
		synctest.Wait() // the failure ends Run by itself before the core is stopped.
		if err := stop(); err == nil {
			t.Error("Run() = nil; want the error of the command")
		}
		if got := typesAfter(t, p.Journal, greeting); len(got) != 0 {
			t.Errorf("the journal holds %v; want nothing", got)
		}
	})
}

func TestAReplyWithChoicesIsShownAsTheChannelCan(t *testing.T) {
	t.Parallel()
	reply := command.Reply{Text: "Probe: one", Choices: []command.Choice{{Argument: "two", Label: "Two"}}, Plain: "Other: /probe two"}
	alone := command.Reply{Text: "Probe: one", Plain: "Other: none"}
	for _, c := range []struct {
		name  string
		view  func(*channeltest.Channel) channel.Channel
		reply command.Reply
		want  string
	}{
		{
			name:  "a_channel_without_choices_gets_the_plain_line",
			view:  (*channeltest.Channel).Approvals,
			reply: reply,
			want:  "send 4242: Probe: one\nOther: /probe two",
		},
		{
			name:  "a_channel_with_choices_gets_a_button_for_each",
			view:  (*channeltest.Channel).Choices,
			reply: reply,
			want:  "choices 4242: Probe: one [{probe:two Two}]",
		},
		{
			name:  "a_channel_with_choices_gets_no_plain_line_for_no_choices",
			view:  (*channeltest.Channel).Choices,
			reply: alone,
			want:  "send 4242: Probe: one",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")

				commanding(t, ch, c.view(ch), commandtest.New("probe", c.reply, nil), probeCall("7"))

				if got, want := ch.Calls(), []string{c.want}; !slices.Equal(got, want) {
					t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
				}
			})
		})
	}
}

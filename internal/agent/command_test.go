package agent

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/commandtest"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The events of one command that returned, in order.
var commandEvents = []string{string(commandReceived), string(commandEnded)}

// unfinished is what the owner is told of the command probe that a restart cut short.
const unfinished = "send 4242: /probe was not finished: Duq restarted. Send it again."

// probeCall is the owner's call id of the command probe with the words.
func probeCall(id string, words ...string) channel.Inbound {
	m := message(id, "/probe")
	m.Command, m.Words = "probe", words
	return m
}

// choice is the press id of the sender on the choice.
func choice(id, sender, choice string) channel.Inbound {
	return channel.Inbound{ID: id, Sender: sender, Address: sender, Press: channel.ChoicePress{ID: choice}}
}

// probe is the command probe that runs as the function does.
type probe func(ctx context.Context, call command.Call) error

func (probe) Name() string { return "probe" }

func (p probe) Run(ctx context.Context, call command.Call) error { return p(ctx, call) }

// waiting returns the command probe whose every call replies its words once the test has let it go, and what lets one
// call go.
func waiting() (probe, func()) {
	gate := make(chan struct{})
	return func(ctx context.Context, call command.Call) error {
		<-gate
		call.Reply(ctx, command.Reply{Text: "probed " + strings.Join(call.Words, " ")})
		return nil
	}, func() { gate <- struct{}{} }
}

// untilStopped is the command probe that waits for the end of its context and returns its error.
func untilStopped(ctx context.Context, _ command.Call) error {
	<-ctx.Done()
	return ctx.Err()
}

// commanding runs the agent on the channel whose one command is probe, has it take the messages, and returns the
// calls of probe and the journal's types after the greeting.
func commanding(t *testing.T, ch *channeltest.Channel, view channel.Channel, probe *commandtest.Command, messages ...channel.Inbound) ([]commandtest.Called, []string) {
	t.Helper()
	p := parts(t, view)
	p.Commands = []command.Command{probe}
	serve(t, p, ch, messages...)
	return probe.Calls(), typesAfter(t, p.Journal, greeting)
}

func TestPipelineAMessageHandedOverWhileACommandRunsIsInTheJournalBeforeTheCommandEnds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		waits, letGo := waiting()
		p.Commands = []command.Command{waits}
		stop := running(t, p)

		say(t, ch, probeCall("7"))
		say(t, ch, message("8", "hello"))
		say(t, ch, press("9", "1-1", true))

		want := []string{string(commandReceived), string(inputReceived), string(inputReceived)}
		if got := typesAfter(t, p.Journal, greeting); !slices.Equal(got, want) {
			t.Errorf("while the command waits the journal holds %v; want %v", got, want)
		}
		letGo()
		synctest.Wait()
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPipelineACommandWaitsForTheTurnBeforeItAndTheTurnAfterItForTheCommand(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Choices())
		answer := make(chan struct{})
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			<-answer
			return enginetest.Answer("to "+req.Messages[len(req.Messages)-1].Text())(ctx, req)
		})
		recorded := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
		p.Commands = []command.Command{recorded}
		stop := running(t, p)

		say(t, ch, message("1", "one"))
		say(t, ch, probeCall("2"))
		say(t, ch, choice("3", owner, "probe:x"))
		say(t, ch, message("4", "two"))
		if calls := recorded.Calls(); len(calls) != 0 {
			t.Errorf("probe ran %+v while the turn before it ran; want no call", calls)
		}
		close(answer)
		synctest.Wait()

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		want := []string{"send 4242: to one", "send 4242: probed", "send 4242: probed", "send 4242: to two"}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		if calls, want := recorded.Calls(), []commandtest.Called{{ID: "example:2"}, {ID: "example:3", Words: []string{"x"}}}; !reflect.DeepEqual(calls, want) {
			t.Errorf("probe ran %+v; want %+v", calls, want)
		}
	})
}

func TestPipelineACommandHandedOverTwiceRunsOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")

		calls, kept := commanding(t, ch, ch.Approvals(), commandtest.New("probe", command.Reply{Text: "probed"}, nil), probeCall("7"), probeCall("7"))

		if len(calls) != 1 || !slices.Equal(kept, commandEvents) {
			t.Errorf("probe ran %+v and the journal holds %v; want one call and %v", calls, kept, commandEvents)
		}
	})
}

func TestPipelineACommandLeavesAPendingApprovalPending(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{Content: "removed old.md"}, nil)
		eng := enginetest.New(enginetest.Answer("Done."))
		p := approving(t, ch, mem, eng)
		p.Channels = []channel.Channel{ch.Drafts()}
		p.Commands = []command.Command{commandtest.New("probe", command.Reply{Text: "probed"}, nil)}
		stop := running(t, p)

		say(t, ch, probeCall("20"))
		if got, want := ch.Calls(), []string{"send 4242: probed"}; !slices.Equal(got, want) || len(data(t, p.Journal, approvalDecided)) != 0 {
			t.Errorf("after the command the channel was called %q and the journal decided %s; want %q and no decision", got, data(t, p.Journal, approvalDecided), want)
		}
		say(t, ch, press("21", "1-1", true))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if len(mem.Calls()) != 1 {
			t.Errorf("delete_note was called %+v; want the approved call", mem.Calls())
		}
		for _, req := range eng.Requests() {
			for _, m := range req.Messages {
				if strings.Contains(m.Text(), "probe") {
					t.Errorf("the model was given %q; want nothing of the command", m.Text())
				}
			}
		}
	})
}

func TestPipelineTheWordsOfACommandAreInNoEventAndNoLineOfTheLog(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		recorded := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
		p.Commands = []command.Command{recorded}
		logged := logs(&p)

		serve(t, p, ch, probeCall("7", "s3cret"))

		if want := []commandtest.Called{{ID: "example:7", Words: []string{"s3cret"}}}; !reflect.DeepEqual(recorded.Calls(), want) {
			t.Errorf("probe ran %+v; want %+v", recorded.Calls(), want)
		}
		if got := typesAfter(t, p.Journal, greeting); !slices.Equal(got, commandEvents) {
			t.Errorf("the journal holds %v; want %v", got, commandEvents)
		}
		for _, e := range read(t, p.Journal) {
			if strings.Contains(string(e.Data), "s3cret") {
				t.Errorf("the event %s holds %s; want no word of the command", e.Type, e.Data)
			}
		}
		if strings.Contains(logged(), "s3cret") {
			t.Errorf("the agent logged %s; want no word of the command", logged())
		}
	})
}

func TestPipelineTheAgentRunsACommandItWasGiven(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")

		calls, kept := commanding(t, ch, ch.Approvals(), commandtest.New("probe", command.Reply{Text: "probed"}, nil), probeCall("7", "one", "two"))

		if want := []commandtest.Called{{ID: "example:7", Words: []string{"one", "two"}}}; !reflect.DeepEqual(calls, want) {
			t.Errorf("probe ran %+v; want %+v", calls, want)
		}
		if got, want := ch.Calls(), []string{"send 4242: probed"}; !slices.Equal(got, want) || !slices.Equal(kept, commandEvents) {
			t.Errorf("the channel was called %q and the journal holds %v; want %q and %v", got, kept, want, commandEvents)
		}
	})
}

func TestPipelineAPressOnAChoiceRunsItsCommandForTheOwnerAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")

		calls, kept := commanding(t, ch, ch.Approvals(), commandtest.New("probe", command.Reply{}, nil),
			choice("5", "41", "probe:one"), choice("6", owner, "other:1"), choice("7", owner, "probe"), choice("8", owner, "probe:one"))

		if want := []commandtest.Called{{ID: "example:8", Words: []string{"one"}}}; !reflect.DeepEqual(calls, want) {
			t.Errorf("probe ran %+v; want only the owner's press %+v", calls, want)
		}
		if !slices.Equal(kept, commandEvents) {
			t.Errorf("the journal holds %v; want %v of the owner's press alone", kept, commandEvents)
		}
	})
}

func TestPipelineACommandThatFailsIsToldAndTheNextOneRuns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		failed := false
		p.Commands = []command.Command{probe(func(ctx context.Context, call command.Call) error {
			if !failed {
				failed = true
				return errors.New("E")
			}
			call.Reply(ctx, command.Reply{Text: "probed"})
			return nil
		})}
		logged := logs(&p)

		serve(t, p, ch, probeCall("7"), probeCall("8"))

		if got, want := ch.Calls(), []string{"send 4242: /probe failed: E", "send 4242: probed"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		if got, want := typesAfter(t, p.Journal, greeting), slices.Concat(commandEvents, commandEvents); !slices.Equal(got, want) {
			t.Errorf("the journal holds %v; want %v", got, want)
		}
		line := `"level":"ERROR","msg":"command failed","request_id":"example:7","command":"probe","error":"E"`
		if got := logged(); strings.Count(got, `"msg":"command failed"`) != 1 || !strings.Contains(got, line) {
			t.Errorf("the agent logged %s; want one %s", got, line)
		}
	})
}

func TestPipelineACommandThatReturnsACancelledContextOfItsOwnLeavesTheCoreRunning(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Commands = []command.Command{probe(func(context.Context, command.Call) error {
			return fmt.Errorf("its own limit: %w", context.Canceled)
		})}
		a := started(t, p)
		ctx, cancel := context.WithCancel(t.Context())
		ran := make(chan error, 1)
		go func() { ran <- a.Run(ctx) }()
		synctest.Wait()

		say(t, ch, probeCall("7"))
		say(t, ch, message("8", "hello"))

		select {
		case err := <-ran:
			t.Fatalf("Run() returned %v while the core's context lives; want it running", err)
		default:
		}
		want := []string{"send 4242: /probe failed: its own limit: context canceled", "send 4242: ok"}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		cancel()
		if err := <-ran; err != nil {
			t.Errorf("Run() = %v; want nil for the stop of the core", err)
		}
	})
}

func TestPipelineAReplyTheChannelDoesNotTakeEndsTheCommand(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Commands = []command.Command{commandtest.New("probe", command.Reply{Text: "probed"}, nil)}
		stop := running(t, p)
		ch.Fail(errUnreachable)
		say(t, ch, probeCall("7"))
		ch.Fail(nil)
		say(t, ch, message("8", "hello"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"send 4242: probed", "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q, the reply asked once", got, want)
		}
		if got := data(t, p.Journal, commandEnded); !slices.Equal(got, []string{`{"id":"example:7"}`}) {
			t.Errorf("the journal ended %s; want the command example:7", got)
		}
	})
}

func TestPipelineAStopEndsTheRunningCommandAndLeavesItWithoutAnEnd(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		calls := 0
		p.Commands = []command.Command{probe(func(ctx context.Context, call command.Call) error {
			calls++
			return untilStopped(ctx, call)
		})}
		stop := running(t, p)
		say(t, ch, probeCall("7"))
		say(t, ch, probeCall("8"))

		if err := stop(); err != nil {
			t.Errorf("Run() stopped during a command = %v; want nil", err)
		}
		want := []string{string(commandReceived), string(commandReceived)}
		if got := typesAfter(t, p.Journal, greeting); calls != 1 || !slices.Equal(got, want) {
			t.Errorf("probe ran %d times and the journal holds %v; want one call and %v", calls, got, want)
		}
	})
}

// cut runs an agent of the parts whose command probe waits for the core's stop, hands it the messages and stops it:
// the journal of the parts then holds their commands without an end.
func cut(t *testing.T, ch *channeltest.Channel, p Parts, messages ...channel.Inbound) {
	t.Helper()
	p.Commands = []command.Command{probe(untilStopped)}
	serve(t, p, ch, messages...)
}

func TestPipelineACommandTheStopCutShortIsToldByTheNextCoreAndRunByNone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		cut(t, ch, p, probeCall("7", "one"), probeCall("8", "two"))
		before := len(ch.Calls())
		recorded := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
		p.Commands = []command.Command{recorded}

		serve(t, p, ch)
		serve(t, p, ch)

		if got, want := ch.Calls()[before:], []string{unfinished, unfinished}; !slices.Equal(got, want) || len(recorded.Calls()) != 0 {
			t.Errorf("the next cores sent %q and ran probe %+v; want %q and no call", got, recorded.Calls(), want)
		}
		if got, want := data(t, p.Journal, commandEnded), []string{`{"id":"example:7"}`, `{"id":"example:8"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal ended %s; want %s", got, want)
		}
	})
}

// cutCommand appends to the journal the command.received of the command name with the origin example:7, without an
// end.
func cutCommand(t *testing.T, j journal.Journal, name string) {
	t.Helper()
	e := mustEvent(t, 0, commandReceived, commandData{Channel: "example", Address: owner, Command: name})
	e.Origin = "example:7"
	add(t, j, e)
}

func TestPipelineACutCommandTheCoreNoLongerHasIsToldByItsName(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		cutCommand(t, p.Journal, "gone")

		serve(t, p, ch)

		if got, want := ch.Calls(), []string{"send 4242: /gone was not finished: Duq restarted. Send it again."}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		if got := data(t, p.Journal, commandEnded); !slices.Equal(got, []string{`{"id":"example:7"}`}) {
			t.Errorf("the journal ended %s; want the command example:7", got)
		}
	})
}

// resuming is the command probe that offers command.Resumer and records what it is asked.
type resuming struct{ ran, resumed []command.Call }

func (*resuming) Name() string { return "probe" }

func (r *resuming) Run(_ context.Context, call command.Call) error {
	r.ran = append(r.ran, call)
	return nil
}

func (r *resuming) Resume(ctx context.Context, call command.Call) error {
	r.resumed = append(r.resumed, call)
	call.Reply(ctx, command.Reply{Text: "resumed"})
	return nil
}

func TestPipelineACommandThatResumesAnswersItsCutCallItself(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		cutCommand(t, p.Journal, "probe")
		resumes := &resuming{}
		p.Commands = []command.Command{resumes}

		serve(t, p, ch)

		if len(resumes.ran) != 0 || len(resumes.resumed) != 1 || resumes.resumed[0].ID != "example:7" || len(resumes.resumed[0].Words) != 0 {
			t.Errorf("probe ran %d times and resumed %+v; want no run and one call example:7 without words", len(resumes.ran), resumes.resumed)
		}
		if got, want := ch.Calls(), []string{"send 4242: resumed"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		if got := data(t, p.Journal, commandEnded); !slices.Equal(got, []string{`{"id":"example:7"}`}) {
			t.Errorf("the journal ended %s; want the command example:7", got)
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

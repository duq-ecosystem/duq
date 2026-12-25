package agent

import (
	"context"
	"encoding/json"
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
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The events of one command that returned, in order: the events of its turn, the first alone before it returned.
var commandEvents = []string{string(inputReceived), string(turnStarted), string(turnFinished), string(answerWithheld)}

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

func (probe) Description() string { return "the command probe" }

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

		want := []string{string(inputReceived), string(turnStarted), string(inputReceived), string(inputReceived)}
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
		want := []string{"send 4242: to [channel: example, modality: text]\none", "send 4242: probed", "send 4242: probed", "send 4242: to [channel: example, modality: text]\ntwo"}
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

func TestPipelineTheWordsOfACommandAreInNoLineOfTheLog(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		recorded := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
		p.Commands = []command.Command{recorded}
		logged := logs(&p)

		serve(t, p, ch, probeCall("7", "w0rd"))

		if want := []commandtest.Called{{ID: "example:7", Words: []string{"w0rd"}}}; !reflect.DeepEqual(recorded.Calls(), want) {
			t.Errorf("probe ran %+v; want %+v", recorded.Calls(), want)
		}
		if strings.Contains(logged(), "w0rd") {
			t.Errorf("the agent logged %s; want no word of the command", logged())
		}
	})
}

// keeping is the command probe that offers command.Keeper: it keeps all but the first word of a call, or fails with
// its error, and records what it is asked.
type keeping struct {
	err       error
	kept, ran [][]string
}

func (*keeping) Name() string { return "probe" }

func (*keeping) Description() string { return "the command probe" }

func (k *keeping) Keep(_ context.Context, words []string) ([]string, error) {
	k.kept = append(k.kept, words)
	return words[:1], k.err
}

func (k *keeping) Run(_ context.Context, call command.Call) error {
	k.ran = append(k.ran, call.Words)
	return nil
}

func TestPipelineTheJournalIsGivenTheWordsAKeeperReturned(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		keeper := &keeping{}
		p.Commands = []command.Command{keeper}
		logged := logs(&p)

		serve(t, p, ch, probeCall("7", "name", "s3cret"))

		if kept, ran := [][]string{{"name", "s3cret"}}, [][]string{{"name"}}; !reflect.DeepEqual(keeper.kept, kept) || !reflect.DeepEqual(keeper.ran, ran) {
			t.Errorf("probe kept %q and ran with %q; want %q and %q", keeper.kept, keeper.ran, kept, ran)
		}
		for _, e := range read(t, p.Journal) {
			if strings.Contains(string(e.Data), "s3cret") {
				t.Errorf("the event %s holds %s; want no secret of the command", e.Type, e.Data)
			}
		}
		if strings.Contains(logged(), "s3cret") {
			t.Errorf("the agent logged %s; want no secret of the command", logged())
		}
	})
}

// redacting is the command probe that offers command.Redactor: it hides s3cret, or fails with its error.
type redacting struct{ keeping }

func (r *redacting) Redact(_ context.Context, text string) (string, error) {
	return strings.ReplaceAll(text, "s3cret", "hidden"), r.err
}

func TestPipelineTheJournalIsGivenTheTextACommandRedacted(t *testing.T) {
	t.Parallel()
	for name, failed := range map[string]error{"kept": nil, "failed": errors.New("E")} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				c := &redacting{keeping{err: failed}}
				p.Commands = []command.Command{c}
				stop := running(t, p)
				m := probeCall("7")
				m.Command, m.Words, m.Text = "", nil, "take s3cret please"

				if err := ch.Hand(m); !errors.Is(err, failed) {
					t.Errorf("Hand() = %v; want %v", err, failed)
				}
				synctest.Wait()
				if err := stop(); !errors.Is(err, failed) {
					t.Errorf("Run() = %v; want %v", err, failed)
				}

				var messages int
				for _, e := range read(t, p.Journal) {
					if strings.Contains(string(e.Data), "s3cret") {
						t.Errorf("the event %s holds %s; want no secret of the message", e.Type, e.Data)
					}
					if e.Type == string(inputReceived) && strings.Contains(string(e.Data), "take hidden please") {
						messages++
					}
				}
				if want := map[bool]int{true: 1, false: 0}[failed == nil]; messages != want || len(c.ran) != 0 {
					t.Errorf("the journal holds %d messages and probe ran with %q; want %d and no run", messages, c.ran, want)
				}
			})
		})
	}
}

func TestPipelineAKeeperThatFailsLeavesNothingInTheJournal(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		failed := errors.New("E")
		keeper := &keeping{err: failed}
		p.Commands = []command.Command{keeper}
		stop := running(t, p)

		if err := ch.Hand(probeCall("7", "name", "s3cret")); !errors.Is(err, failed) {
			t.Errorf("Hand(/probe) with a keeper that fails = %v; want %v", err, failed)
		}
		synctest.Wait() // the failure ends Run by itself before the core is stopped.
		if err := stop(); !errors.Is(err, failed) {
			t.Errorf("Run() with a keeper that fails = %v; want %v", err, failed)
		}
		if got := typesAfter(t, p.Journal, greeting); len(got) != 0 || len(keeper.ran) != 0 {
			t.Errorf("the journal holds %v and probe ran with %q; want no event and no run", got, keeper.ran)
		}
	})
}

// Pipeline: The words after a command reach it.
func TestPipelineACommandAndAPressOnAChoiceAreRecordedWithTheirKind(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		recorded := commandtest.New("probe", command.Reply{}, nil)
		p.Commands = []command.Command{recorded}

		serve(t, p, ch, probeCall("7", "one", "two"), choice("8", owner, "probe:x"))

		if want := []commandtest.Called{{ID: "example:7", Words: []string{"one", "two"}}, {ID: "example:8", Words: []string{"x"}}}; !reflect.DeepEqual(recorded.Calls(), want) {
			t.Errorf("probe ran %+v; want %+v", recorded.Calls(), want)
		}

		var got []journal.Event
		for _, e := range read(t, p.Journal) {
			if e.Type == string(inputReceived) && strings.Contains(string(e.Data), `"kind":"command"`) {
				got = append(got, journal.Event{Origin: e.Origin, Data: e.Data})
			}
		}
		const first = `{"kind":"command","channel":"example","address":"4242","user":"owner","command":"probe","words":["one","two"],"message":{"role":"","parts":null}}`
		const second = `{"kind":"command","channel":"example","address":"4242","user":"owner","command":"probe","words":["x"],"message":{"role":"","parts":null}}`
		if len(got) != 2 || got[0].Origin != "example:7" || string(got[0].Data) != first || got[1].Origin != "example:8" || string(got[1].Data) != second {
			t.Errorf("the journal holds the inputs of the commands %+v; want example:7 with %s and example:8 with %s", got, first, second)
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

func TestPipelineACommandLeavesTheEventsOfATurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")

		_, kept := commanding(t, ch, ch.Approvals(), commandtest.New("probe", command.Reply{Text: "probed"}, nil), probeCall("7"))

		if !slices.Equal(kept, commandEvents) {
			t.Errorf("the journal holds of the command %v; want %v", kept, commandEvents)
		}
	})
}

// Pipeline: The engine command leaves an input of its kind and nothing for the model.
// Pipeline: The connector commands are inputs of their kind.
func TestPipelineACommandLeavesAnInputOfItsKindAndNothingForTheModel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng
		p.Commands = []command.Command{commandtest.New("probe", command.Reply{Text: "probed"}, nil)}

		serve(t, p, ch, probeCall("7"), probeCall("8", "native"), message("9", "hello"))

		commands, messages := 0, 0
		for _, raw := range data(t, p.Journal, inputReceived) {
			commands += strings.Count(raw, `"kind":"command"`)
			messages += strings.Count(raw, `"kind":"message"`)
		}
		requests := eng.Requests()
		if commands != 2 || messages != 1 || len(requests) != 1 || !reflect.DeepEqual(requests[0].Messages, []dialog.Message{user("[channel: example, modality: text]\nhello")}) {
			t.Errorf("the journal holds %d inputs of commands and %d of messages, and the model was called with %+v; want 2, 1 and one call with hello alone",
				commands, messages, requests)
		}
	})
}

func TestPipelineTheReplyOfACommandIsShownAsItIsWritten(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		reply command.Reply
		want  string
	}{
		"a text":              {command.Reply{Text: "Send /key srv <key>"}, `send 4242: Send /key srv &lt;key\>`},
		"a text with choices": {command.Reply{Text: "a_b", Choices: []command.Choice{{Argument: "one", Label: "one"}}}, `choices 4242: a\_b [{probe:one one}]`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				p := parts(t, ch.Choices())
				p.Commands = []command.Command{commandtest.New("probe", c.reply, nil)}

				serve(t, p, ch, probeCall("7"))

				if got := ch.Calls(); !slices.Equal(got, []string{c.want}) {
					t.Errorf("the channel was called %q; want %q", got, c.want)
				}
			})
		})
	}
}

// Pipeline: A press on a choice runs its command.
// Pipeline: A stranger's press runs nothing.
// Pipeline: A stranger's press and an unknown choice are ignored.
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
		eng := enginetest.New(enginetest.Answer("noted"))
		p.Engine = eng
		logged := logs(&p)

		serve(t, p, ch, probeCall("7"), probeCall("8"))

		if got, want := ch.Calls(), []string{"send 4242: /probe failed: E", "send 4242: noted", "send 4242: probed"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		if got, want := data(t, p.Journal, faultNoted), []string{`{"action":"the command /probe","error":"E"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal noted the faults %s; want %s", got, want)
		}
		wantNotice := `[failed: the command /probe: "E"]`
		if reqs := eng.Requests(); len(reqs) != 1 || !slices.ContainsFunc(reqs[0].Messages, func(m dialog.Message) bool { return m.Text() == wantNotice }) {
			t.Errorf("the engine was asked %+v; want one call holding %q", reqs, wantNotice)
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
		want := []string{"send 4242: /probe failed: its own limit: context canceled", "send 4242: ok", "send 4242: ok"}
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
		if got, want := ch.Calls(), []string{"send 4242: probed", "send 4242: ok", "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		if got, want := data(t, p.Journal, faultNoted), []string{`{"action":"the reply of the command /probe to your owner","error":"no route to the platform"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal noted the faults %s; want %s", got, want)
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
		want := []string{string(inputReceived), string(turnStarted), string(inputReceived)}
		if got := typesAfter(t, p.Journal, greeting); calls != 1 || !slices.Equal(got, want) {
			t.Errorf("probe ran %d times and the journal holds %v; want one call and %v", calls, got, want)
		}
	})
}

func TestPipelineACommandsReplyTheStopCutShortIsNotLogged(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, stalledSend{ch})
		p.Commands = []command.Command{commandtest.New("probe", command.Reply{Text: "probed"}, nil)}
		logged := logs(&p)

		serve(t, p, ch, probeCall("7"))

		if got := logged(); strings.Contains(got, `"level":"ERROR"`) {
			t.Errorf("the agent logged %s; want no error at the stop", got)
		}
		if got, want := typesAfter(t, p.Journal, greeting), []string{string(inputReceived), string(turnStarted)}; !slices.Equal(got, want) {
			t.Errorf("the journal holds of the command %v; want %v", got, want)
		}
	})
}

func TestPipelineACommandTheStopMadeFailIsNeitherLoggedNorTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Commands = []command.Command{probe(untilStopped)}
		logged := logs(&p)

		serve(t, p, ch, probeCall("7"))

		if got := logged(); strings.Contains(got, `"level":"ERROR"`) {
			t.Errorf("the agent logged %s; want no error at the stop", got)
		}
		if got := ch.Calls(); len(got) != 0 {
			t.Errorf("the channel was called %q; want nothing sent", got)
		}
	})
}

func TestPipelineACommandsReplyThatFailsInAnEndedContextOfItsOwnIsLoggedWhileTheCoreRuns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, stalledSend{ch})
		p.Commands = []command.Command{probe(func(ctx context.Context, call command.Call) error {
			own, end := context.WithCancel(ctx)
			end()
			call.Reply(own, command.Reply{Text: "probed"})
			return nil
		})}
		logged := logs(&p)

		serve(t, p, ch, probeCall("7"))

		line := `"level":"ERROR","msg":"reply not sent","request_id":"example:7","error":"context canceled"`
		if got := logged(); strings.Count(got, line) != 1 {
			t.Errorf("the agent logged %s; want one %s", got, line)
		}
		if got := data(t, p.Journal, faultNoted); !slices.Equal(got, []string{`{"action":"the reply of the command /probe to your owner","error":"context canceled"}`}) {
			t.Errorf("the journal noted the faults %s; want one reply fault", got)
		}
	})
}

func TestPipelineAStrangersReplyTheStopCutShortIsLogged(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, stalledSend{ch})
		logged := logs(&p)
		stop := running(t, p)
		handed := make(chan error, 1)
		go func() { handed <- ch.Hand(channel.Inbound{ID: "7", Sender: "41", Address: "41", Text: "hello"}) }()
		synctest.Wait()

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if err := <-handed; err != nil {
			t.Errorf("Hand(hello of a stranger) = %v; want nil", err)
		}
		line := `"level":"ERROR","msg":"reply not sent","request_id":"example:7","error":"context canceled"`
		if got := logged(); strings.Count(got, line) != 1 {
			t.Errorf("the agent logged %s; want one %s", got, line)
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

func TestPipelineACommandTheStopCutShortIsRunByTheNextCoreWithItsWords(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		cut(t, ch, p, probeCall("7", "one"), probeCall("8", "two"))
		before := len(ch.Calls())
		recorded := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
		p.Commands = []command.Command{recorded}

		serve(t, p, ch)
		serve(t, p, ch)

		want := []commandtest.Called{{ID: "example:7", Words: []string{"one"}, Again: true}, {ID: "example:8", Words: []string{"two"}}}
		if !reflect.DeepEqual(recorded.Calls(), want) {
			t.Errorf("the next cores ran probe %+v; want %+v, once", recorded.Calls(), want)
		}
		if got, want := ch.Calls()[before:], []string{"send 4242: probed", "send 4242: probed"}; !slices.Equal(got, want) {
			t.Errorf("the next cores sent %q; want %q", got, want)
		}
	})
}

func TestPipelineACommandCutShortDoesNotClearTheEngineSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Engine = enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok"), Session: "sess-1"}, nil
		})
		serve(t, p, ch, message("1", "hi"))
		cut(t, ch, p, probeCall("2"))

		recorded := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
		p.Commands = []command.Command{recorded}
		eng := enginetest.New(enginetest.Answer("after"))
		p.Engine = eng

		serve(t, p, ch, message("3", "next"))

		if want := []commandtest.Called{{ID: "example:2", Again: true}}; !reflect.DeepEqual(recorded.Calls(), want) {
			t.Errorf("probe ran %+v; want %+v", recorded.Calls(), want)
		}
		if reqs := eng.Requests(); len(reqs) != 1 || reqs[0].Session != "sess-1" {
			t.Errorf("engine requests = %+v; want one request carrying session %q", reqs, "sess-1")
		}
	})
}

func TestPipelineACutCommandTheCoreNoLongerHasStopsTheStart(t *testing.T) {
	t.Parallel()
	ch, p := example(t)
	add(t, p.Journal, input(t, "example:7", inputData{Kind: kindCommand, Channel: "example", Address: owner, Command: "gone"}))
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}

	err = a.Start(t.Context())

	if want := `turn example:7 names the command "gone", which the core does not have`; err == nil || err.Error() != want {
		t.Errorf("Start() = %v; want %s", err, want)
	}
	if got := ch.Calls(); len(got) != 0 {
		t.Errorf("the channel was called %q; want nothing sent", got)
	}
}

func TestPipelineACoreOnAJournalWithACommandWrittenBeforeRunsNothingOfIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		before := add(t, p.Journal, journal.Event{
			Type: "command.received", Origin: "example:7", Data: json.RawMessage(`{"channel":"example","address":"4242","command":"probe"}`),
		})
		recorded := commandtest.New("probe", command.Reply{Text: "probed"}, nil)
		p.Commands = []command.Command{recorded}

		serve(t, p, ch)

		if got := typesAfter(t, p.Journal, before); len(recorded.Calls()) != 0 || len(ch.Calls()) != 0 || len(got) != 0 {
			t.Errorf("probe ran %+v, the channel was called %q and the journal gained %v; want nothing of the command", recorded.Calls(), ch.Calls(), got)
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
			// Pipeline: A reply with choices is plain text in a channel without buttons.
			// Pipeline: A channel without buttons gets the commands as text.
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

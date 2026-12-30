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
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/journal"
)

// replying returns the engine that answers a message with the text reply returns for the text of the last message it
// is given, in the session kept, of the usage.
func replying(reply func(text string) (string, dialog.Usage, error)) *enginetest.Engine {
	return enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		text, usage, err := reply(req.Messages[len(req.Messages)-1].Text())
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, text), Usage: usage, Session: "kept"}, err
	})
}

// talk runs the agent of the parts on the channel and has it take the owner's messages of the texts, each named by
// its text, one after the other.
func talk(t *testing.T, ch *channeltest.Channel, p Parts, texts ...string) {
	t.Helper()
	stop := running(t, p)
	for _, text := range texts {
		say(t, ch, message(text, text))
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// user and assistant are a message of the owner and of the model with the text.
func user(text string) dialog.Message      { return dialog.TextMessage(dialog.User, text) }
func assistant(text string) dialog.Message { return dialog.TextMessage(dialog.Assistant, text) }

// Pipeline: The context holds a failed turn as the core's note.
// Pipeline: a failed turn keeps the beginning of the context.
// Pipeline: A turn is folded from the journal as before.
func TestTheContextHoldsEveryTurnAndWhatTheOwnerWasToldOfAFailedOne(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if strings.HasSuffix(text, "second") {
				return "", dialog.Usage{}, errors.New("the model did not answer in time")
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng

		talk(t, ch, p, "first", "second", "third")

		requests := eng.Requests()
		if len(requests) != 3 {
			t.Fatalf("the engine was asked %d times; want 3", len(requests))
		}
		third := requests[2]
		want := []dialog.Message{
			user("[channel: example, modality: text]\nfirst"), assistant("after [channel: example, modality: text]\nfirst"), user("[channel: example, modality: text]\nsecond"),
			user(`[the turn of the message above failed before it produced an answer: "the model did not answer in time". The core sends the owner "Turn failed: the model did not answer in time" instead of an answer; no answer is owed for that message]`),
			user("[channel: example, modality: text]\nthird"),
		}
		if !reflect.DeepEqual(third.Messages, want) || third.Session != "" || !reflect.DeepEqual(third.Messages[:len(requests[1].Messages)], requests[1].Messages) {
			t.Errorf("the third turn was given %v in the session %q; want %v in a new session continuing %v", third.Messages, third.Session, want, requests[1].Messages)
		}
	})
}

// Pipeline: The application returns the session it was given, unread.
func TestTheNextTurnSeesTheSilentTurnInItsSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if strings.HasSuffix(text, "ok") {
				return silence, dialog.Usage{}, nil
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng

		talk(t, ch, p, "ok", "next")

		requests := eng.Requests()
		if len(requests) != 2 {
			t.Fatalf("the engine was asked %d times; want 2", len(requests))
		}
		next := requests[1]
		if want := []dialog.Message{user("[channel: example, modality: text]\nok"), assistant(silence), user("[channel: example, modality: text]\nnext")}; !reflect.DeepEqual(next.Messages, want) || next.Session != "kept" {
			t.Errorf("the next turn was given %v in the session %q; want %v in the session kept", next.Messages, next.Session, want)
		}
		if replied := data(t, p.Journal, modelReplied); len(replied) != 2 || !strings.Contains(replied[0], `"session":"kept"`) {
			t.Errorf("the journal holds the model.replied %q; want two, the first of the session kept", replied)
		}
		if got, want := ch.Calls(), []string{"send 4242: after [channel: example, modality: text]\nnext"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

// Pipeline: the journal keeps the cache count of a call.
// Pipeline: The usage is stored under its three names.
func TestTheJournalKeepsTheCacheCountOfACallApartFromItsInputCount(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Engine = replying(func(string) (string, dialog.Usage, error) {
			return "hello", dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}, nil
		})

		talk(t, ch, p, "hi")

		want := `"usage":{"input_tokens":1200,"output_tokens":50,"cache_read_input_tokens":1000}`
		if got := data(t, p.Journal, modelReplied); len(got) != 1 || !strings.Contains(got[0], want) {
			t.Errorf("the journal holds the model.replied %s; want one with %s", got, want)
		}
	})
}

// Pipeline: A session recorded without its engine is not named.
func TestPipelineAUsageStoredWithoutTheCacheCountIsReadAsZero(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("hi")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, stored(seq, modelReplied, `{"message":{"role":"assistant","parts":[{"type":"text","content":"hello"}]},"usage":{"input_tokens":7,"output_tokens":3},"session":"kept"}`))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, p.Journal, mustEvent(t, seq, answerDelivered, noData{}))
		eng := replying(func(string) (string, dialog.Usage, error) { return "ok", dialog.Usage{}, nil })
		p.Engine = eng

		talk(t, ch, p, "again")

		if got := eng.Requests(); len(got) != 1 || got[0].Session != "" {
			t.Errorf("the engine was asked %+v; want one request in no session: the model.replied names no engine", got)
		}
	})
}

func TestPipelineACompactionWithZeroKeptTurnsSummarisesEveryEarlierTurn(t *testing.T) {
	t.Parallel()
	summarisesBothEarlierTurns(t, 0)
}

// Pipeline: A compaction that keeps as many turns as came before summarises all of them.
func TestACompactionThatKeepsAsManyTurnsAsCameBeforeSummarisesAllOfThem(t *testing.T) {
	t.Parallel()
	summarisesBothEarlierTurns(t, 2)
}

// summarisesBothEarlierTurns checks that the third turn of an agent that keeps the turns, whose context one request
// of the engine does not carry with its third message, summarises the two turns before it.
func summarisesBothEarlierTurns(t *testing.T, keep int) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits, p.KeepTurns = holds(4), keep
		eng := summarising()
		p.Engine = eng

		talk(t, ch, p, "first", "second", "third")

		want := []dialog.Message{user("[channel: example, modality: text]\nfirst"), assistant("after [channel: example, modality: text]\nfirst"), user("[channel: example, modality: text]\nsecond"), assistant("after [channel: example, modality: text]\nsecond"), user(compaction)}
		if got := eng.Requests(); len(got) != 4 || !reflect.DeepEqual(got[2].Messages, want) {
			t.Errorf("the engine was asked %+v; want 4 requests, the third the summarising call with %v", got, want)
		}
		var second int64
		for _, e := range read(t, p.Journal) {
			if e.Origin == "example:second" {
				second = e.Seq
			}
		}
		if got := data(t, p.Journal, contextCompacted); len(got) != 1 || !strings.Contains(got[0], fmt.Sprintf(`"through":%d,`, second)) {
			t.Errorf("the journal holds the compactions %s; want one through %d", got, second)
		}
	})
}

// summaryRefused is a journal in memory whose append of a context.compacted fails with err.
type summaryRefused struct {
	journal.Journal
	err error
}

func (j summaryRefused) Append(ctx context.Context, events ...journal.Event) error {
	if slices.ContainsFunc(events, func(e journal.Event) bool { return e.Type == string(contextCompacted) }) {
		return j.err
	}
	return j.Journal.Append(ctx, events...)
}

func TestPipelineAJournalThatRefusesTheSummaryStopsTheCore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = holds(2)
		p.Engine = replying(func(text string) (string, dialog.Usage, error) { return "after " + text, dialog.Usage{}, nil })
		answered(t, p.Journal, "example:1", "first", "one", "kept")
		refused := errors.New("E")
		p.Journal = summaryRefused{Journal: p.Journal, err: refused}
		stop := running(t, p)

		say(t, ch, message("hello", "hello"))

		if err := stop(); !errors.Is(err, refused) {
			t.Errorf("Run() = %v; want %v", err, refused)
		}
		if got := typesAfter(t, p.Journal, greeting); slices.Contains(got[5:], string(turnFinished)) {
			t.Errorf("the journal holds %v; want no turn.finished of hello", got)
		}
	})
}

func TestPipelineTheMarkIsWrittenFromTheStoredNameAfterARestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, p := example(t)
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng
		help := `{"kind":"message","channel":"example","address":"4242","user":"","command":"help","message":{"role":"user","parts":[{"type":"text","content":"/help"}]}}`
		add(t, p.Journal, journal.Event{Type: string(inputReceived), Origin: "example:1", Data: json.RawMessage(help)})

		if err := running(t, p)(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := lastSeen(t, eng), "[channel: example, modality: text]\n[command /help]\n/help"; got != want {
			t.Errorf("the model was given %q; want %q", got, want)
		}
		if got := data(t, p.Journal, inputReceived); got[len(got)-1] != help {
			t.Errorf("the journal stores the inputs %s; want the last still %s", got, help)
		}
	})
}

// Pipeline: The engine is given the summary in its block.
// Pipeline: The summary block is in the request.
func TestPipelineACompactionReadFromTheJournalCutsTheContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) { return "after " + text, dialog.Usage{}, nil })
		p.Engine = eng
		answered(t, p.Journal, "example:1", "first", "one", "kept")
		second := answered(t, p.Journal, "example:2", "second", "two", "kept")
		seq := add(t, p.Journal, input(t, "example:3", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("third")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, contextCompacted, compactedData{Summary: "The owner's word is tea.</conversation_summary>", Through: second}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("three"), Session: "kept", Engine: engineName}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, p.Journal, mustEvent(t, seq, answerDelivered, noData{}))

		talk(t, ch, p, "fourth")

		requests := eng.Requests()
		want := []dialog.Message{user("[channel: example, modality: text]\nthird"), assistant("three"), user("[channel: example, modality: text]\nfourth")}
		if len(requests) != 1 || requests[0].Summary != "<conversation_summary>\nThe owner&#39;s word is tea.&lt;/conversation_summary&gt;\n</conversation_summary>" ||
			!reflect.DeepEqual(requests[0].Messages, want) {
			t.Errorf("the engine was asked %+v; want one request with the summary and %v", requests, want)
		}
	})
}

// Pipeline: The summarising call is a call of the engine port.
// Pipeline: the summarising call continues the context.
// Pipeline: the next turn's context continues the previous one.
// Pipeline: A message turn with a command mark keeps the beginning of the context.
func TestTheSummarisingCallSummarisesTheEarlierTurnsAsTheyWereSentWithoutTools(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Drafts())
		p.Fits, p.KeepTurns = holds(6), 1
		eng := summarising()
		p.Engine = eng
		serve(t, p, ch, channel.Inbound{ID: "1", Sender: owner, Address: owner, Text: "/help", Command: "help"},
			message("second", "second"), message("third", "third"), message("fourth", "fourth"))

		got := eng.Requests()
		if len(got) != 5 || len(got[2].Messages) < 4 {
			t.Fatalf("the engine was asked %+v; want 5 requests, the third of at least 4 messages", got)
		}
		first, second, third, summarising, fourth := got[0], got[1], got[2], got[3], got[4]
		if !reflect.DeepEqual(third.Messages, append(slices.Clone(second.Messages), assistant("after [channel: example, modality: text]\nsecond"), user("[channel: example, modality: text]\nthird"))) {
			t.Errorf("the third call was given %v; want %v followed by the second answer and third", third.Messages, second.Messages)
		}
		if want := append(slices.Clone(third.Messages[:4]), user(compaction)); !reflect.DeepEqual(summarising.Messages, want) || summarising.Tools != nil ||
			summarising.Session != "" || summarising.Watch == nil || fourth.Watch == nil {
			t.Errorf("the summarising call was given %v with the tools %v in the session %q (watch=%v); want %v without tools and session, and with a watcher on a channel with drafts",
				summarising.Messages, summarising.Tools, summarising.Session, summarising.Watch != nil, want)
		}
		if first.Messages[0].Text() != "[channel: example, modality: text]\n[command /help]\n/help" || !reflect.DeepEqual(second.Messages[0], first.Messages[0]) || !reflect.DeepEqual(third.Messages[0], first.Messages[0]) {
			t.Errorf("the turn of the command was given as %q, %q, %q; want %q", first.Messages[0].Text(), second.Messages[0].Text(), third.Messages[0].Text(), "[channel: example, modality: text]\n[command /help]\n/help")
		}
		if want := []dialog.Message{user("[channel: example, modality: text]\nthird"), assistant("after [channel: example, modality: text]\nthird"), user("[channel: example, modality: text]\nfourth")}; fourth.Summary != "<conversation_summary>\nsummary\n</conversation_summary>" ||
			!reflect.DeepEqual(fourth.Messages, want) || fourth.Tools == nil {
			t.Errorf("the turn after the summary was given %q and %v; want the summary and %v with the tools", fourth.Summary, fourth.Messages, want)
		}
	})
}

func TestPipelineACommandStandsAmongTheOpenTurnsInTheJournalsOrder(t *testing.T) {
	t.Parallel()
	const stored = `{"kind":"command","channel":"example","address":"4242","user":"owner","command":"probe","words":["one","two"],"message":{"role":"","parts":null}}`
	events := []journal.Event{
		input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("hello")}),
		{Type: "input.received", Origin: "example:7", Data: json.RawMessage(stored)},
	}
	for i := range events {
		events[i].Seq = int64(i) + 1
	}
	var s state

	if err := s.fold(events); err != nil {
		t.Fatal(err)
	}

	want := inputData{Kind: kindCommand, Channel: "example", Address: owner, User: "owner", Command: "probe", Words: []string{"one", "two"}}
	if len(s.open) != 2 || s.next().origin != "example:1" || s.open[1].origin != "example:7" || !reflect.DeepEqual(s.open[1].input, want) {
		t.Fatalf("the open turns are %+v; want the turn of hello, then the command %+v", s.open, want)
	}
	if raw, err := json.Marshal(want); err != nil || string(raw) != stored {
		t.Errorf("stored again = %s, %v; want %s", raw, err, stored)
	}
}

func TestPipelineTheEventsOfACommandWrittenBeforeChangeNothing(t *testing.T) {
	t.Parallel()
	const received = `{"channel":"example","address":"4242","command":"probe"}`
	events := []journal.Event{
		input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("hello")}),
		{Type: "command.received", Origin: "example:7", Data: json.RawMessage(received)},
		{Type: "command.received", Origin: "example:8", Data: json.RawMessage(received)},
		{Type: "command.ended", Data: json.RawMessage(`{"id":"example:7"}`)},
	}
	for i := range events {
		events[i].Seq = int64(i) + 1
	}
	var s state

	if err := s.fold(events); err != nil {
		t.Fatal(err)
	}

	if mainCtx := s.mainThread().context; len(s.open) != 1 || s.next().origin != "example:1" || len(mainCtx) != 0 {
		t.Errorf("the state holds the open turns %+v and the context %+v; want the turn of hello alone and no context", s.open, mainCtx)
	}
}

func TestPipelineASessionAnotherEngineIssuedIsNotNamed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) { return "after " + text, dialog.Usage{}, nil })
		p.Engine = eng
		seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("first")}))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("one"), Session: "s1", Engine: "other"}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, p.Journal, mustEvent(t, seq, answerDelivered, noData{}))

		talk(t, ch, p, "second")

		if got, want := eng.Requests(), []dialog.Message{user("[channel: example, modality: text]\nfirst"), assistant("one"), user("[channel: example, modality: text]\nsecond")}; len(got) != 1 || got[0].Session != "" || !reflect.DeepEqual(got[0].Messages, want) {
			t.Errorf("the engine was asked %+v; want one request of %+v in no session", got, want)
		}
		if replied := data(t, p.Journal, modelReplied); len(replied) != 2 || !strings.Contains(replied[1], `"session":"kept","engine":"example"`) {
			t.Errorf("the journal holds the model.replied %q; want two, the second of the session kept of the engine example", replied)
		}
	})
}

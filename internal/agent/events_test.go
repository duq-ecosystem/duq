package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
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

func TestTheContextHoldsEveryTurnAndWhatTheOwnerWasToldOfAFailedOne(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if text == "second" {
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
			user("first"), assistant("after first"), user("second"),
			user(`[the turn of the message above failed before it produced an answer: "the model did not answer in time". The core sends the owner "Turn failed: the model did not answer in time" instead of an answer; no answer is owed for that message]`),
			user("third"),
		}
		if !reflect.DeepEqual(third.Messages, want) || third.Session != "" {
			t.Errorf("the third turn was given %v in the session %q; want %v in a new session", third.Messages, third.Session, want)
		}
	})
}

func TestTheNextTurnSeesTheSilentTurnInItsSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if text == "ok" {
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
		if want := []dialog.Message{user("ok"), assistant(silence), user("next")}; !reflect.DeepEqual(next.Messages, want) || next.Session != "kept" {
			t.Errorf("the next turn was given %v in the session %q; want %v in the session kept", next.Messages, next.Session, want)
		}
		if replied := data(t, p.Journal, modelReplied); len(replied) != 2 || !strings.Contains(replied[0], `"session":"kept"`) {
			t.Errorf("the journal holds the model.replied %q; want two, the first of the session kept", replied)
		}
		if got, want := ch.Calls(), []string{"send 4242: after next"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

func TestTheContextIsCompactedWhenTheTokensOfTheLatestCallReachTheLimit(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		limit int64
		calls int
	}{
		{name: "the_limit_reached", limit: 1250, calls: 3},
		{name: "Pipeline_The_cache_count_does_not_change_the_size_of_the_context", limit: 1251, calls: 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				p.Limits = Limits{Tokens: c.limit}
				eng := replying(func(string) (string, dialog.Usage, error) {
					return "hello", dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}, nil
				})
				p.Engine = eng

				talk(t, ch, p, "hi", "again")

				if got := eng.Requests(); len(got) != c.calls {
					t.Errorf("the engine was asked %d times at the limit %d; want %d", len(got), c.limit, c.calls)
				}
			})
		})
	}
}

func TestPipelineAUsageStoredWithoutTheCacheCountIsReadAsZero(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		limit int64
		calls int
	}{{limit: 10, calls: 2}, {limit: 11, calls: 1}} {
		t.Run(strconv.FormatInt(c.limit, 10), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				p.Limits = Limits{Tokens: c.limit}
				seq := add(t, p.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("hi")}))
				add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
				add(t, p.Journal, stored(seq, modelReplied, `{"message":{"role":"assistant","parts":[{"type":"text","content":"hello"}]},"usage":{"input_tokens":7,"output_tokens":3},"session":"kept"}`))
				add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
				add(t, p.Journal, mustEvent(t, seq, answerDelivered, noData{}))
				eng := replying(func(string) (string, dialog.Usage, error) { return "ok", dialog.Usage{}, nil })
				p.Engine = eng

				talk(t, ch, p, "again")

				if got := eng.Requests(); len(got) != c.calls {
					t.Errorf("the engine was asked %d times at the limit %d; want %d", len(got), c.limit, c.calls)
				}
			})
		})
	}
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

// summarisesBothEarlierTurns checks that the third turn of an agent that keeps the turns, whose context reaches the
// limit with its second turn, summarises the two turns before it.
func summarisesBothEarlierTurns(t *testing.T, keep int) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Limits = Limits{Tokens: 100, KeepTurns: keep}
		eng := replying(func(text string) (string, dialog.Usage, error) {
			switch text {
			case compaction:
				return "summary", dialog.Usage{}, nil
			case "second":
				return "after second", dialog.Usage{InputTokens: 100}, nil
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng

		talk(t, ch, p, "first", "second", "third")

		want := []dialog.Message{user("first"), assistant("after first"), user("second"), assistant("after second"), user(compaction)}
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
		p.Limits = Limits{Tokens: 0}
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
		if got, want := lastSeen(t, eng), "[command /help]\n/help"; got != want {
			t.Errorf("the model was given %q; want %q", got, want)
		}
		if got := data(t, p.Journal, inputReceived); got[len(got)-1] != help {
			t.Errorf("the journal stores the inputs %s; want the last still %s", got, help)
		}
	})
}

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
		add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("three"), Session: "kept"}))
		add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, p.Journal, mustEvent(t, seq, answerDelivered, noData{}))

		talk(t, ch, p, "fourth")

		requests := eng.Requests()
		want := []dialog.Message{user("third"), assistant("three"), user("fourth")}
		if len(requests) != 1 || requests[0].Summary != "<conversation_summary>\nThe owner&#39;s word is tea.&lt;/conversation_summary&gt;\n</conversation_summary>" ||
			!reflect.DeepEqual(requests[0].Messages, want) {
			t.Errorf("the engine was asked %+v; want one request with the summary and %v", requests, want)
		}
	})
}

func TestTheSummarisingCallSummarisesTheEarlierTurnsAsTheyWereSentWithoutTools(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Drafts())
		p.Limits = Limits{Tokens: 100, KeepTurns: 1}
		eng := replying(func(text string) (string, dialog.Usage, error) {
			switch text {
			case compaction:
				return "summary", dialog.Usage{}, nil
			case "third":
				return "after third", dialog.Usage{InputTokens: 100}, nil
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng
		serve(t, p, ch, channel.Inbound{ID: "1", Sender: owner, Address: owner, Text: "/help", Command: "help"},
			message("second", "second"), message("third", "third"), message("fourth", "fourth"))

		got := eng.Requests()
		if len(got) != 5 || len(got[2].Messages) < 4 {
			t.Fatalf("the engine was asked %+v; want 5 requests, the third of at least 4 messages", got)
		}
		third, summarising, fourth := got[2], got[3], got[4]
		if want := append(slices.Clone(third.Messages[:4]), user(compaction)); !reflect.DeepEqual(summarising.Messages, want) || summarising.Tools != nil ||
			summarising.Session != "" || summarising.Watch != nil || fourth.Watch == nil {
			t.Errorf("the summarising call was given %v with the tools %v in the session %q; want %v without tools, session and watcher",
				summarising.Messages, summarising.Tools, summarising.Session, want)
		}
		if third.Messages[0].Text() != "[command /help]\n/help" {
			t.Errorf("the turn of the command was given as %q; want %q", third.Messages[0].Text(), "[command /help]\n/help")
		}
		if want := []dialog.Message{user("third"), assistant("after third"), user("fourth")}; fourth.Summary != "<conversation_summary>\nsummary\n</conversation_summary>" ||
			!reflect.DeepEqual(fourth.Messages, want) || fourth.Tools == nil {
			t.Errorf("the turn after the summary was given %q and %v; want the summary and %v with the tools", fourth.Summary, fourth.Messages, want)
		}
	})
}

func TestPipelineTheEventsOfACommandAreReadAsTheyAreStored(t *testing.T) {
	t.Parallel()
	const received, ended = `{"channel":"example","address":"4242","command":"probe"}`, `{"id":"example:7"}`
	events := []journal.Event{
		input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("hello")}),
		{Type: "command.received", Origin: "example:7", Data: json.RawMessage(received)},
		{Type: "command.received", Origin: "example:8", Data: json.RawMessage(received)},
		{Type: "command.ended", Data: json.RawMessage(ended)},
	}
	for i := range events {
		events[i].Seq = int64(i) + 1
	}
	var s state

	if err := s.fold(events); err != nil {
		t.Fatal(err)
	}

	if first := s.next(); first == nil || first.origin != "example:1" || s.command() != nil {
		t.Errorf("the first open is the turn %+v and the command %+v; want the turn of hello before any command", first, s.command())
	}
	want := []*call{{seq: 3, origin: "example:8", commandData: commandData{Channel: "example", Address: owner, Command: "probe"}}}
	if !reflect.DeepEqual(s.commands, want) || len(s.context) != 0 {
		t.Errorf("the state holds the commands %+v and the context %+v; want %+v and no context", s.commands, s.context, want)
	}
	for stored, again := range map[string]any{received: want[0].commandData, ended: endedData{ID: "example:7"}} {
		if raw, err := json.Marshal(again); err != nil || string(raw) != stored {
			t.Errorf("stored again = %s, %v; want %s", raw, err, stored)
		}
	}
}

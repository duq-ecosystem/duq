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
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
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
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if text == "second" {
				return "", dialog.Usage{}, errors.New("the model did not answer in time")
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng

		talk(t, ch, p, "first", "second", "third")

		third := eng.Requests()[2]
		want := []dialog.Message{
			user("first"), assistant("after first"), user("second"),
			assistant("Turn failed: the model did not answer in time"), user("third"),
		}
		if !reflect.DeepEqual(third.Messages, want) || third.Session != "" {
			t.Fatalf("the third turn was given %v in the session %q, want %v in a new session", third.Messages, third.Session, want)
		}
	})
}

func TestTheNextTurnSeesTheSilentTurnInItsSession(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if text == "ok" {
				return silence, dialog.Usage{}, nil
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng

		talk(t, ch, p, "ok", "next")

		next := eng.Requests()[1]
		if want := []dialog.Message{user("ok"), assistant(silence), user("next")}; !reflect.DeepEqual(next.Messages, want) || next.Session != "kept" {
			t.Errorf("the next turn was given %v in the session %q, want %v in the session kept", next.Messages, next.Session, want)
		}
		if got, want := ch.Calls(), []string{"send 4242: after next"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
	})
}

func TestTheContextIsCompactedWhenTheTokensOfTheLatestCallReachTheLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		p.Limits = Limits{Tokens: 1250}
		eng := replying(func(string) (string, dialog.Usage, error) {
			return "hello", dialog.Usage{InputTokens: 1200, OutputTokens: 50, CacheReadInputTokens: 1000}, nil
		})
		p.Engine = eng

		talk(t, ch, p, "hi", "again")

		if got := eng.Requests(); len(got) != 3 || got[1].Messages[len(got[1].Messages)-1].Text() != compaction {
			t.Fatalf("the engine was given %d calls, want the first turn, the summarising call and the second turn", len(got))
		}
	})
}

func TestTheSummarisingCallSummarisesTheEarlierTurnsAsTheyWereSentWithoutTools(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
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
		stop := running(t, p)
		say(t, ch, channel.Inbound{ID: "1", Sender: owner, Address: owner, Text: "/help", Command: "help"})
		for _, text := range []string{"second", "third", "fourth"} {
			say(t, ch, message(text, text))
		}
		if err := stop(); err != nil {
			t.Fatal(err)
		}

		got := eng.Requests()
		third, summarising, fourth := got[2], got[3], got[4]
		if want := append(slices.Clone(third.Messages[:4]), user(compaction)); !reflect.DeepEqual(summarising.Messages, want) || summarising.Tools != nil {
			t.Errorf("the summarising call was given %v with the tools %v, want %v without tools", summarising.Messages, summarising.Tools, want)
		}
		if third.Messages[0].Text() != "[command /help]\n/help" {
			t.Errorf("the turn of the command was given as %q, want it marked", third.Messages[0].Text())
		}
		if want := []dialog.Message{user("third"), assistant("after third"), user("fourth")}; fourth.Summary != "<conversation_summary>\nsummary\n</conversation_summary>" ||
			!reflect.DeepEqual(fourth.Messages, want) || fourth.Tools == nil {
			t.Errorf("the turn after the summary was given %q and %v, want the summary and %v with the tools", fourth.Summary, fourth.Messages, want)
		}
	})
}

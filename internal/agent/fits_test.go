package agent

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

// carries returns the measure of an engine whose one request carries the bytes of text: the summary and the texts of
// the messages.
func carries(bytes int) func(engine.Request) bool {
	return func(req engine.Request) bool {
		size := len(req.Summary)
		for _, m := range req.Messages {
			size += len(m.Text())
		}
		return size <= bytes
	}
}

// holds returns the measure of an engine whose one request carries n messages, and the summarising call whole.
func holds(n int) func(engine.Request) bool {
	return func(req engine.Request) bool {
		return len(req.Messages) <= n || req.Messages[len(req.Messages)-1].Text() == compaction
	}
}

// long is an answer as long as the summarising instruction: a request that carries two of them and a few words
// carries one of them with the instruction, and not two.
var long = strings.Repeat("a", len(compaction))

// summarising returns an engine that answers the summarising instruction with summary and every other text with
// after and the text.
func summarising() *enginetest.Engine {
	return replying(func(text string) (string, dialog.Usage, error) {
		if text == compaction {
			return "summary", dialog.Usage{}, nil
		}
		return "after " + text, dialog.Usage{}, nil
	})
}

// summarised returns, of each context.compacted of the journal, the latest turn it summarises, as its data names it.
func summarised(t *testing.T, p Parts) []string {
	t.Helper()
	compactions := data(t, p.Journal, contextCompacted)
	through := make([]string, 0, len(compactions))
	for _, d := range compactions {
		through = append(through, d[strings.Index(d, `"through":`):strings.Index(d, `,"usage"`)])
	}
	return through
}

// fitting fails the test for every request the engine was given that is larger than its one request carries.
func fitting(t *testing.T, p Parts, requests []engine.Request) {
	t.Helper()
	for i, req := range requests {
		if !p.Fits(req) {
			t.Errorf("the request %d of the engine, of %d messages, is larger than its one request carries", i, len(req.Messages))
		}
	}
}

// Pipeline: A context over the engine's request is compacted before the call.
func TestAContextOverOneRequestOfTheEngineIsCompactedSoThatTheLatestMessageReachesTheModel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = carries(2*len(long) + 50)
		eng := summarising()
		p.Engine = eng
		first := answered(t, p.Journal, "example:1", "first", long, "kept")
		answered(t, p.Journal, "example:2", "second", long, "kept")

		talk(t, ch, p, "third")

		requests := eng.Requests()
		fitting(t, p, requests)
		older := []dialog.Message{user("[channel: example, modality: text]\nfirst"), assistant(long), user(compaction)}
		latest := []dialog.Message{user("[channel: example, modality: text]\nsecond"), assistant(long), user("[channel: example, modality: text]\nthird")}
		if len(requests) != 2 || !reflect.DeepEqual(requests[0].Messages, older) || !reflect.DeepEqual(requests[1].Messages, latest) ||
			requests[1].Summary != "<conversation_summary>\nsummary\n</conversation_summary>" || requests[1].Session != "" {
			t.Errorf("the engine was asked %d times; want the summarising call of the first turn, then the summary, the second turn and third in a new session", len(requests))
		}
		if got, want := summarised(t, p), []string{fmt.Sprintf(`"through":%d`, first)}; !slices.Equal(got, want) {
			t.Errorf("the journal holds the compactions %q; want %q", got, want)
		}
		if got, want := ch.Calls(), []string{"send 4242: after [channel: example, modality: text]\nthird"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

// Pipeline: A context far over the engine's request is compacted until it fits.
func TestAContextFarOverOneRequestOfTheEngineIsCompactedUntilItFits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = carries(2*len(long) + 120)
		eng := summarising()
		p.Engine = eng
		first := answered(t, p.Journal, "example:1", "first", long, "kept")
		second := answered(t, p.Journal, "example:2", "second", long, "kept")
		answered(t, p.Journal, "example:3", "third", long, "kept")

		talk(t, ch, p, "fourth")

		requests := eng.Requests()
		fitting(t, p, requests)
		latest := []dialog.Message{user("[channel: example, modality: text]\nthird"), assistant(long), user("[channel: example, modality: text]\nfourth")}
		if len(requests) != 3 || !reflect.DeepEqual(requests[2].Messages, latest) {
			t.Errorf("the engine was asked %d times; want two summarising calls, then the summary, the third turn and fourth", len(requests))
		}
		want := []string{fmt.Sprintf(`"through":%d`, first), fmt.Sprintf(`"through":%d`, second)}
		if got := summarised(t, p); !slices.Equal(got, want) {
			t.Errorf("the journal holds the compactions %q; want %q", got, want)
		}
	})
}

// Pipeline: A turn larger than the engine's request fails the turn.
func TestATurnLargerThanOneRequestOfTheEngineFailsTheTurnAndIsNotSentCut(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = carries(len(long))
		eng := summarising()
		p.Engine = eng
		answered(t, p.Journal, "example:1", "first", long, "kept")

		talk(t, ch, p, "second")

		want := []string{"send 4242: Turn failed: context compaction failed: the oldest turn of the context is larger than one request of the engine carries"}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if got := eng.Requests(); len(got) != 0 {
			t.Errorf("the engine was asked %d times; want none", len(got))
		}
	})
}

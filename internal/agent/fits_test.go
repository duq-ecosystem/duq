package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"unicode/utf8"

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

// carriesParts returns the measure of an engine whose one request carries the bytes of the summary and of every part
// of the messages, the tool calls and their results included.
func carriesParts(bytes int) func(engine.Request) bool {
	return func(req engine.Request) bool {
		size := len(req.Summary)
		for _, m := range req.Messages {
			for _, part := range m.Parts {
				size += len(part.Content) + len(part.Arguments)
			}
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

// Pipeline: A turn larger than the engine's request is summarised with its longest parts cut.
func TestATurnLargerThanOneRequestIsSummarisedWithItsLongestPartsCut(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = carriesParts(len(compaction) + 20_000)
		eng := summarising()
		p.Engine = eng
		first := add(t, p.Journal, input(t, "example:1", inputData{
			Kind: kindMessage, Channel: "example", Address: owner, Message: dialog.TextMessage(dialog.User, "first"),
		}))
		add(t, p.Journal, mustEvent(t, first, turnStarted, noData{}))
		parts := make([]dialog.Part, 0, 81)
		parts = append(parts, dialog.Part{Type: dialog.Text, Content: "The list is read."})
		for i := range 40 {
			parts = append(parts, dialog.ToolCalled(strconv.Itoa(i), "list", json.RawMessage(`{"prefix":"`+strings.Repeat("п", 500)+`"}`), strings.Repeat("ж", 5000), false)...)
		}
		add(t, p.Journal, mustEvent(t, first, modelReplied, repliedData{Message: dialog.Message{Role: dialog.Assistant, Parts: parts}, Session: "kept", Engine: engineName}))
		add(t, p.Journal, mustEvent(t, first, turnFinished, finishedData{}))
		add(t, p.Journal, mustEvent(t, first, answerDelivered, noData{}))

		talk(t, ch, p, "second")

		requests := eng.Requests()
		fitting(t, p, requests)
		if len(requests) != 2 {
			t.Fatalf("the engine was asked %d times; want the summarising call and the turn's", len(requests))
		}
		sent := requests[0].Messages
		if got := sent[1].Text(); got != "The list is read." {
			t.Errorf("the summarising call holds the answer %q; want it whole", got)
		}
		for _, part := range sent[1].Parts[1:] {
			if part.Type == dialog.ToolCall && !json.Valid(part.Arguments) {
				t.Fatalf("the arguments of a call are not JSON: %s", part.Arguments)
			}
			if part.Type == dialog.ToolResponse && (!utf8.ValidString(part.Content) || !strings.HasSuffix(part.Content, "… (cut: it was 10000 bytes)")) {
				t.Fatalf("a result of the summarising call is %q; want it cut at a character and marked", part.Content)
			}
		}
		if got, want := summarised(t, p), []string{fmt.Sprintf(`"through":%d`, first)}; !slices.Equal(got, want) {
			t.Errorf("the journal holds the compactions %q; want %q", got, want)
		}
	})
}

// Pipeline: A message larger than the engine's request is answered with its longest parts cut.
func TestAMessageLargerThanOneRequestIsAnsweredWithItsLongestPartsCut(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = carriesParts(2000)
		eng := summarising()
		p.Engine = eng

		talk(t, ch, p, "begin "+strings.Repeat("ж", 5000))

		requests := eng.Requests()
		fitting(t, p, requests)
		if len(requests) != 1 {
			t.Fatalf("the engine was asked %d times; want once", len(requests))
		}
		got := requests[0].Messages[0].Text()
		if !utf8.ValidString(got) || !strings.Contains(got, "begin ж") || !strings.HasSuffix(got, " bytes)") || len(got) < 1900 {
			t.Errorf("the model was given %d bytes, %.40q…; want as much of the message as is carried, marked as cut", len(got), got)
		}
	})
}

// Pipeline: A context whose summary no request carries fails the turn.
func TestAContextWhoseSummaryNoRequestCarriesFailsTheTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Fits = func(engine.Request) bool { return false }
		eng := summarising()
		p.Engine = eng
		answered(t, p.Journal, "example:1", "first", long, "kept")

		talk(t, ch, p, "second")

		want := []string{"send 4242: Turn failed: context compaction failed: the context is larger than one request of the engine carries"}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if got := eng.Requests(); len(got) != 0 {
			t.Errorf("the engine was asked %d times; want none", len(got))
		}
	})
}

// Pipeline: Observation masking prunes older tool outputs while keeping recent turns verbatim
func TestPipelineObservationMaskingPrunesOlderToolOutputsWhileKeepingRecentTurnsVerbatim(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.KeepTurns = 5
		p.Fits = carriesParts(1_000_000)
		eng := summarising()
		p.Engine = eng

		payloads := make([]string, 4)
		for i := range 4 {
			tag := fmt.Sprintf("turn-%d-payload:", i+1)
			payloads[i] = tag + strings.Repeat("x", 4000-len(tag))
			seq := add(t, p.Journal, input(t, fmt.Sprintf("example:%d", i+1), inputData{
				Kind: kindMessage, Channel: "example", Address: owner, Message: dialog.TextMessage(dialog.User, fmt.Sprintf("msg-%d", i+1)),
			}))
			add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))
			parts := append([]dialog.Part{{Type: dialog.Text, Content: fmt.Sprintf("done-%d", i+1)}},
				dialog.ToolCalled(fmt.Sprintf("call-%d", i+1), "read_log", json.RawMessage(`{"id":1}`), payloads[i], false)...)
			add(t, p.Journal, mustEvent(t, seq, modelReplied, repliedData{
				Message: dialog.Message{Role: dialog.Assistant, Parts: parts},
				Session: "kept",
				Engine:  engineName,
			}))
			add(t, p.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
			add(t, p.Journal, mustEvent(t, seq, answerDelivered, noData{}))
		}

		talk(t, ch, p, "msg-5")

		reqs := eng.Requests()
		if len(reqs) != 1 {
			t.Fatalf("len(reqs) = %d; want 1", len(reqs))
		}
		var gotOutputs []string
		for _, m := range reqs[0].Messages {
			for _, part := range m.Parts {
				if part.Type == dialog.ToolResponse {
					gotOutputs = append(gotOutputs, part.Content)
				}
			}
		}
		if len(gotOutputs) != 4 {
			t.Fatalf("len(gotOutputs) = %d; want 4", len(gotOutputs))
		}
		for i := range 2 {
			if !strings.HasSuffix(gotOutputs[i], "… [observation masked (4000 bytes); full output in journal]") ||
				!strings.HasPrefix(gotOutputs[i], fmt.Sprintf("turn-%d-payload:", i+1)) ||
				!utf8.ValidString(gotOutputs[i]) {
				t.Errorf("older turn %d ToolResponse = %q; want valid UTF-8 prefix + masked 4000-byte pointer", i+1, gotOutputs[i])
			}
		}
		for i := 2; i < 4; i++ {
			if gotOutputs[i] != payloads[i] {
				t.Errorf("recent turn %d ToolResponse len = %d; want verbatim 4000-byte output", i+1, len(gotOutputs[i]))
			}
		}
		rawReplied := strings.Join(data(t, p.Journal, modelReplied), "\n")
		for i, wantRaw := range payloads {
			if !strings.Contains(rawReplied, wantRaw) {
				t.Errorf("journal lost raw 4000-byte payload for turn %d", i+1)
			}
		}
	})
}

// Pipeline: Idle watermark compaction summarizes on CheapEngine after turn delivery without blocking live turns
func TestPipelineIdleWatermarkCompactionSummarizesOnCheapEngineAfterTurnDeliveryWithoutBlockingLiveTurns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.KeepTurns = 1
		p.Fits = carries(10_000)
		p.CompactWatermark = carries(500)

		mainEng := replying(func(text string) (string, dialog.Usage, error) {
			if text == compaction {
				return "", dialog.Usage{}, errors.New("main Engine must not run compaction when CompactEngine is set")
			}
			return "main:" + text, dialog.Usage{}, nil
		})
		cheapCompactor := replying(func(text string) (string, dialog.Usage, error) {
			if text != compaction {
				return "", dialog.Usage{}, fmt.Errorf("CompactEngine got non-compaction message %q", text)
			}
			return "background-summary", dialog.Usage{InputTokens: 120, OutputTokens: 30}, nil
		})
		p.Engine = mainEng
		p.CompactEngine = cheapCompactor

		first := answered(t, p.Journal, "example:1", "first", strings.Repeat("A", 300), "s1")

		// Turn 2 crosses CompactWatermark (75%) while staying well under Fits (100%).
		// After Turn 2 delivers, idle watermark compaction runs on CompactEngine; Turn 3 then executes directly on mainEng in 1 Step.
		stop := running(t, p)
		say(t, ch, message("m2", "second-"+strings.Repeat("B", 120)))

		if got, want := summarised(t, p), []string{fmt.Sprintf(`"through":%d`, first)}; !slices.Equal(got, want) {
			t.Fatalf("after idle post-delivery, compactions = %q; want %q", got, want)
		}
		if len(cheapCompactor.Requests()) != 1 {
			t.Fatalf("CompactEngine requests = %d; want 1", len(cheapCompactor.Requests()))
		}

		say(t, ch, message("m3", "follow-up"))
		if err := stop(); err != nil {
			t.Fatal(err)
		}

		mainReqs := mainEng.Requests()
		lastReq := mainReqs[len(mainReqs)-1]
		if lastReq.Summary != "<conversation_summary>\nbackground-summary\n</conversation_summary>" {
			t.Errorf("follow-up Summary = %q; want background-summary", lastReq.Summary)
		}
		if len(cheapCompactor.Requests()) != 1 {
			t.Errorf("CompactEngine requests after follow-up = %d; want still 1 (no extra compaction)", len(cheapCompactor.Requests()))
		}
	})
}

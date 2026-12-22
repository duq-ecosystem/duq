package agent

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/duq-ecosystem/duq/internal/tools"
)

// notices returns the input.received of the kind notice the journal holds, in order.
func notices(t *testing.T, j journal.Journal) []journal.Event {
	t.Helper()
	var out []journal.Event
	for _, e := range read(t, j) {
		if e.Type != string(inputReceived) {
			continue
		}
		var d inputData
		if err := json.Unmarshal(e.Data, &d); err != nil {
			t.Fatal(err)
		}
		if d.Kind == kindNotice {
			out = append(out, e)
		}
	}
	return out
}

func TestPipelineANoticeIsAppendedAsAnInputOfTheOwnerInTheDefaultChannel(t *testing.T) {
	t.Parallel()
	ch, p := example(t)
	a := started(t, p)

	if err := a.Notify(t.Context(), "Srv is signed in."); err != nil {
		t.Fatalf("Notify(Srv is signed in.) = %v; want nil", err)
	}

	got := notices(t, p.Journal)
	if len(got) != 1 || !strings.HasPrefix(got[0].Origin, noticeOrigin) {
		t.Fatalf("the journal holds the notices %+v; want one whose origin begins with %s", got, noticeOrigin)
	}
	raw, err := json.Marshal(inputData{
		Kind: kindNotice, Channel: "example", Address: owner, User: "owner",
		Message: dialog.TextMessage(dialog.User, "Srv is signed in."),
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(got[0].Data) != string(raw) || len(ch.Calls()) != 0 {
		t.Errorf("the notice holds %s and the channel was called %q; want %s and no call", got[0].Data, ch.Calls(), raw)
	}
}

func TestPipelineTwoNoticesOfOneTextAreTwoInputs(t *testing.T) {
	t.Parallel()
	_, p := example(t)
	a := started(t, p)

	for range 2 {
		if err := a.Notify(t.Context(), "Srv is signed in."); err != nil {
			t.Fatalf("Notify(Srv is signed in.) = %v; want nil", err)
		}
	}

	if got := notices(t, p.Journal); len(got) != 2 || got[0].Origin == got[1].Origin {
		t.Errorf("the journal holds the notices %+v; want two of different origins", got)
	}
}

// notifying starts the agent of the parts, runs it in the bubble of the test until everything waits, and gives it the
// notice of the text; then has the channel hand it the inputs, each once the agent has done what it does with the one
// before, and stops the agent, whose run must end without an error.
func notifying(t *testing.T, p Parts, text string, ch *channeltest.Channel, inputs ...channel.Inbound) {
	t.Helper()
	a := started(t, p)
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)
	go func() { ran <- a.Run(ctx) }()
	synctest.Wait()
	if err := a.Notify(t.Context(), text); err != nil {
		t.Fatalf("Notify(%s) = %v; want nil", text, err)
	}
	synctest.Wait()
	for _, m := range inputs {
		say(t, ch, m)
	}
	cancel()
	if err := <-ran; err != nil {
		t.Fatal(err)
	}
}

func TestPipelineTheModelsAnswerToANoticeIsWhatTheOwnerReceives(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Engine = enginetest.New(enginetest.Answer("Done: Srv is connected."))

		notifying(t, p, "Srv is signed in.", ch)

		if got, want := ch.Calls(), []string{"send 4242: Done: Srv is connected."}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
		want := []string{string(inputReceived), string(turnStarted), string(modelReplied), string(turnFinished), string(answerDelivered)}
		if got := typesAfter(t, p.Journal, greeting); !slices.Equal(got, want) {
			t.Errorf("the journal holds %v; want %v", got, want)
		}
	})
}

func TestPipelineANoticeLeavesAPendingApprovalPending(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{Content: "deleted"}, nil)
		p := approving(t, ch, mem, enginetest.New(enginetest.Answer("ok")))

		notifying(t, p, "Srv is signed in.", ch, press("30", "1-1", true))

		if got, want := data(t, p.Journal, approvalDecided), []string{`{"id":"1-1","status":"approved"}`}; !slices.Equal(got, want) || len(mem.Calls()) != 1 {
			t.Errorf("the journal stores the decisions %s and delete_note was called %+v; want %s and one call", got, mem.Calls(), want)
		}
		if got, want := ch.Calls(), []string{"send 4242: ok", "resolve 4242 m7", "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
	})
}

func TestPipelineANoticeWhoseModelCallFailsIsAFailedTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) { return engine.Reply{}, errors.New("E") })
		p.Engine = eng

		notifying(t, p, "Srv is signed in.", ch)
		if err := running(t, p)(); err != nil {
			t.Fatalf("Run() after a restart = %v; want nil", err)
		}

		if got, want := ch.Calls(), []string{"send 4242: Turn failed: E"}; !slices.Equal(got, want) || len(eng.Requests()) != 1 {
			t.Errorf("the channel was called %q and the engine asked %d times; want %q and once", got, len(eng.Requests()), want)
		}
	})
}

func TestPipelineANoticeAppendedBeforeAStopIsAnsweredOnceAfterTheStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		add(t, p.Journal, notice(t, noticeOrigin+"1", "Srv is signed in."))

		for range 2 {
			if err := running(t, p)(); err != nil {
				t.Fatalf("Run() = %v; want nil", err)
			}
		}

		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q; want %q", got, want)
		}
	})
}

func TestPipelineATextToldBeforeTheStartIsRefused(t *testing.T) {
	t.Parallel()
	ch, p := example(t)
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}

	notified, run := a.Notify(t.Context(), "hello"), a.Run(t.Context())

	if !errors.Is(notified, errNotStarted) || !errors.Is(run, errNotStarted) {
		t.Errorf("Notify(hello) = %v and Run() = %v; want %v twice", notified, run, errNotStarted)
	}
	if got := typesAfter(t, p.Journal, greeting); len(got) != 0 || len(ch.Calls()) != 0 {
		t.Errorf("the journal holds %v and the channel was called %q; want nothing and no call", got, ch.Calls())
	}
}

func TestPipelineANoticeTheJournalRefusesIsTheErrorOfNotify(t *testing.T) {
	t.Parallel()
	ch, p := example(t)
	j := &failingJournal{Journal: p.Journal}
	p.Journal = j
	a := started(t, p)
	j.failing.Store(true)

	if err := a.Notify(t.Context(), "hello"); !errors.Is(err, errJournal) || len(ch.Calls()) != 0 {
		t.Errorf("Notify(hello) = %v and the channel was called %q; want %v and no call", err, ch.Calls(), errJournal)
	}
}

// notice returns the input.received of a notice of the text with the origin.
func notice(t *testing.T, origin, text string) journal.Event {
	t.Helper()
	return input(t, origin, inputData{Kind: kindNotice, Channel: "example", Address: owner, Message: user(text)})
}

func TestPipelineTheContextHoldsANoticeUnderItsMark(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, p := example(t)
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng
		seq := add(t, p.Journal, notice(t, noticeOrigin+"1", "Srv is signed in."))
		add(t, p.Journal, mustEvent(t, seq, turnStarted, noData{}))

		if err := running(t, p)(); err != nil {
			t.Fatalf("Run() = %v; want nil", err)
		}
		if got, want := lastSeen(t, eng), "[notice]\nSrv is signed in."; got != want {
			t.Errorf("the model was given %q; want %q", got, want)
		}
	})
}

func TestPipelineTheSystemTextNamesTheNoticesMark(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng

		serve(t, p, ch, message("7", "hello"))

		requests := eng.Requests()
		if len(requests) != 1 {
			t.Fatalf("the engine was asked %d times; want once", len(requests))
		}
		if system, want := requests[0].System, "`[notice]`"; !strings.Contains(system, want) {
			t.Errorf("the system text is %q; want it to contain the mark %s", system, want)
		}
	})
}

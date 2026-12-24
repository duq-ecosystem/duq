package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestPipelineAPlatformThatStaysDownCallsTheEngineAtMostTwice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := inSession()
		p.Engine = eng
		stop := running(t, p)
		ch.Fail(errUnreachable)
		say(t, ch, message("one", "one"))

		if len(eng.Requests()) != 2 {
			t.Fatalf("after one, engine calls = %d; want 2", len(eng.Requests()))
		}
		waitCtx, cancelWait := context.WithTimeout(t.Context(), 24*time.Hour)
		<-waitCtx.Done()
		cancelWait()
		synctest.Wait()
		if len(eng.Requests()) != 2 {
			t.Errorf("after 24h without recovery, engine calls = %d; want 2", len(eng.Requests()))
		}
		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
	})
}

func TestPipelineARecoverySignalAfterAFailedFailureTurnStartsOneMoreTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch)
		eng := inSession()
		p.Engine = eng
		stop := running(t, p)
		ch.Fail(errUnreachable)
		say(t, ch, message("one", "one"))
		if len(eng.Requests()) != 2 {
			t.Fatalf("before recovery, engine calls = %d; want 2", len(eng.Requests()))
		}

		ch.Fail(nil)
		ch.Recover()
		synctest.Wait()

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if len(eng.Requests()) != 3 {
			t.Errorf("after recovery, engine calls = %d; want 3", len(eng.Requests()))
		}
		var sends []string
		for _, c := range ch.Calls() {
			if strings.HasPrefix(c, "send ") {
				sends = append(sends, c)
			}
		}
		if len(sends) != 3 || !strings.HasPrefix(sends[2], "send 4242: after [notice]\n") {
			t.Errorf("channel sends = %q; want 3rd send delivering recovery answer", sends)
		}
	})
}

func TestPipelineRestartingOnAWorkingPlatformAfterAFailedFailureTurnSendsOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := inSession()
		p.Engine = eng
		stop := running(t, p)
		ch.Fail(errUnreachable)
		say(t, ch, message("one", "one"))
		if err := stop(); err != nil {
			t.Fatalf("first Run() = %v", err)
		}
		if len(eng.Requests()) != 2 {
			t.Fatalf("after first run, engine calls = %d; want 2", len(eng.Requests()))
		}

		ch.Fail(nil)
		p.Engine = enginetest.New(enginetest.Answer("back online"))
		serve(t, p, ch)
		if got := ch.Calls(); len(got) != 3 || got[2] != "send 4242: back online" {
			t.Errorf("after second run, channel calls = %q; want 3rd call back online", got)
		}

		eng3 := enginetest.New(enginetest.Answer("unexpected"))
		p.Engine = eng3
		serve(t, p, ch)
		if len(eng3.Requests()) != 0 {
			t.Errorf("third run called engine %d times; want 0", len(eng3.Requests()))
		}
	})
}

func TestPipelineMultipleFailuresInOneTurnStartOneFailureTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{}, nil)
		failing := &failingPart{cards: ch, text: "Waiting.", part: 0, err: errors.New("send E")}
		p := parts(t, unsendable{cards: failing, err: errors.New("card E")})
		eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if strings.HasSuffix(req.Messages[len(req.Messages)-1].Text(), "one") {
				return callingDeleteNote("Waiting.").Step(ctx, req)
			}
			return enginetest.Answer("handled both")(ctx, req)
		})
		p.Gate, p.Engine = approval.NewGate(mem), eng

		serve(t, p, ch, message("one", "one"))

		reqs := eng.Requests()
		if len(reqs) != 2 {
			t.Fatalf("engine calls = %d; want 2", len(reqs))
		}
		var hasCard, hasSend bool
		for _, m := range reqs[1].Messages {
			if strings.HasPrefix(m.Text(), "[unshown approval for delete_note") {
				hasCard = true
			}
			if strings.HasPrefix(m.Text(), "[send failed:") {
				hasSend = true
			}
		}
		if !hasCard || !hasSend {
			t.Errorf("failure turn messages = %v; want both unshown approval and send failed", reqs[1].Messages)
		}
	})
}

func TestPipelineAFailureTurnWhoseEngineCallFailsSendsTurnFailedAndStops(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		failing := &failingPart{cards: ch, text: "after one", part: 0, err: errUnreachable}
		p := parts(t, failing)
		eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			if strings.HasSuffix(req.Messages[len(req.Messages)-1].Text(), "one") {
				return engine.Reply{Message: assistant("after one")}, nil
			}
			return engine.Reply{}, errors.New("X")
		})
		p.Engine = eng
		serve(t, p, ch, message("one", "one"))
		if len(eng.Requests()) != 2 {
			t.Errorf("engine calls = %d; want 2", len(eng.Requests()))
		}
		if got := ch.Calls(); !slices.Equal(got, []string{"send 4242: Turn failed: X"}) {
			t.Errorf("channel calls = %q; want Turn failed: X", got)
		}
	})
}

func TestPipelineAnsweringAFailureWithSilenceWithholdsTheAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		failing := &failingPart{cards: ch, text: "after one", part: 0, err: errors.New("E")}
		p := parts(t, failing)
		eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			if req.Messages[len(req.Messages)-1].Text() == "one" {
				return engine.Reply{Message: assistant("after one")}, nil
			}
			return engine.Reply{Message: assistant(silence)}, nil
		})
		p.Engine = eng

		serve(t, p, ch, message("one", "one"))

		if got := ch.Calls(); len(got) != 0 {
			t.Errorf("channel calls = %q; want none (one failed before record, failure withheld)", got)
		}
		if got := typesAfter(t, p.Journal, greeting); got[len(got)-1] != string(answerWithheld) {
			t.Errorf("journal ends with %q; want %s", got[len(got)-1], answerWithheld)
		}
	})
}

type secretKeyCommand struct {
	commandtestCommand
}

type commandtestCommand struct{}

func (commandtestCommand) Name() string        { return "key" }
func (commandtestCommand) Description() string { return "Set key" }
func (commandtestCommand) Keep(_ context.Context, words []string) ([]string, error) {
	if len(words) > 0 {
		return []string{words[0]}, nil
	}
	return nil, nil
}
func (commandtestCommand) Run(context.Context, command.Call) error { return errors.New("bad key") }

func TestPipelineAFailingSecretCommandNeverExposesItsSecretToTheModel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Commands = []command.Command{secretKeyCommand{}}
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine = eng

		serve(t, p, ch, channel.Inbound{ID: "7", Sender: owner, Address: owner, Text: "/key srv SECRET", Command: "key", Words: []string{"srv", "SECRET"}})

		events, err := p.Journal.Read(t.Context(), 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range events {
			if strings.Contains(string(ev.Data), "SECRET") || strings.Contains(ev.Origin, "SECRET") {
				t.Errorf("journal event %d (%s) leaked SECRET: %s", ev.Seq, ev.Type, string(ev.Data))
			}
		}
		for _, req := range eng.Requests() {
			for _, m := range req.Messages {
				if strings.Contains(m.Text(), "SECRET") {
					t.Errorf("engine request leaked SECRET in message %q", m.Text())
				}
			}
		}
	})
}

type unresolvableCards struct {
	cards
	err error
}

func (u unresolvableCards) ResolveApproval(context.Context, string, string) error {
	return u.err
}

func TestPipelineACardWhoseButtonsStayIsNotedInTheSameTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{}, nil)
		p := parts(t, unresolvableCards{cards: ch, err: errors.New("E")})
		eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if strings.HasSuffix(req.Messages[len(req.Messages)-1].Text(), "one") {
				return callingDeleteNote("Waiting.").Step(ctx, req)
			}
			return enginetest.Answer("ok")(ctx, req)
		})
		p.Gate, p.Engine = approval.NewGate(mem), eng

		serve(t, p, ch, message("one", "one"), message("two", "two"))

		if len(eng.Requests()) != 2 {
			t.Fatalf("engine calls = %d; want 2 (no extra failure turn)", len(eng.Requests()))
		}
		want := `[failed: the removal of the buttons of the card of delete_note: "E"]`
		if !slices.ContainsFunc(eng.Requests()[1].Messages, func(m dialog.Message) bool { return m.Text() == want }) {
			t.Errorf("second call messages = %v; want %q", eng.Requests()[1].Messages, want)
		}
		if got, wantFaults := data(t, p.Journal, faultNoted), []string{`{"action":"the removal of the buttons of the card of delete_note","error":"E"}`}; !slices.Equal(got, wantFaults) {
			t.Errorf("fault.noted = %s; want %s", got, wantFaults)
		}
	})
}

func TestPipelineAToolCallErrorReachesTheModelAsAnErrorResult(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		mem := toolstest.New()
		mem.Add(tools.Tool{Name: "store_read"}, func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{}, errors.New("the store failed")
		})
		p.Gate = approval.NewGate(mem)
		logged := logs(&p)
		var gotRes, gotListRes tools.Result
		var gotErr, gotListErr error
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			list, err := req.Tools.List(ctx)
			if err != nil {
				return engine.Reply{}, err
			}
			gotListRes, gotListErr = list[0].Call(ctx, json.RawMessage(`{}`))
			gotRes, gotErr = req.Tools.Call(ctx, "store_read", json.RawMessage(`{}`))
			return engine.Reply{Message: assistant("handled: " + gotRes.Content)}, nil
		})

		serve(t, p, ch, message("one", "one"))

		if gotErr != nil || !gotRes.IsError || gotRes.Content != "the store failed" {
			t.Errorf("tool Call = (%+v, %v); want IsError:true Content:'the store failed', err nil", gotRes, gotErr)
		}
		if gotListErr != nil || !gotListRes.IsError || gotListRes.Content != "the store failed" {
			t.Errorf("listed tool.Call = (%+v, %v); want IsError:true Content:'the store failed', err nil", gotListRes, gotListErr)
		}
		if got := ch.Calls(); !slices.Equal(got, []string{"send 4242: handled: the store failed"}) {
			t.Errorf("channel calls = %q; want handled tool error", got)
		}
		if got := logged(); !strings.Contains(got, `"msg":"tool call failed","tool":"store_read","error":"the store failed"`) {
			t.Errorf("log = %s; want tool call failed", got)
		}
	})
}

func TestPipelineAToolCallCutShortByStopReturnsWithoutFinishingTheTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		calling := make(chan struct{})
		mem := toolstest.New()
		mem.Add(tools.Tool{Name: "slow"}, func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			close(calling)
			<-ctx.Done()
			return tools.Result{}, ctx.Err()
		})
		p.Gate = approval.NewGate(mem)
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			_, err := req.Tools.Call(ctx, "slow", json.RawMessage(`{}`))
			return engine.Reply{}, err
		})
		stop := running(t, p)
		say(t, ch, message("one", "one"))
		<-calling
		if err := stop(); err != nil {
			t.Fatalf("Run() = %v; want nil", err)
		}
		events := typesAfter(t, p.Journal, greeting)
		if slices.Contains(events, string(turnFinished)) {
			t.Errorf("journal events = %v; want no turn.finished when stopped during tool call", events)
		}
		_ = journal.Event{}
	})
}

func TestPipelineAToolListErrorIsReturnedAsIs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		listErr := errors.New("list broken")
		p.Tools = func(tools.Source) tools.Provider {
			return tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
				return nil, listErr
			})
		}
		var gotErr error
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			_, gotErr = req.Tools.List(ctx)
			return engine.Reply{}, gotErr
		})

		serve(t, p, ch, message("one", "one"))

		if !errors.Is(gotErr, listErr) {
			t.Errorf("List error = %v; want %v", gotErr, listErr)
		}
	})
}

func TestTellOnlyTextCancelledContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, stalledSend{ch})
		logged := logs(&p)
		stop := running(t, p)
		handed := make(chan error, 1)
		go func() { handed <- ch.Hand(message("7", "")) }()
		synctest.Wait()
		if err := stop(); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		if err := <-handed; !errors.Is(err, context.Canceled) {
			t.Errorf("Hand(empty text) when stopped = %v; want context.Canceled", err)
		}
		if got := logged(); strings.Contains(got, "reply not sent") {
			t.Errorf("logged %s; want no reply not sent on stop", got)
		}
	})
}

func TestIntakeIgnoresPressFromStranger(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		stop := running(t, p)
		say(t, ch, channel.Inbound{ID: "p1", Sender: "stranger", Address: "stranger", Press: channel.ApprovalPress{ID: "1-1", Approved: true}})
		say(t, ch, channel.Inbound{ID: "p2", Sender: owner, Address: owner, Press: channel.ChoicePress{ID: "unknown:1"}})
		if err := stop(); err != nil {
			t.Fatalf("Run() = %v", err)
		}
		if got := typesAfter(t, p.Journal, greeting); len(got) != 0 {
			t.Errorf("journal events = %v; want none for ignored presses", got)
		}
	})
}

func TestWakeForFailureJournalError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch)
		j := &failingJournal{Journal: p.Journal}
		p.Journal = j
		a := started(t, p)

		seq := add(t, j.Journal, input(t, "example:1", inputData{Kind: kindMessage, Channel: "example", Address: owner, Message: user("one")}))
		add(t, j.Journal, mustEvent(t, seq, turnStarted, noData{}))
		add(t, j.Journal, mustEvent(t, seq, modelReplied, repliedData{Message: assistant("after one")}))
		add(t, j.Journal, mustEvent(t, seq, turnFinished, finishedData{}))
		add(t, j.Journal, stored(seq, sendFailed, `{"error":"E"}`))
		if err := a.ledger.refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
		j.failing.Store(true)
		if _, err := a.ledger.wakeForFailure(t.Context(), a.started.place); !errors.Is(err, errJournal) {
			t.Errorf("wakeForFailure with failing journal = %v; want errJournal", err)
		}
	})
}

func TestFoldRejectsUnknownEventAndApprovalStatus(t *testing.T) {
	t.Parallel()
	s := state{engine: engineName}
	if err := s.fold([]journal.Event{{Seq: 1, Type: string(inputReceived), Origin: "example:1", Data: json.RawMessage(`{"kind":"message","channel":"example","address":"4242","message":{"role":"user","parts":[{"type":"text","content":"hi"}]}}`)}}); err != nil {
		t.Fatal(err)
	}
	if err := s.fold([]journal.Event{{Seq: 2, Turn: 1, Type: "unknown.event", Data: json.RawMessage(`{}`)}}); err == nil {
		t.Error("fold(unknown.event) = nil; want error")
	}
	if err := s.fold([]journal.Event{
		{Seq: 3, Turn: 1, Type: string(approvalRequested), Data: json.RawMessage(`{"id":"1-1","tool":"x"}`)},
		{Seq: 4, Turn: 1, Type: string(approvalDecided), Data: json.RawMessage(`{"id":"1-1","status":"bogus"}`)},
	}); err == nil {
		t.Error("fold(bogus approval status) = nil; want error")
	}
}

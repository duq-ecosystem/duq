package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/commandtest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// working is an engine whose step of the message or the notice one works until it is finished, taking every message that comes; every
// other step answers at once. An answer is "after" with the messages it answers.
type working struct {
	*enginetest.Engine
	finish chan error
	mu     sync.Mutex
	took   []string
}

// at returns the engine whose step of one, after it has begun, reports as read the messages read returns of those it
// took.
func at(begin func(context.Context, engine.Request) error, read func(took []string) int) *working {
	w := &working{finish: make(chan error)}
	w.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		text := req.Messages[len(req.Messages)-1].Text()
		if !strings.HasSuffix(text, "one") {
			return enginetest.Answer("after "+text)(ctx, req)
		}
		if err := begin(ctx, req); err != nil {
			return engine.Reply{}, err
		}
		var took []string
		for {
			select {
			case m := <-req.Joining:
				took = append(took, m.Text())
				w.mu.Lock()
				w.took = append(w.took, m.Text())
				w.mu.Unlock()
			case err := <-w.finish:
				if err != nil {
					return engine.Reply{}, err
				}
				n := read(took)
				reply, err := enginetest.Answer(strings.Join(append([]string{"after one"}, took[:min(n, len(took))]...), " and "))(ctx, req)
				reply.Joined, reply.Session = n, "kept"
				return reply, err
			case <-ctx.Done():
				return engine.Reply{}, ctx.Err()
			}
		}
	})
	return w
}

// works returns the engine at whose step of one reads every message it takes.
func works() *working {
	return at(func(context.Context, engine.Request) error { return nil }, func(took []string) int { return len(took) })
}

// taken returns the messages the steps of one took.
func (w *working) taken() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.took)
}

// ends ends the running step of one with the error and waits until the agent has done what it does after it.
func (w *working) ends(err error) {
	w.finish <- err
	synctest.Wait()
}

// during runs the agent of the parts, whose engine is w, says the messages of the owner while the step of one runs, and
// ends the step with the error.
func during(t *testing.T, ch *channeltest.Channel, p Parts, w *working, cause error, messages ...channel.Inbound) {
	t.Helper()
	p.Engine = w
	stop := running(t, p)
	say(t, ch, message("1", "one"))
	for _, m := range messages {
		say(t, ch, m)
	}
	w.ends(cause)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// sent checks that the channel was called with the calls, in order.
func sent(t *testing.T, ch *channeltest.Channel, want ...string) {
	t.Helper()
	if got := ch.Calls(); !slices.Equal(got, want) {
		t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
	}
}

// Pipeline: A message sent during a step joins its turn.
// Pipeline: The outcome of a step and its joined messages are appended together.
// Pipeline: The next call holds the joined message before the answer.
// Pipeline: A journal with a joined message is read at a start.
func TestAMessageSentDuringAStepJoinsItsTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		j := &appendsJournal{Journal: p.Journal}
		p.Journal = j
		w := works()

		during(t, ch, p, w, nil, message("2", "two"))

		sent(t, ch, "send 4242: after one and [channel: example, modality: text]\ntwo")
		if got := len(w.Requests()); got != 1 {
			t.Errorf("the engine was called %d times; want once", got)
		}
		want := []string{string(inputReceived), string(turnStarted), string(inputReceived), string(turnJoined), string(modelReplied), string(turnFinished), string(answerDelivered)}
		if got := typesAfter(t, j, greeting); !slices.Equal(got, want) {
			t.Errorf("the journal holds %q; want %q", got, want)
		}
		if got, want := data(t, j, turnJoined), []string{fmt.Sprintf(`{"into":%d}`, greeting+1)}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the joined messages %s; want %s", got, want)
		}
		if appends, want := j.Appends(), []string{string(turnJoined), string(modelReplied), string(turnFinished)}; !slices.ContainsFunc(appends, func(a []string) bool { return slices.Equal(a, want) }) {
			t.Errorf("the journal was appended %v; want the outcome %v in one append", appends, want)
		}

		next := enginetest.New(enginetest.Answer("ok"))
		p.Engine = next
		stop := running(t, p)
		if got := len(next.Requests()); got != 0 {
			t.Errorf("an agent started on the journal called the engine %d times; want none", got)
		}
		say(t, ch, message("3", "three"))
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		context := []dialog.Message{user("[channel: example, modality: text]\none"), user("[channel: example, modality: text]\ntwo"), assistant("after one and [channel: example, modality: text]\ntwo"), user("[channel: example, modality: text]\nthree")}
		if got := next.Requests(); len(got) != 1 || !reflect.DeepEqual(got[0].Messages, context) || got[0].Session != "kept" {
			t.Errorf("the engine was given %+v; want %+v in the session kept", got, context)
		}
	})
}

// Pipeline: A message the model did not read is the next turn.
func TestAMessageTheModelDidNotReadIsTheNextTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		w := at(func(context.Context, engine.Request) error { return nil }, func([]string) int { return 0 })

		during(t, ch, p, w, nil, message("2", "two"))

		if got := w.taken(); !slices.Equal(got, []string{"[channel: example, modality: text]\ntwo"}) {
			t.Fatalf("the step took %q; want two", got)
		}
		sent(t, ch, "send 4242: after one", "send 4242: after [channel: example, modality: text]\ntwo")
	})
}

// Pipeline: An engine that reports more messages than it was offered fails the step.
func TestAnEngineThatReportsMoreMessagesThanItReceivedFailsTheStep(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)

		during(t, ch, p, at(func(context.Context, engine.Request) error { return nil }, func([]string) int { return 1 }), nil)

		sent(t, ch, `send 4242: Turn failed: the engine reported that the model read 1 messages sent during the step, and received 0`)
	})
}

// Pipeline: A command is a barrier.
func TestACommandHoldsBackEverythingBehindIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		p.Commands = []command.Command{commandtest.New("probe", command.Reply{Text: "probed"}, nil)}

		during(t, ch, p, works(), nil, message("2", "two"), probeCall("3"), message("4", "three"))

		sent(t, ch, "send 4242: after one and [channel: example, modality: text]\ntwo", "send 4242: probed", "send 4242: after [channel: example, modality: text]\nthree")
	})
}

// Pipeline: A message after the request of an approval closes the card.
func TestAMessageAfterTheRequestOfAnApprovalClosesTheCard(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		w := at(func(ctx context.Context, req engine.Request) error {
			_, err := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{"path":"old.md"}`))
			return err
		}, func(took []string) int { return len(took) })
		p := parts(t, ch.Approvals())
		p.Gate = approval.NewGate(deleteNote(tools.Result{}, nil))

		during(t, ch, p, w, nil, message("2", "two"))

		if got := w.taken(); got != nil {
			t.Errorf("the step took %q after it asked for an approval; want nothing", got)
		}
		if got, want := data(t, p.Journal, approvalDecided), []string{fmt.Sprintf(`{"id":"%d-1","status":"unanswered"}`, greeting+1)}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the decisions %s; want %s", got, want)
		}
		if got := ch.Calls(); got[len(got)-1] != "send 4242: after [channel: example, modality: text]\ntwo" {
			t.Errorf("the channel was called %q; want the answer to two last", got)
		}
	})
}

// Pipeline: A message does not join while an earlier card is open.
func TestAMessageDoesNotJoinWhileAnEarlierCardIsOpen(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		w := works()
		p := approving(t, ch, deleteNote(tools.Result{}, nil), w.Engine)
		add(t, p.Journal, notice(t, "notice:1", "one"))
		p.Engine = w
		stop := running(t, p)
		say(t, ch, message("2", "two"))
		w.ends(nil)
		if err := stop(); err != nil {
			t.Fatal(err)
		}

		if got := w.taken(); got != nil {
			t.Errorf("the step took %q with a card open; want nothing", got)
		}
		if got, want := data(t, p.Journal, approvalDecided), []string{`{"id":"1-1","status":"unanswered"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the decisions %s; want %s", got, want)
		}
	})
}

// Pipeline: A message that does not fit is a turn of its own.
func TestAMessageThatDoesNotFitIsATurnOfItsOwn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		w := works()
		p.Fits = holds(1)

		during(t, ch, p, w, nil, message("2", "two"))

		if got := w.taken(); got != nil {
			t.Errorf("the step took %q, with which its context is over one request; want nothing", got)
		}
		sent(t, ch, "send 4242: after one", "send 4242: after [channel: example, modality: text]\ntwo")
		if got := data(t, p.Journal, contextCompacted); len(got) != 1 {
			t.Errorf("the journal holds the compactions %s; want one, before the turn of two", got)
		}
	})
}

// Pipeline: A summary takes a turn and its joined messages together.
func TestASummaryTakesATurnAndItsJoinedMessagesTogether(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		during(t, ch, p, works(), nil, message("2", "two"))
		eng := enginetest.New(enginetest.Answer("ok"))
		p.Engine, p.Fits = eng, holds(3)

		serve(t, p, ch, message("3", "three"))

		requests := eng.Requests()
		if len(requests) != 2 {
			t.Fatalf("the engine was called %d times; want the summarising call and the turn of three", len(requests))
		}
		if want := []dialog.Message{user("[channel: example, modality: text]\nthree")}; !reflect.DeepEqual(requests[1].Messages, want) || requests[1].Summary == "" {
			t.Errorf("after the summary the engine was given %+v; want %+v", requests[1].Messages, want)
		}
	})
}

// Pipeline: A message of another place does not join.
func TestAMessageOfAnotherPlaceDoesNotJoin(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		w := works()
		elsewhere := message("2", "two")
		elsewhere.Address = "777"

		during(t, ch, p, w, nil, elsewhere, message("3", "three"))

		if got := w.taken(); got != nil {
			t.Errorf("the step took %q; want nothing", got)
		}
		sent(t, ch, "send 4242: after one", "send 777: after [channel: example, modality: text]\ntwo", "send 4242: after [channel: example, modality: text]\nthree")
	})
}

// Pipeline: A failed step leaves the message it took as the next turn.
func TestAFailedStepLeavesTheMessageItTookAsTheNextTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		w := works()

		during(t, ch, p, w, errors.New("the model is gone"), message("2", "two"))

		if got := w.taken(); !slices.Equal(got, []string{"[channel: example, modality: text]\ntwo"}) {
			t.Fatalf("the step took %q; want two", got)
		}
		sent(t, ch, "send 4242: Turn failed: the model is gone", "send 4242: after [channel: example, modality: text]\ntwo")
	})
}

// Pipeline: A cut step offers its messages again.
func TestACutStepOffersItsMessagesAgain(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		// core is whether the stop is the core's, and not that of the engine's service.
		core bool
	}{{name: "the_core", core: true}, {name: "the_engines_service"}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				w := works()
				p.Engine = w
				stop := running(t, p)
				say(t, ch, message("1", "one"))
				say(t, ch, message("2", "two"))
				if c.core {
					if err := stop(); err != nil {
						t.Fatal(err)
					}
					stop = running(t, p)
				} else {
					w.ends(engine.ErrUnreachable)
				}
				w.ends(nil)
				if err := stop(); err != nil {
					t.Fatal(err)
				}

				if got, want := w.taken(), []string{"[channel: example, modality: text]\ntwo", "[channel: example, modality: text]\ntwo"}; !slices.Equal(got, want) {
					t.Errorf("the steps took %q; want %q", got, want)
				}
				sent(t, ch, "send 4242: after one and [channel: example, modality: text]\ntwo")
			})
		})
	}
}

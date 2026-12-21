package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// deleteNote returns the tools whose one tool, delete_note, has consequences and returns the result, or fails with
// err when it is not nil.
func deleteNote(result tools.Result, err error) *toolstest.Memory {
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name: "delete_note", Description: "Deletes a note.", Consequences: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`),
	}, func(context.Context, json.RawMessage) (tools.Result, error) { return result, err })
	return mem
}

// callingDeleteNote returns the engine that calls delete_note with {"path":"old.md"} and answers the text.
func callingDeleteNote(text string) *enginetest.Engine {
	return enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if _, err := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{"path":"old.md"}`)); err != nil {
			return engine.Reply{}, err
		}
		return enginetest.Answer(text)(ctx, req)
	})
}

// requested is the approval.requested of the approval id of delete_note with the arguments, as it is stored.
func requested(id, arguments string) string {
	return fmt.Sprintf(`{"id":%q,"tool":"delete_note","description":"Deletes a note.","arguments":%s,"channel":"example","address":"4242"}`, id, arguments)
}

// asked appends to the journal, as it is stored, the delivered turn of a message whose model asked the approval id
// of delete_note with the arguments, shown as the message shown unless it is empty.
func asked(t *testing.T, j journal.Journal, id, arguments, shown string) {
	t.Helper()
	seq := add(t, j, input(t, "example:asked-"+id, inputData{
		Kind: kindMessage, Channel: "example", Address: owner, Message: dialog.TextMessage(dialog.User, "please act"),
	}))
	add(t, j, mustEvent(t, seq, turnStarted, struct{}{}))
	add(t, j, mustEvent(t, seq, modelReplied, repliedData{Message: dialog.TextMessage(dialog.Assistant, "Waiting.")}))
	add(t, j, stored(seq, approvalRequested, requested(id, arguments)))
	add(t, j, mustEvent(t, seq, turnFinished, finishedData{}))
	add(t, j, mustEvent(t, seq, answerDelivered, struct{}{}))
	if shown != "" {
		add(t, j, stored(seq, approvalShown, fmt.Sprintf(`{"id":%q,"message_id":%q}`, id, shown)))
	}
}

// press is the owner's press id on the approval.
func press(id, approvalID string, approved bool) channel.Inbound {
	return channel.Inbound{ID: id, Sender: owner, Address: owner, Approval: &channel.ApprovalPress{ID: approvalID, Approved: approved}}
}

// approving returns the parts of an agent on the default channel ch whose tool is mem and whose engine is eng, with
// the approval 1-1 of delete_note with {"path":"old.md"} shown as the message m7.
func approving(t *testing.T, ch *channeltest.Channel, mem *toolstest.Memory, eng *enginetest.Engine) Parts {
	t.Helper()
	p := parts(t, ch.Approvals())
	p.Gate, p.Engine = approval.NewGate(mem), eng
	asked(t, p.Journal, "1-1", `{"path":"old.md"}`, "m7")
	return p
}

func TestPipelineAGatedToolTurnRecordsTheRequestAndDeliversTheCardInTheDefaultChannel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		primary, secondary := channeltest.New("example"), channeltest.New("secondary")
		p := parts(t, primary.Approvals())
		mem := deleteNote(tools.Result{}, nil)
		p.Gate, p.Engine = approval.NewGate(mem), callingDeleteNote("Waiting.")
		p.Channels, p.Identity = append(p.Channels, secondary.Plain()), paired(t, "example", "secondary")
		stop := running(t, p)

		say(t, secondary, message("7", "delete old.md"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got := mem.Calls(); len(got) != 0 {
			t.Errorf("delete_note was called %+v, want no call", got)
		}
		if got, want := secondary.Calls(), []string{"send 4242: Waiting."}; !slices.Equal(got, want) {
			t.Errorf("the secondary channel was called %q, want %q", got, want)
		}
		if got, want := primary.Calls(), []string{`card 4242: 4-1 delete_note {"path":"old.md"}`}; !slices.Equal(got, want) {
			t.Errorf("the default channel was called %q, want %q", got, want)
		}
		if got, want := data(t, p.Journal, approvalRequested), []string{requested("4-1", `{"path":"old.md"}`)}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the requests %s, want %s", got, want)
		}
		if got, want := data(t, p.Journal, approvalShown), []string{`{"id":"4-1","message_id":"m1"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the cards shown as %s, want %s", got, want)
		}
	})
}

func TestPipelineTheApprovalsOfAStepAreNamedByTheTurnAndTheirOrder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		p.Gate = approval.NewGate(deleteNote(tools.Result{}, nil))
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			for _, path := range []string{"old.md", "new.md"} {
				if _, err := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{"path":"`+path+`"}`)); err != nil {
					return engine.Reply{}, err
				}
			}
			return enginetest.Answer("Waiting.")(ctx, req)
		})
		stop := running(t, p)

		say(t, ch, message("7", "delete both"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		want := []string{requested("4-1", `{"path":"old.md"}`), requested("4-2", `{"path":"new.md"}`)}
		if got := data(t, p.Journal, approvalRequested); !slices.Equal(got, want) {
			t.Errorf("the journal stores the requests %s, want %s", got, want)
		}
	})
}

func TestPipelineAnUnsentConfirmationCardIsSentAfterARestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		mem := deleteNote(tools.Result{}, nil)
		p.Gate = approval.NewGate(mem)
		asked(t, p.Journal, "1-1", `{"path":"old.md"}`, "")

		if err := running(t, p)(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{`card 4242: 1-1 delete_note {"path":"old.md"}`}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		if got, want := data(t, p.Journal, approvalShown), []string{`{"id":"1-1","message_id":"m1"}`}; !slices.Equal(got, want) || len(mem.Calls()) != 0 {
			t.Errorf("the journal stores the cards shown as %s and delete_note was called %+v, want %s and no call", got, mem.Calls(), want)
		}
	})
}

func TestAGatedToolTurnWithASilentAnswerSendsTheCard(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		p.Gate, p.Engine = approval.NewGate(deleteNote(tools.Result{}, nil)), callingDeleteNote(silence)
		stop := running(t, p)

		say(t, ch, message("7", "delete"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{`card 4242: 4-1 delete_note {"path":"old.md"}`}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		want := []string{inputReceived, turnStarted, modelReplied, approvalRequested, turnFinished, answerWithheld, approvalShown}
		if got := typesAfter(t, p.Journal, greeting); !slices.Equal(got, want) {
			t.Errorf("the journal holds %v, want %v", got, want)
		}
	})
}

func TestAGatedToolTurnWhoseEngineFailsRecordsNoApproval(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		mem := deleteNote(tools.Result{}, nil)
		p.Gate = approval.NewGate(mem)
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if _, err := req.Tools.Call(ctx, "delete_note", json.RawMessage(`{"path":"old.md"}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{}, errors.New("boom")
		})
		stop := running(t, p)

		say(t, ch, message("7", "delete"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"send 4242: Turn failed: boom"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		if got := data(t, p.Journal, approvalRequested); len(got) != 0 || len(mem.Calls()) != 0 {
			t.Errorf("the journal stores the requests %s and delete_note was called %+v, want neither", got, mem.Calls())
		}
	})
}

func TestPipelineAPendingApprovalNeverExpiresOverTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{Content: "removed old.md"}, nil)
		eng := enginetest.New(enginetest.Answer("Done."))
		p := approving(t, ch, mem, eng)
		stop := running(t, p)
		month, cancel := context.WithTimeout(t.Context(), 30*24*time.Hour)
		<-month.Done()
		cancel()

		say(t, ch, press("10", "1-1", true))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"resolve 4242 m7", "send 4242: Done."}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		if got := mem.Calls(); len(got) != 1 || string(got[0].Arguments) != `{"path":"old.md"}` {
			t.Errorf("delete_note was called %+v, want once with the frozen arguments", got)
		}
		if got, want := lastSeen(eng), "[approved tool delete_note ({\"path\":\"old.md\"}): executed]\nremoved old.md"; got != want {
			t.Errorf("the model was given %q, want %q", got, want)
		}
		want := []string{
			`{"kind":"approval","channel":"example","address":"4242","user":"owner","approval_id":"1-1","approved":true,"message":{"role":"","parts":null}}`,
			`{"id":"1-1","status":"approved"}`,
			`{"id":"1-1","tool":"delete_note","content":"removed old.md","is_error":false}`,
		}
		inputs := data(t, p.Journal, inputReceived)
		if got := slices.Concat(inputs[len(inputs)-1:], data(t, p.Journal, approvalDecided), data(t, p.Journal, toolExecuted)); !slices.Equal(got, want) {
			t.Errorf("the journal stores the press, its decision and its call as %s, want %s", got, want)
		}
	})
}

func TestPipelineARestartAfterToolExecutionDoesNotRunTheToolTwice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{Content: "should not run"}, nil)
		eng := enginetest.New(enginetest.Answer("All set."))
		p := approving(t, ch, mem, eng)
		seq := add(t, p.Journal, input(t, "example:10", inputData{
			Kind: kindApproval, Channel: "example", Address: owner, ApprovalID: "1-1", Approved: true,
		}))
		add(t, p.Journal, stored(seq, approvalDecided, `{"id":"1-1","status":"approved"}`))
		add(t, p.Journal, stored(seq, toolExecuted, `{"id":"1-1","tool":"delete_note","content":"already deleted","is_error":false}`))

		if err := running(t, p)(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"send 4242: All set."}; !slices.Equal(got, want) || len(mem.Calls()) != 0 {
			t.Errorf("the channel was called %q and delete_note %+v, want %q and no call", got, mem.Calls(), want)
		}
		if got, want := lastSeen(eng), "[approved tool delete_note ({\"path\":\"old.md\"}): executed]\nalready deleted"; got != want {
			t.Errorf("the model was given %q, want %q", got, want)
		}
	})
}

func TestPipelinePressingRejectClearsTheCardAndNeverRunsTheTool(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{}, nil)
		eng := enginetest.New(enginetest.Answer("Understood."))
		p := approving(t, ch, mem, eng)
		stop := running(t, p)

		say(t, ch, press("11", "1-1", false))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"resolve 4242 m7", "send 4242: Understood."}; !slices.Equal(got, want) || len(mem.Calls()) != 0 {
			t.Errorf("the channel was called %q and delete_note %+v, want %q and no call", got, mem.Calls(), want)
		}
		if got, want := data(t, p.Journal, approvalDecided), []string{`{"id":"1-1","status":"rejected"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the decisions %s, want %s", got, want)
		}
		if got, want := lastSeen(eng), `[rejected tool delete_note ({"path":"old.md"}): the owner declined this action]`; got != want {
			t.Errorf("the model was given %q, want %q", got, want)
		}
	})
}

func TestPipelineAStrangersButtonPressIsRefusedBeforeTheJournal(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{}, nil)
		p := approving(t, ch, mem, enginetest.New(enginetest.Answer("ok")))
		before := len(read(t, p.Journal))
		stop := running(t, p)

		say(t, ch, channel.Inbound{ID: "10", Sender: "99", Address: "99", Approval: &channel.ApprovalPress{ID: "1-1", Approved: true}})

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if after := len(read(t, p.Journal)); after != before || len(ch.Calls()) != 0 || len(mem.Calls()) != 0 {
			t.Fatalf("the journal grew from %d to %d events, the channel was called %q and delete_note %+v, want nothing", before, after, ch.Calls(), mem.Calls())
		}
	})
}

func TestPipelineATurnThatEndsWithoutAStepIsWrittenInOneAppend(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, approval string
		before         channel.Inbound
	}{
		{"Pipeline: A second button press on a decided approval does nothing", "1-1", press("10", "1-1", true)},
		{"Pipeline: Pressing Approve on a card closed by a later message never runs the tool", "1-1", message("10", "never mind")},
		{"an unknown approval", "999-1", channel.Inbound{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				mem := deleteNote(tools.Result{}, nil)
				eng := enginetest.New(enginetest.Answer("ok"))
				p := approving(t, ch, mem, eng)
				j := &appendsJournal{Journal: p.Journal}
				p.Journal = j
				stop := running(t, p)
				if c.before.ID != "" {
					say(t, ch, c.before)
				}
				calls, steps, sent := len(mem.Calls()), len(eng.Requests()), len(ch.Calls())

				say(t, ch, press("11", c.approval, true))

				if err := stop(); err != nil {
					t.Fatal(err)
				}
				if len(mem.Calls()) != calls || len(eng.Requests()) != steps || len(ch.Calls()) != sent {
					t.Errorf("the press called delete_note %+v, the engine %d times and the channel %q, want nothing more", mem.Calls(), len(eng.Requests()), ch.Calls())
				}
				appends := j.Appends()
				if got, want := appends[len(appends)-2:], [][]string{{turnStarted, turnFinished}, {answerWithheld}}; !slices.EqualFunc(got, want, slices.Equal) {
					t.Errorf("the press ended with the appends %v, want %v", got, want)
				}
			})
		})
	}
}

func TestPipelineSendingANewMessageClearsTheOldCardAndTellsTheModelTheOwnerDidNotAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		mem := deleteNote(tools.Result{}, nil)
		eng := enginetest.New(enginetest.Answer("Let me check."))
		p := approving(t, ch, mem, eng)
		stop := running(t, p)

		say(t, ch, message("20", "actually wait, what is inside old.md?"))

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{"resolve 4242 m7", "send 4242: Let me check."}; !slices.Equal(got, want) || len(mem.Calls()) != 0 {
			t.Errorf("the channel was called %q and delete_note %+v, want %q and no call", got, mem.Calls(), want)
		}
		if got, want := data(t, p.Journal, approvalDecided), []string{`{"id":"1-1","status":"unanswered"}`}; !slices.Equal(got, want) {
			t.Errorf("the journal stores the decisions %s, want %s", got, want)
		}
		want := "[unanswered approval for delete_note ({\"path\":\"old.md\"}): the owner sent a new message without answering the confirmation prompt; the action did not run]\nactually wait, what is inside old.md?"
		if got := lastSeen(eng); got != want {
			t.Errorf("the model was given %q, want %q", got, want)
		}
	})
}

func TestTheOutcomeOfAnApprovedCallIsAnswered(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		result tools.Result
		err    error
		sent   string
	}{
		{"a call that fails fails the turn", tools.Result{}, errors.New("disk offline"), "send 4242: Turn failed: disk offline"},
		{"an error result is told to the model", tools.Result{Content: "not found", IsError: true}, nil, "send 4242: ok"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				eng := enginetest.New(enginetest.Answer("ok"))
				p := approving(t, ch, deleteNote(c.result, c.err), eng)
				stop := running(t, p)

				say(t, ch, press("10", "1-1", true))

				if err := stop(); err != nil {
					t.Fatal(err)
				}
				if got, want := ch.Calls(), []string{"resolve 4242 m7", c.sent}; !slices.Equal(got, want) {
					t.Errorf("the channel was called %q, want %q", got, want)
				}
				if c.err == nil {
					if got, want := lastSeen(eng), "[approved tool delete_note ({\"path\":\"old.md\"}): error]\nnot found"; got != want {
						t.Errorf("the model was given %q, want %q", got, want)
					}
				} else if len(eng.Requests()) != 0 {
					t.Errorf("the engine was called %d times, want none", len(eng.Requests()))
				}
			})
		})
	}
}

func TestOpenApprovalsAreClosedInOrderBeforeACommandOfTheMessenger(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		eng := enginetest.New(enginetest.Answer("All quiet."))
		p.Engine = eng
		asked(t, p.Journal, "1-1", `{"path":"a.md"}`, "m1")
		asked(t, p.Journal, "2-1", `{"path":"b.md"}`, "m2")
		stop := running(t, p)

		say(t, ch, channel.Inbound{ID: "30", Sender: owner, Address: owner, Text: "/status", Command: "status"})

		if err := stop(); err != nil {
			t.Fatal(err)
		}
		want := []string{"resolve 4242 m1", "resolve 4242 m2", "send 4242: All quiet."}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		seen := "[unanswered approval for delete_note ({\"path\":\"a.md\"}): the owner sent a new message without answering the confirmation prompt; the action did not run]\n" +
			"[unanswered approval for delete_note ({\"path\":\"b.md\"}): the owner sent a new message without answering the confirmation prompt; the action did not run]\n" +
			"[command /status]\n/status"
		if got := lastSeen(eng); got != seen {
			t.Errorf("the model was given %q, want %q", got, seen)
		}
	})
}

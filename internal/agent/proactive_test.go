package agent

import (
	"context"
	"fmt"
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
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/persona"
)

type draftSignalChannel struct {
	channel.Channel
	drafts    channel.Drafts
	approvals channel.Approvals
	onDraft   func(channel.Draft)
}

func (c *draftSignalChannel) Draft(ctx context.Context, address string, id int64, d channel.Draft) {
	c.drafts.Draft(ctx, address, id, d)
	if c.onDraft != nil {
		c.onDraft(d)
	}
}

func (c *draftSignalChannel) SendApproval(ctx context.Context, address string, card channel.ApprovalCard) (string, error) {
	return c.approvals.SendApproval(ctx, address, card)
}

func (c *draftSignalChannel) ResolveApproval(ctx context.Context, address, messageID string) error {
	return c.approvals.ResolveApproval(ctx, address, messageID)
}

// Pipeline: Autonomous turns stream thoughts to default channel and withhold NO_REPLY.
func TestPipelineAutonomousTurnsStreamThoughtsToDefaultChannelAndWithholdSilence(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		drafted := make(chan string, 16)
		base := ch.Drafts()
		draftsCh, ok := base.(channel.Drafts)
		if !ok {
			t.Fatal("ch.Drafts() does not implement channel.Drafts")
		}
		approvalsCh, ok := base.(channel.Approvals)
		if !ok {
			t.Fatal("ch.Drafts() does not implement channel.Approvals")
		}
		wrapped := &draftSignalChannel{
			Channel:   base,
			drafts:    draftsCh,
			approvals: approvalsCh,
			onDraft: func(d channel.Draft) {
				if d.Thinking != "" {
					drafted <- d.Thinking
				}
			},
		}
		p := parts(t, wrapped)
		p.Journal = journaltest.New()
		p.Identity = paired(t, "example")
		greet(t, p.Journal, current.Name)

		var step int
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			step++
			wantThought := fmt.Sprintf("thought-%d", step)
			if req.Watch != nil {
				req.Watch(dialog.Message{
					Role:  dialog.Assistant,
					Parts: []dialog.Part{{Type: dialog.Reasoning, Content: wantThought}},
				})
				for {
					select {
					case <-ctx.Done():
						return engine.Reply{}, ctx.Err()
					case got := <-drafted:
						if got == wantThought {
							goto doneThought
						}
					}
				}
			}
		doneThought:
			if step == 1 {
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, silence)}, nil
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Heads up")}, nil
		})

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a, err := New(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Start(ctx); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- a.Run(ctx) }()
		synctest.Wait()

		if err := a.Trigger(ctx, "t1", TriggerInput{ID: "id1", Name: "check", Prompt: "Check status"}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if err := a.Trigger(ctx, "t2", TriggerInput{ID: "id2", Name: "alert", Prompt: "Send update"}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}

		calls := ch.Calls()
		hasThought1 := slices.ContainsFunc(calls, func(c string) bool { return strings.Contains(c, "draft") && strings.Contains(c, "thought-1") })
		hasThought2 := slices.ContainsFunc(calls, func(c string) bool { return strings.Contains(c, "draft") && strings.Contains(c, "thought-2") })
		if !hasThought1 || !hasThought2 {
			t.Fatalf("calls = %q; want thoughts streamed for both autonomous turns", calls)
		}
		if !slices.Contains(calls, "send 4242: Heads up") {
			t.Fatalf("calls = %q; want send 4242: Heads up", calls)
		}
		for _, c := range calls {
			if strings.HasPrefix(c, "send ") && c != "send 4242: Heads up" {
				t.Fatalf("unexpected send call %q on silent NO_REPLY turn", c)
			}
		}
	})
}

// Pipeline: Startup version signal emits bracketed startup header and persona stays bounded.
func TestPipelineStartupVersionSignalEmitsHeaderAndPersonaStaysBounded(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		p.Journal = journaltest.New()
		p.Identity = paired(t, "example")
		eng := enginetest.New(enginetest.Answer("Updated to 1.2.3.4"))
		p.Engine = eng

		_, inputs, err := greetOn(t, p, current)
		if err != nil {
			t.Fatal(err)
		}
		if len(inputs) != 1 || !strings.HasPrefix(inputs[0].Message.Text(), "[startup: version 1.2.3.4]\n\n") {
			t.Fatalf("version input = %+v; want [startup: version 1.2.3.4] prefix", inputs)
		}

		compiled := persona.Compile(persona.Capabilities{
			Channels: []string{"telegram"},
			Speech:   true,
			Nodes:    true,
			Client:   true,
			Media:    true,
		}, persona.Marks{
			Silence:       silence,
			Command:       commandMark,
			Unanswered:    unansweredMark,
			Notice:        noticeMark,
			OwnerLanguage: ownerLanguageMark,
		})
		if len(compiled.Agent) > persona.MaxAgentBytes {
			t.Fatalf("len(Compiled.Agent) = %d > %d", len(compiled.Agent), persona.MaxAgentBytes)
		}
		for _, want := range []string{"[startup: version <v>]", `[trigger "<name>" (id: <id>)]`} {
			if !strings.Contains(compiled.Agent, want) {
				t.Errorf("Compiled.Agent missing %q", want)
			}
		}
	})
}

// Pipeline: Silent autonomous turns preserve kept owner turns during compaction.
// Pipeline: Silent autonomous turns preserve kept turns in compaction.
func TestPipelineSilentAutonomousTurnsPreserveKeptOwnerTurns(t *testing.T) {
	t.Parallel()
	// With 3 owner turns [1, 2, 3] and 3 silent turns [4, 5, 6], keep=2 preserves owner turns 2 and 3 and summarises only [1].
	turns := []int64{1, 2, 3, 4, 5, 6}
	silent := map[int64]bool{4: true, 5: true, 6: true}
	if got := trimKeptTurns(turns, 2, silent); !slices.Equal(got, []int64{1}) {
		t.Fatalf("trimKeptTurns(%v, 2, silent{4,5,6}) = %v; want [1]", turns, got)
	}

	// Fallback when <= keep non-silent turns exist: still returns summarisable prefix turns[:len-keep] so silent turns never deadlock fit().
	turnsFallback := []int64{10, 20, 30, 40}
	silentTail := map[int64]bool{30: true, 40: true}
	if gotFallback := trimKeptTurns(turnsFallback, 2, silentTail); !slices.Equal(gotFallback, []int64{10, 20}) {
		t.Fatalf("fallback trimKeptTurns = %v; want [10 20]", gotFallback)
	}
	if gotZero := trimKeptTurns([]int64{1, 2}, 0, nil); !slices.Equal(gotZero, []int64{1, 2}) {
		t.Fatalf("trimKeptTurns(keep=0) = %v; want [1 2]", gotZero)
	}
	if gotExact := trimKeptTurns([]int64{1, 2}, 2, nil); !slices.Equal(gotExact, []int64{1, 2}) {
		t.Fatalf("trimKeptTurns(len==keep) = %v; want [1 2]", gotExact)
	}
}

func TestStateFoldTracksSilentAutonomousTurnsOnlyAndPrunesOnCompaction(t *testing.T) {
	t.Parallel()
	s := &state{}
	appendTurn := func(seq int64, k kind, withApproval, withheld bool) {
		in := inputData{Kind: k, Channel: "example", Address: owner, User: "owner", Message: dialog.TextMessage(dialog.User, "hi")}
		events := []journal.Event{
			mustEvent(t, 0, inputReceived, in),
			mustEvent(t, seq, turnStarted, noData{}),
		}
		if withApproval {
			events = append(events, mustEvent(t, seq, approvalRequested, approvalRequestedData{ID: fmt.Sprintf("%d-1", seq), Tool: "t", Channel: "example", Address: owner}))
		}
		events = append(events,
			mustEvent(t, seq, modelReplied, repliedData{Message: dialog.TextMessage(dialog.Assistant, silence)}),
			mustEvent(t, seq, turnFinished, finishedData{}),
		)
		if withheld {
			events = append(events, mustEvent(t, seq, answerWithheld, noData{}))
		} else {
			events = append(events, mustEvent(t, seq, answerDelivered, noData{}))
		}
		events[0].Seq = seq
		if err := s.fold(events); err != nil {
			t.Fatalf("fold(seq=%d): %v", seq, err)
		}
	}

	appendTurn(1, kindMessage, false, true) // owner turn with NO_REPLY: NOT silent autonomous
	appendTurn(2, kindTrigger, true, true)  // trigger with approval: NOT silent
	appendTurn(3, kindTrigger, false, true) // silent trigger: silent
	appendTurn(4, kindSignal, false, false) // delivered signal: NOT silent
	appendTurn(5, kindNotice, false, true)  // silent notice: silent

	silent := s.mainThread().silent
	if silent[1] || silent[2] || silent[4] {
		t.Fatalf("unexpected silent flags: %+v", silent)
	}
	if !silent[3] || !silent[5] {
		t.Fatalf("missing silent flags for seq 3 and 5: %+v", silent)
	}
	compactEvs := []journal.Event{
		mustEvent(t, 0, inputReceived, inputData{Kind: kindMessage, Channel: "example", Address: owner, User: "owner", Message: dialog.TextMessage(dialog.User, "next")}),
		mustEvent(t, 6, turnStarted, noData{}),
		mustEvent(t, 6, contextCompacted, compactedData{Summary: "sum", Through: 3}),
	}
	compactEvs[0].Seq = 6
	if err := s.fold(compactEvs); err != nil {
		t.Fatalf("compact fold: %v", err)
	}
	if silent[3] || !silent[5] {
		t.Fatalf("after compact through=3, silent = %+v; want 3 pruned and 5 kept", silent)
	}

	// Owner message joining a running autonomous turn disqualifies it from silent compaction eviction.
	joinedTurn := []journal.Event{
		mustEvent(t, 0, inputReceived, inputData{Kind: kindTrigger, Channel: "example", Address: owner, User: "owner", Message: dialog.TextMessage(dialog.User, "check")}),
		mustEvent(t, 7, turnStarted, noData{}),
		mustEvent(t, 0, inputReceived, inputData{Kind: kindMessage, Channel: "example", Address: owner, User: "owner", Message: dialog.TextMessage(dialog.User, "still there?")}),
		mustEvent(t, 8, turnJoined, joinedData{Into: 7}),
		mustEvent(t, 7, modelReplied, repliedData{Message: dialog.TextMessage(dialog.Assistant, silence)}),
		mustEvent(t, 7, turnFinished, finishedData{}),
		mustEvent(t, 7, answerWithheld, noData{}),
	}
	joinedTurn[0].Seq = 7
	joinedTurn[2].Seq = 8
	if err := s.fold(joinedTurn); err != nil {
		t.Fatalf("joinedTurn fold: %v", err)
	}
	if silent[7] {
		t.Fatalf("autonomous turn 7 with joined owner message must not be marked silent: %+v", silent)
	}
}

package agent

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

// written is an assistant message with the reasoning, when not empty, and the text, when not empty.
func written(reasoning, text string) dialog.Message {
	m := dialog.Message{Role: dialog.Assistant}
	if reasoning != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: reasoning})
	}
	if text != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: text})
	}
	return m
}

// drafting runs the agent on the channel with drafts whose engine's step is the step, and has it take the owner's
// message, the turn 4; stop ends the run and returns what Run returned.
func drafting(t *testing.T, ch *channeltest.Channel, step enginetest.Step) (stop func() error) {
	t.Helper()
	p := parts(t, ch.Drafts())
	p.Engine = enginetest.New(step)
	stop = running(t, p)
	say(t, ch, message("7", "hello"))
	return stop
}

// empty is the line of the first draft of the turn 4, which has written nothing yet.
const empty = "draft 4242 4:  | "

func TestPipelineTheFirstDraftIsTheThinking(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		release := make(chan struct{})
		stop := drafting(t, ch, func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			<-release
			return enginetest.Answer("ok")(ctx, req)
		})

		if got, want := ch.Calls(), []string{empty}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		close(release)
		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
	})
}

// Pipeline: The draft of a turn is named by the turn.
func TestTheDraftShowsTheThinkingBesideWhatMayBeShown(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		reports := make(chan dialog.Message)
		stop := drafting(t, ch, func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			for m := range reports {
				req.Watch(m)
			}
			return enginetest.Answer("Hi")(ctx, req)
		})

		for _, m := range []dialog.Message{written("Plan", ""), written("Plan", "Hello"), written("Plan", "NO_REPLY\nHi"), written("Plan", "NO_")} {
			reports <- m
			synctest.Wait()
		}
		close(reports)
		synctest.Wait()

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := ch.Calls(), []string{empty, "draft 4242 4:  | Plan", "draft 4242 4: Hello | Plan", "draft 4242 4: Hi | Plan", "draft 4242 4:  | Plan", "send 4242: Hi"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

// Pipeline: A report during a slow draft does not block the engine.
func TestPipelineOnlyTheLatestStateFollowsASlowDraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		release := ch.Hold()
		write := make(chan struct{})
		stop := drafting(t, ch, func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			<-write
			for _, text := range []string{"One", "One two", "One two three"} {
				req.Watch(written("", text))
			}
			<-ctx.Done()
			return engine.Reply{}, ctx.Err()
		})

		write <- struct{}{}
		synctest.Wait()
		release()
		synctest.Wait()

		if got, want := ch.Calls(), []string{empty, "draft 4242 4: One two three | "}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
	})
}

func TestPipelineNoDraftAfterTheOutcome(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		release := ch.Hold()
		write := make(chan struct{})
		stop := drafting(t, ch, func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			<-write
			req.Watch(written("", "Late"))
			return enginetest.Answer("ok")(ctx, req)
		})

		write <- struct{}{}
		synctest.Wait()
		release()
		synctest.Wait()

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := ch.Calls(), []string{empty, "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

// Pipeline: A draft the platform does not show leaves the turn its answer.
func TestPipelineADraftThePlatformDoesNotShowLeavesTheTurnItsAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ch.Fail(errors.New("refused"))
		write := make(chan struct{})
		stop := drafting(t, ch, func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			<-write
			req.Watch(written("", "Hi"))
			<-write
			ch.Fail(nil)
			return enginetest.Answer("Hi")(ctx, req)
		})

		write <- struct{}{}
		synctest.Wait()
		write <- struct{}{}
		synctest.Wait()

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := ch.Calls(), []string{empty, "draft 4242 4: Hi | ", "send 4242: Hi"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

// stalledDraft is a channel whose every draft waits until its context ends.
type stalledDraft struct{ cards }

func (stalledDraft) Draft(ctx context.Context, _ string, _ int64, _ channel.Draft) { <-ctx.Done() }

// Pipeline: A draft on its way ends when the model call returns.
func TestPipelineADraftOnItsWayEndsWhenTheModelCallReturns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, stalledDraft{ch})
		p.Engine = enginetest.New(enginetest.Answer("ok"))

		serve(t, p, ch, message("7", "hello"))

		if got, want := ch.Calls(), []string{"send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

// Pipeline: The beginning of the marker is held back.
func TestPipelineTheDraftNeverShowsTheMarker(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]string{
		"": "", " \n": "", "NO_": "", " no_reply ": "", "NO_REPLY\n": "",
		"NO_REPLY\nHi": "Hi", "No, thanks": "No, thanks", "Hello": "Hello",
		"NO_REPLY \nDone.": "Done.", "NO_REPLY\r\nDone.": "Done.", " NO_REPLY\nDone.": "Done.", "\nNO_REPLY\nDone.": "Done.",
		"Here it is.\nNO_": "Here it is.", "Here it is.\n\nno_reply ": "Here it is.", "Here it is.\nNo, thanks": "Here it is.\nNo, thanks",
		"NO_REPLY.": "NO_REPLY.", "I could reply NO_REPLY here.": "I could reply NO_REPLY here.", "One.\nNO_REPLY\nTwo.": "One.\nTwo.", "NO_REPLY\nNO_REPLY\nDone.": "Done.",
	} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				write := make(chan struct{})
				stop := drafting(t, ch, func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					<-write
					req.Watch(written("", answer))
					<-ctx.Done()
					return engine.Reply{}, ctx.Err()
				})

				write <- struct{}{}
				synctest.Wait()

				if got, want := ch.Calls(), []string{empty, "draft 4242 4: " + want + " | "}; !slices.Equal(got, want) {
					t.Errorf("the channel %s was called %q while the model wrote %q; want %q", ch.Name(), got, answer, want)
				}
				if err := stop(); err != nil {
					t.Errorf("Run() = %v; want nil", err)
				}
			})
		})
	}
}

func TestPipelineAChannelWithoutDraftsGetsTheAnswerAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Approvals())
		p.Fits, p.KeepTurns = carries(2*len(long)+50), 1
		answered(t, p.Journal, "example:1", "first", long, "kept")
		answered(t, p.Journal, "example:2", "second", long, "kept")
		eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if req.Watch != nil {
				req.Watch(written("Plan", "Hello"))
			}
			if req.Messages[len(req.Messages)-1].Text() == compaction {
				return enginetest.Answer("summary")(ctx, req)
			}
			return enginetest.Answer("Hello")(ctx, req)
		})
		p.Engine = eng

		serve(t, p, ch, message("7", "hello"))

		for i, req := range eng.Requests() {
			if req.Watch != nil {
				t.Errorf("request %d on a channel without drafts had a non-nil Watch", i)
			}
		}
		if got, want := ch.Calls(), []string{"send 4242: Hello"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

// Pipeline: A compacting turn streams summary progress and clears compaction when summarising ends.
// Pipeline: Compacting turns stream summary progress and end compaction before answering.
func TestPipelineACompactingTurnShowsTheCompactionBeforeAndDuringTheSummarisingCall(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Drafts())
		p.Fits, p.KeepTurns = carries(2*len(long)+50), 1
		answered(t, p.Journal, "example:1", "first", long, "kept")
		answered(t, p.Journal, "example:2", "second", long, "kept")

		compactReports := make(chan dialog.Message)
		answerReports := make(chan dialog.Message)
		stream := func(ctx context.Context, reports <-chan dialog.Message, watch func(dialog.Message)) error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case m, ok := <-reports:
					if !ok {
						return nil
					}
					watch(m)
				}
			}
		}
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if req.Messages[len(req.Messages)-1].Text() == compaction {
				if req.Watch == nil {
					return engine.Reply{}, errors.New("summarising call has no watcher")
				}
				if err := stream(ctx, compactReports, req.Watch); err != nil {
					return engine.Reply{}, err
				}
				return enginetest.Answer("summary")(ctx, req)
			}
			if err := stream(ctx, answerReports, req.Watch); err != nil {
				return engine.Reply{}, err
			}
			return enginetest.Answer("Final answer")(ctx, req)
		})

		stop := running(t, p)
		defer func() {
			if err := stop(); err != nil {
				t.Errorf("Run() = %v; want nil", err)
			}
		}()
		say(t, ch, message("9", "third"))
		synctest.Wait()

		if got, want := ch.Calls(), []string{"draft 4242 14 compacting: "}; !slices.Equal(got, want) {
			t.Fatalf("before summarising reports, channel calls = %q; want %q", got, want)
		}

		for _, m := range []dialog.Message{
			written("Scanning earlier turns", ""),
			written("Scanning earlier turns", "## Решения\nПеренесли доску в duq-hub"),
		} {
			compactReports <- m
			synctest.Wait()
		}
		close(compactReports)
		synctest.Wait()

		if calls := ch.Calls(); calls[len(calls)-1] != "draft 4242 14:  | " {
			t.Fatalf("after compaction ended and before answer streamed, last call = %q; want non-compacting empty draft", calls[len(calls)-1])
		}

		answerReports <- written("Formulating reply", "Final")
		synctest.Wait()
		close(answerReports)
		synctest.Wait()

		want := []string{
			"draft 4242 14 compacting: ",
			"draft 4242 14 compacting: ",
			"draft 4242 14 compacting: ## Решения\nПеренесли доску в duq-hub",
			"draft 4242 14:  | ",
			"draft 4242 14: Final | Formulating reply",
			"send 4242: Final answer",
		}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("channel calls = %q; want %q", got, want)
		}
	})
}

func TestTwoCompactionPassesResetAndStreamOnTheSameDraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		p := parts(t, ch.Drafts())
		p.Fits, p.KeepTurns = carries(2*len(long)+120), 1
		answered(t, p.Journal, "example:1", "first", long, "kept")
		answered(t, p.Journal, "example:2", "second", long, "kept")
		answered(t, p.Journal, "example:3", "third", long, "kept")

		next := make(chan struct{})
		pass := 0
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if req.Messages[len(req.Messages)-1].Text() == compaction {
				pass++
				if pass == 1 {
					req.Watch(written("", "First pass summary"))
				} else {
					req.Watch(written("", "Second pass summary"))
				}
				select {
				case <-ctx.Done():
					return engine.Reply{}, ctx.Err()
				case <-next:
				}
				return enginetest.Answer("summary")(ctx, req)
			}
			req.Watch(written("", "Ready"))
			select {
			case <-ctx.Done():
				return engine.Reply{}, ctx.Err()
			case <-next:
			}
			return enginetest.Answer("Ready")(ctx, req)
		})

		stop := running(t, p)
		say(t, ch, message("10", "fourth"))
		for range 3 {
			synctest.Wait()
			next <- struct{}{}
		}
		synctest.Wait()
		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}

		if calls := ch.Calls(); !slices.Contains(calls, "draft 4242 19 compacting: First pass summary") ||
			!slices.Contains(calls, "draft 4242 19 compacting: Second pass summary") ||
			calls[len(calls)-1] != "send 4242: Ready" {
			t.Errorf("two-pass compaction calls = %q; want both compaction passes on draft 19 and final send", calls)
		}
	})
}

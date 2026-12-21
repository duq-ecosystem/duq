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

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := ch.Calls(), []string{empty, "draft 4242 4:  | Plan", "draft 4242 4: Hello | Plan", "draft 4242 4: Hi | Plan", "draft 4242 4:  | Plan", "send 4242: Hi"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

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

func TestPipelineADraftTheLimitsHoldEndsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ch.Fail(channel.ErrDraftLater)
		write := make(chan struct{})
		stop := drafting(t, ch, func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			<-write
			req.Watch(written("", "Hi"))
			<-write
			return enginetest.Answer("Hi")(ctx, req)
		})

		ch.Fail(nil)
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

func TestPipelineARefusedDraftFailsTheTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("example")
		ch.Fail(errors.New("refused"))
		stop := drafting(t, ch, func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
			<-ctx.Done()
			ch.Fail(nil)
			return engine.Reply{}, errors.New("signal: killed")
		})

		if err := stop(); err != nil {
			t.Errorf("Run() = %v; want nil", err)
		}
		if got, want := ch.Calls(), []string{empty, "send 4242: Turn failed: the live answer could not be shown: refused"}; !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
	})
}

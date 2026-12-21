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

func TestTheDraftOfAMessage(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		message dialog.Message
		want    channel.Draft
	}{
		{"no words yet is thinking", written("", ""), channel.Draft{}},
		{"reasoning without text is thinking", written("Plan", ""), channel.Draft{Thinking: "Plan"}},
		{"the thinking stays beside the text", written("Plan", "Hello"), channel.Draft{Text: "Hello", Thinking: "Plan"}},
		{"the thinking stays beside a leading marker line removed", written("Plan", "NO_REPLY\nHi"), channel.Draft{Text: "Hi", Thinking: "Plan"}},
		{"a beginning of the marker is held back", written("Plan", "NO_"), channel.Draft{Thinking: "Plan"}},
		{"the marker in any letter case with white space is held back", written("", " no_reply "), channel.Draft{}},
		{"a leading marker line is removed", written("", "NO_REPLY\nHi"), channel.Draft{Text: "Hi"}},
		{"a leading marker line alone is held back", written("", "NO_REPLY\n"), channel.Draft{}},
		{"text that only begins like the marker is shown", written("", "No, thanks"), channel.Draft{Text: "No, thanks"}},
		{"white space alone is held back", written("", " \n"), channel.Draft{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := draftOf(c.message); got != c.want {
				t.Fatalf("draftOf(%v) = %+v, want %+v", c.message, got, c.want)
			}
		})
	}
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

		if got := ch.Calls(); !slices.Equal(got, []string{empty}) {
			t.Errorf("while the model writes the channel was called %q, want %q", got, empty)
		}
		close(release)
		if err := stop(); err != nil {
			t.Fatal(err)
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
			t.Errorf("the channel was called %q, want %q", got, want)
		}
		if err := stop(); err != nil {
			t.Fatal(err)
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
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{empty, "send 4242: ok"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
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
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{empty, "draft 4242 4: Hi | ", "send 4242: Hi"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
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
			t.Fatal(err)
		}
		if got, want := ch.Calls(), []string{empty, "send 4242: Turn failed: the live answer could not be shown: refused"}; !slices.Equal(got, want) {
			t.Errorf("the channel was called %q, want %q", got, want)
		}
	})
}

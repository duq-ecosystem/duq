package process_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// runtime is a runtime of the tests, started for a key.
type runtime struct {
	key  string
	proc *process.Process
}

func (r *runtime) Process() *process.Process { return r.proc }

// runningFor returns the runtime the frame keeps for the key.
func runningFor(k *process.Kept[*runtime], key string) (*runtime, error) {
	return k.Running(func(r *runtime) bool { return r.key == key }, func() (*runtime, error) {
		proc, _ := processtest.Awaiting(slog.New(slog.DiscardHandler), io.Discard)
		return &runtime{key: key, proc: proc}, nil
	})
}

// kept returns the frame of cfg whose bridge listens in the test's process.
func kept(cfg adapter.Config) *process.Kept[*runtime] {
	return process.NewKept[*runtime](cfg, (&processtest.Bridge{}).Listen)
}

func TestTheRuntimeIsKeptForItsKeyAndStartedAgainForAnother(t *testing.T) {
	t.Parallel()
	k := kept(adapter.Config{Timeout: time.Minute, Log: slog.New(slog.DiscardHandler)})
	first, firstErr := runningFor(k, "a")
	again, againErr := runningFor(k, "a")
	other, otherErr := runningFor(k, "b")
	if err := errors.Join(firstErr, againErr, otherErr); err != nil || again != first || other == first || first.proc.Running() {
		t.Fatalf("Running(a), Running(a), Running(b) = %p, %p, %p, %v; want the first kept for its key and stopped for another", first, again, other, err)
	}
	if err := k.Close(); err != nil || other.proc.Running() {
		t.Errorf("Close() = %v and the runtime running %v; want nil and stopped", err, other.proc.Running())
	}
}

func TestARuntimeThatExitedIsStartedAgain(t *testing.T) {
	t.Parallel()
	k := kept(adapter.Config{Log: slog.New(slog.DiscardHandler)})
	first, err := runningFor(k, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.proc.Kill(); err != nil || !errors.Is(first.proc.Err(), processtest.ErrKilled) {
		t.Fatalf("Kill() = %v and the wait %v; want nil and %v", err, first.proc.Err(), processtest.ErrKilled)
	}
	again, err := runningFor(k, "a")
	if err != nil || again == first {
		t.Errorf("Running(a) after the exit = %p, %v; want a runtime other than %p", again, err, first)
	}
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
}

// Engine ends a call at the time limit.
func TestAStepThatOutlastsItsTimeLimitStopsTheRuntimeAndTheNextStepIsAnswered(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		k := kept(adapter.Config{Timeout: time.Second, Log: slog.New(slog.DiscardHandler)})
		var silent *runtime
		_, err := k.Run(t.Context(), engine.Request{}, func(ctx context.Context, _ mcpbridge.Offer, _ *step.Written) (process.Answer, error) {
			var startErr error
			silent, startErr = runningFor(k, "a")
			<-ctx.Done()
			return process.Answer{}, errors.Join(startErr, ctx.Err())
		})
		if !errors.Is(err, engine.ErrTimeout) || silent == nil || silent.proc.Running() {
			t.Fatalf("Run of a step that never answers = %v with the runtime %p; want %v and the runtime stopped", err, silent, engine.ErrTimeout)
		}
		var next *runtime
		reply, err := k.Run(t.Context(), engine.Request{}, func(_ context.Context, _ mcpbridge.Offer, written *step.Written) (process.Answer, error) {
			var startErr error
			next, startErr = runningFor(k, "a")
			written.Text("Hello.")
			return process.Answer{Usage: dialog.Usage{InputTokens: 3, OutputTokens: 1}}, startErr
		})
		if err != nil || reply.Message.Text() != "Hello." || next == silent {
			t.Errorf("Run of the next step = %+v, %v on the runtime %p; want Hello. from a runtime other than %p", reply, err, next, silent)
		}
		if err := k.Close(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAStepIsTheReplyOfItsAnswerOrItsError(t *testing.T) {
	t.Parallel()
	answer := process.Answer{Usage: dialog.Usage{InputTokens: 3, OutputTokens: 1}, Session: "s"}
	failed := errors.New("the runtime failed")
	for _, c := range []struct {
		name     string
		provider tools.Provider
		err      error
		want     engine.Reply
		ran      bool
		failed   bool
	}{
		{name: "answer", provider: toolstest.New(), ran: true, want: engine.Reply{
			Message: engine.Message(true, "thinking", "Hello."), Usage: answer.Usage, Session: "s",
		}},
		{name: "failed_step", provider: toolstest.New(), err: failed, ran: true, failed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := kept(adapter.Config{Timeout: time.Minute, Log: slog.New(slog.DiscardHandler)})
			ran := false
			reply, err := k.Run(t.Context(), engine.Request{Tools: c.provider}, func(_ context.Context, offer mcpbridge.Offer, written *step.Written) (process.Answer, error) {
				ran = true
				written.Reasoning("thinking")
				written.Text("Hello.")
				if !reflect.DeepEqual(offer, mcpbridge.Offer{}) {
					t.Errorf("Run offered the step %+v; want mcpbridge.Offer{}", offer)
				}
				return answer, c.err
			})
			if ran != c.ran || !reflect.DeepEqual(reply, c.want) || (err != nil) != c.failed || !errors.Is(err, c.err) && c.err != nil {
				t.Errorf("Run ran the step %v and returned %+v, %v; want %v, %+v and a failure %v", ran, reply, err, c.ran, c.want, c.failed)
			}
		})
	}
}

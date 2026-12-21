package process_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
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
	return process.NewKept[*runtime](cfg, mcpbridge.New(cfg.Log, (&processtest.Bridge{}).Listen))
}

func TestTheRuntimeIsKeptForItsKeyAndStartedAgainForAnother(t *testing.T) {
	t.Parallel()
	k := kept(adapter.Config{Timeout: time.Minute, Log: slog.New(slog.DiscardHandler)})
	first, firstErr := runningFor(k, "a")
	again, againErr := runningFor(k, "a")
	other, otherErr := runningFor(k, "b")
	if err := errors.Join(firstErr, againErr, otherErr); err != nil || again != first || other == first || first.proc.Running() {
		t.Fatalf("the runtimes are %p, %p, %p, %v; want the first kept for its key and stopped for another", first, again, other, err)
	}
	if err := k.Close(); err != nil || other.proc.Running() {
		t.Fatalf("Close returned %v and left the runtime running %v", err, other.proc.Running())
	}
	ran := false
	_, err := k.Run(t.Context(), toolstest.New(), func(context.Context, mcpbridge.Offer) (process.Answer, error) {
		ran = true
		return process.Answer{}, nil
	})
	if !errors.Is(err, engine.ErrClosed) || ran {
		t.Fatalf("a step after Close got %v and ran %v, want %v before the step", err, ran, engine.ErrClosed)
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
		t.Fatalf("Kill returned %v and the wait %v, want nil and %v", err, first.proc.Err(), processtest.ErrKilled)
	}
	again, err := runningFor(k, "a")
	if err != nil || again == first {
		t.Fatalf("the runtime after an exit is %p, %v; want another than %p", again, err, first)
	}
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAStepIsTheReplyOfItsAnswerOrItsError(t *testing.T) {
	t.Parallel()
	answer := process.Answer{Reasoning: "thinking", Text: "Hello.", Usage: dialog.Usage{InputTokens: 3, OutputTokens: 1}, Session: "s"}
	failed := errors.New("the runtime failed")
	unoffered := toolstest.New()
	unoffered.Add(tools.Tool{Name: "bad", InputSchema: json.RawMessage(`{"type":"string"}`)}, nil)
	for _, c := range []struct {
		name     string
		provider tools.Provider
		err      error
		want     engine.Reply
		ran      bool
		failed   bool
	}{
		{name: "an answer", provider: toolstest.New(), ran: true, want: engine.Reply{
			Message: engine.Message(true, "thinking", "Hello."), Usage: answer.Usage, Session: "s",
		}},
		{name: "a failed step", provider: toolstest.New(), err: failed, ran: true, failed: true},
		{name: "tools that cannot be offered", provider: unoffered, failed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := kept(adapter.Config{Timeout: time.Minute, Log: slog.New(slog.DiscardHandler)})
			ran := false
			reply, err := k.Run(t.Context(), c.provider, func(_ context.Context, offer mcpbridge.Offer) (process.Answer, error) {
				ran = true
				if !reflect.DeepEqual(offer, mcpbridge.Offer{}) {
					t.Errorf("the step was offered %+v, want nothing", offer)
				}
				return answer, c.err
			})
			if ran != c.ran || !reflect.DeepEqual(reply, c.want) || (err != nil) != c.failed || !errors.Is(err, c.err) && c.err != nil {
				t.Fatalf("Run ran the step %v and returned %+v, %v; want %v, %+v and a failure %v", ran, reply, err, c.ran, c.want, c.failed)
			}
		})
	}
}

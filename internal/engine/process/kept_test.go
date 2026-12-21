package process_test

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/process/processtest"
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
		proc, _ := processtest.Awaiting(slog.New(slog.DiscardHandler))
		return &runtime{key: key, proc: proc}, nil
	})
}

func TestTheRuntimeIsKeptForItsKeyAndStartedAgainForAnother(t *testing.T) {
	t.Parallel()
	k := process.NewKept[*runtime](adapter.Config{Log: slog.New(slog.DiscardHandler)})
	first, firstErr := runningFor(k, "a")
	again, againErr := runningFor(k, "a")
	other, otherErr := runningFor(k, "b")
	if err := errors.Join(firstErr, againErr, otherErr); err != nil || again != first || other == first || first.proc.Running() {
		t.Fatalf("the runtimes are %p, %p, %p, %v; want the first kept for its key and stopped for another", first, again, other, err)
	}
	if err := k.Close(); err != nil || other.proc.Running() {
		t.Fatalf("Close returned %v and left the runtime running %v", err, other.proc.Running())
	}
	if _, err := runningFor(k, "b"); !errors.Is(err, engine.ErrClosed) {
		t.Fatalf("a step after Close got %v, want %v", err, engine.ErrClosed)
	}
}

func TestARuntimeThatExitedIsStartedAgain(t *testing.T) {
	t.Parallel()
	k := process.NewKept[*runtime](adapter.Config{Log: slog.New(slog.DiscardHandler)})
	first, err := runningFor(k, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.proc.Kill(); err != nil || !errors.Is(first.proc.Err(), processtest.ErrKilled) {
		t.Fatal(err)
	}
	again, err := runningFor(k, "a")
	if err != nil || again == first {
		t.Fatalf("the runtime after an exit is %p, %v; want another than %p", again, err, first)
	}
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
}

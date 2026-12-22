package step_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/step"
)

// Pipeline: The text so far is dropped at a tool call.
func TestTheTextSoFarIsDroppedAtAToolCall(t *testing.T) {
	t.Parallel()
	var watched []dialog.Message
	written := step.NewWritten(func(m dialog.Message) { watched = append(watched, m) })
	written.Reasoning("Think")
	written.Text("Let me look.")
	written.ToolCalled()
	written.Text("Done.")
	want := dialog.Message{Role: dialog.Assistant, Parts: []dialog.Part{
		{Type: dialog.Reasoning, Content: "Think"}, {Type: dialog.Text, Content: "Done."},
	}}
	if len(watched) == 0 || !reflect.DeepEqual(watched[len(watched)-1], want) || !reflect.DeepEqual(written.Message(), want) {
		t.Errorf("the watcher got %+v and Message() = %+v; want both to end with %+v", watched, written.Message(), want)
	}
}

// endless is a step that does not end before its context does.
func endless(ctx context.Context) (struct{}, error) {
	<-ctx.Done()
	return struct{}{}, ctx.Err()
}

// Pipeline: A step that outlasts its time limit is the timeout.
func TestPipelineAStepPastItsTimeoutStopsWhatItLeftRunning(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stopped := false
		_, err := step.Timed(t.Context(), time.Minute, endless, func() error {
			stopped = true
			return nil
		})
		if !errors.Is(err, engine.ErrTimeout) || !stopped {
			t.Errorf("Timed(endless) = %v, stopped %v; want %v and stopped", err, stopped, engine.ErrTimeout)
		}
	})
}

func TestPipelineAStepWhoseCallerIsGoneEndsWithTheCallersError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		caller, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		stopped := false
		_, err := step.Timed(caller, time.Minute, endless, func() error {
			stopped = true
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, engine.ErrTimeout) || !stopped {
			t.Errorf("Timed(endless) past the caller's deadline = %v, stopped %v; want %v, not %v, and stopped", err, stopped, context.DeadlineExceeded, engine.ErrTimeout)
		}
	})
}

// Pipeline: A step that fails after its context ended returns the context's error.
func TestAStopThatFailsIsPartOfTheErrorOfTheEndThatCameFirst(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		caller time.Duration
		want   error
	}{
		{name: "the_callers_context_ends_first", caller: time.Second, want: context.DeadlineExceeded},
		{name: "the_time_limit_ends_first", caller: time.Hour, want: engine.ErrTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				caller, cancel := context.WithTimeout(t.Context(), tc.caller)
				defer cancel()
				failed := errors.New("kill failed")
				_, err := step.Timed(caller, time.Minute, endless, func() error { return failed })
				if !errors.Is(err, tc.want) || !errors.Is(err, failed) {
					t.Errorf("Timed(endless) with a failing stop = %v; want %v and %v", err, tc.want, failed)
				}
			})
		})
	}
}

package step_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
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

// Pipeline: An answer that a message continues is kept.
func TestAnAnswerThatAMessageContinuesIsKept(t *testing.T) {
	t.Parallel()
	var watched []string
	written := step.NewWritten(func(m dialog.Message) { watched = append(watched, m.Text()) })
	written.Text("A\n")
	written.Answered()
	written.Answered()
	written.Text("Let me look.")
	written.ToolCalled()
	written.Text("\n\nB")
	want := []string{"A\n", "A\n\nLet me look.", "A", "A\n\nB"}
	if !slices.Equal(watched, want) || written.Message().Text() != "A\n\nB" {
		t.Errorf("the watcher got %q and Message() has the text %q; want %q and the last of them", watched, written.Message().Text(), want)
	}
}

// endless is a step that does not end before its context does.
func endless(ctx context.Context) (struct{}, error) {
	<-ctx.Done()
	return struct{}{}, ctx.Err()
}

// Pipeline: A step that fails within its time stops what it left running.
func TestPipelineAStepThatFailsWithinItsTimeStopsWhatItLeftRunning(t *testing.T) {
	t.Parallel()
	failed, unstopped := errors.New("the runtime wrote no JSON"), errors.New("kill failed")
	stopped := false
	_, err := step.Timed(t.Context(), time.Minute, func(context.Context) (struct{}, error) { return struct{}{}, failed }, func() error {
		stopped = true
		return unstopped
	})
	if !errors.Is(err, failed) || !errors.Is(err, unstopped) || errors.Is(err, engine.ErrTimeout) || !stopped {
		t.Errorf("Timed(a failing step) = %v, stopped %v; want %v with %v, and stopped", err, stopped, failed, unstopped)
	}
}

// Pipeline: A step that fails after its context ended returns the context's error.
// The stop, which fails, is seen to have run by its error, a part of the error of the end that came first.
// Pipeline: A step past its timeout stops what it left running.
// Pipeline: The cases of a step's two ends and of a pasted token are rows.
// Pipeline: A step that fails after its context ended returns the context's error. The stop, which fails, is seen to
// have run by its error, a part of the error of the end that came first.
func TestAStepEndsWithTheErrorOfTheEndThatCameFirstAndStopsWhatItLeftRunning(t *testing.T) {
	t.Parallel()
	lateAnswer := func(ctx context.Context) (struct{}, error) {
		<-ctx.Done()
		return struct{}{}, nil
	}
	for _, tc := range []struct {
		name      string
		caller    time.Duration
		fn        func(context.Context) (struct{}, error)
		want, not error
	}{
		{
			name:   "Pipeline_A_step_whose_caller_is_gone_ends_with_the_callers_error",
			caller: time.Second, fn: endless, want: context.DeadlineExceeded, not: engine.ErrTimeout,
		},
		{
			name:   "Pipeline_A_step_that_outlasts_its_time_limit_is_the_timeout",
			caller: time.Hour, fn: endless, want: engine.ErrTimeout, not: context.DeadlineExceeded,
		},
		{
			name:   "Pipeline_A_step_that_answers_after_its_context_ended_still_stops_and_fails",
			caller: time.Second, fn: lateAnswer, want: context.DeadlineExceeded, not: engine.ErrTimeout,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				caller, cancel := context.WithTimeout(t.Context(), tc.caller)
				defer cancel()
				failed := errors.New("kill failed")
				_, err := step.Timed(caller, time.Minute, tc.fn, func() error { return failed })
				if !errors.Is(err, tc.want) || errors.Is(err, tc.not) || !errors.Is(err, failed) {
					t.Errorf("Timed with a failing stop = %v; want %v and %v, not %v", err, tc.want, failed, tc.not)
				}
			})
		})
	}
}

func TestTimedPreservesOnlyUsageOnTimeoutOrError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		wantUsage := dialog.Usage{InputTokens: 120, OutputTokens: 30, CacheReadInputTokens: 80, CacheCreationInputTokens: 10, ReasoningOutputTokens: 5}
		got, err := step.Timed(t.Context(), time.Second, func(ctx context.Context) (engine.Reply, error) {
			<-ctx.Done()
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "should be dropped"),
				Usage:   wantUsage,
				Session: "s1",
				Joined:  2,
			}, nil
		}, nil)
		if !errors.Is(err, engine.ErrTimeout) || !reflect.DeepEqual(got, engine.Reply{Usage: wantUsage}) {
			t.Errorf("Timed() = %+v, %v; want only Usage %+v and ErrTimeout", got, err, wantUsage)
		}
	})
}

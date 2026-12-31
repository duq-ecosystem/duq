package agent

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/journal"
)

type testTurnTraceKey struct{}
type testCompactTraceKey struct{}

type recordedTurn struct {
	turn    int64
	kind    string
	channel string
	outcome string
	err     error
}

func TestStartTurnAndTagCompactionHooks(t *testing.T) {
	t.Parallel()

	t.Run("normal_and_in_turn_compaction", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			ch, p := example(t)
			var mu sync.Mutex
			var started []recordedTurn
			var tagged []int64
			var mainSawTurn int64
			var compactSawTurn int64

			p.StartTurn = func(ctx context.Context, turn int64, kind, chName string) (context.Context, func(string, error)) {
				mu.Lock()
				idx := len(started)
				started = append(started, recordedTurn{turn: turn, kind: kind, channel: chName})
				mu.Unlock()
				return context.WithValue(ctx, testTurnTraceKey{}, turn), func(outcome string, err error) {
					mu.Lock()
					started[idx].outcome = outcome
					started[idx].err = err
					mu.Unlock()
				}
			}
			p.TagCompaction = func(ctx context.Context, turn int64) context.Context {
				mu.Lock()
				tagged = append(tagged, turn)
				mu.Unlock()
				return context.WithValue(ctx, testCompactTraceKey{}, turn)
			}
			p.Fits = holds(2)
			p.Engine = enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
				if v, ok := ctx.Value(testTurnTraceKey{}).(int64); ok {
					mainSawTurn = v
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
			})
			p.CompactEngine = enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
				if v, ok := ctx.Value(testCompactTraceKey{}).(int64); ok {
					compactSawTurn = v
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "summary")}, nil
			})

			talk(t, ch, p, "first", "second")

			mu.Lock()
			defer mu.Unlock()
			if len(started) < 2 {
				t.Fatalf("StartTurn calls = %+v; want at least 2", started)
			}
			for _, rec := range started {
				if rec.turn <= 0 || rec.kind == "" || rec.channel != "example" || rec.outcome != "ok" || rec.err != nil {
					t.Errorf("unexpected StartTurn record %+v", rec)
				}
			}
			if mainSawTurn == 0 {
				t.Error("main Engine.Step did not receive context derived from StartTurn")
			}
			if len(tagged) != 1 || compactSawTurn != tagged[0] {
				t.Fatalf("in-turn compaction tagged=%v compactSawTurn=%d; want single matching tag", tagged, compactSawTurn)
			}
		})
	})

	t.Run("failure_and_unreachable_outcomes", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			ch, p := example(t)
			boom := errors.New("boom")
			var mu sync.Mutex
			var outcomes []string
			var errs []error
			p.StartTurn = func(ctx context.Context, _ int64, _, _ string) (context.Context, func(string, error)) {
				return ctx, func(outcome string, err error) {
					mu.Lock()
					outcomes = append(outcomes, outcome)
					errs = append(errs, err)
					mu.Unlock()
				}
			}
			p.Engine = enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
				return engine.Reply{}, boom
			})

			talk(t, ch, p, "hello")

			mu.Lock()
			defer mu.Unlock()
			if !slices.Contains(outcomes, "failed") {
				t.Fatalf("outcomes = %v; want failed", outcomes)
			}
			if !slices.ContainsFunc(errs, func(err error) bool { return errors.Is(err, boom) }) {
				t.Fatalf("errs = %v; want error wrapping boom", errs)
			}
		})
	})

	t.Run("idle_compaction_tags_context", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			ch, p := example(t)
			var mu sync.Mutex
			var tagged []int64
			var sawCompact int64
			p.KeepTurns = 0
			p.CompactWatermark = func(engine.Request) bool { return false }
			p.TagCompaction = func(ctx context.Context, turn int64) context.Context {
				mu.Lock()
				tagged = append(tagged, turn)
				mu.Unlock()
				return context.WithValue(ctx, testCompactTraceKey{}, turn)
			}
			p.CompactEngine = enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
				if v, ok := ctx.Value(testCompactTraceKey{}).(int64); ok {
					mu.Lock()
					sawCompact = v
					mu.Unlock()
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "idle summary")}, nil
			})
			p.Engine = replying(func(string) (string, dialog.Usage, error) {
				return "done", dialog.Usage{}, nil
			})

			talk(t, ch, p, "one", "two")

			mu.Lock()
			defer mu.Unlock()
			if len(tagged) == 0 || sawCompact == 0 || !slices.Contains(tagged, sawCompact) {
				t.Fatalf("idle compaction tagged=%v sawCompact=%d; want non-empty matching tag", tagged, sawCompact)
			}
		})
	})
}

func TestFinishStepUnreachableOutcome(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		var mu sync.Mutex
		var attempts int
		var sawUnreachable bool
		p.StartTurn = func(ctx context.Context, _ int64, _, _ string) (context.Context, func(string, error)) {
			return ctx, func(outcome string, err error) {
				if outcome == "unreachable" && errors.Is(err, engine.ErrUnreachable) {
					mu.Lock()
					sawUnreachable = true
					mu.Unlock()
				}
			}
		}
		p.Engine = enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
			mu.Lock()
			attempts++
			n := attempts
			mu.Unlock()
			if n == 1 {
				return engine.Reply{}, engine.ErrUnreachable
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "recovered")}, nil
		})

		talk(t, ch, p, "ping")

		mu.Lock()
		defer mu.Unlock()
		if !sawUnreachable {
			t.Fatal("expected StartTurn finish callback with outcome=unreachable and ErrUnreachable")
		}
	})
}

type failOnStartJournal struct {
	journal.Journal
	err error
}

func (f failOnStartJournal) Append(ctx context.Context, events ...journal.Event) error {
	for _, ev := range events {
		if ev.Type == "turn.started" {
			return f.err
		}
	}
	return f.Journal.Append(ctx, events...)
}

func TestStartTurnErrorAndSkippedOutcomes(t *testing.T) {
	t.Parallel()

	t.Run("error_outcome_on_journal_start_failure", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			ch, p := example(t)
			startErr := errors.New("start append failed")
			p.Journal = failOnStartJournal{Journal: p.Journal, err: startErr}
			var gotOutcome string
			var gotErr error
			p.StartTurn = func(ctx context.Context, _ int64, _, _ string) (context.Context, func(string, error)) {
				return ctx, func(outcome string, err error) {
					gotOutcome = outcome
					gotErr = err
				}
			}
			a, err := New(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- a.Run(t.Context()) }()
			synctest.Wait()
			ch.Deliver(channel.Inbound{ID: "m1", Sender: owner, Address: owner, Text: "boom"})
			synctest.Wait()
			if err := <-done; !errors.Is(err, startErr) {
				t.Fatalf("Run() = %v, want %v", err, startErr)
			}
			if gotOutcome != "error" || !errors.Is(gotErr, startErr) {
				t.Fatalf("finish = (%q, %v), want (\"error\", %v)", gotOutcome, gotErr, startErr)
			}
		})
	})

	t.Run("skipped_outcome_on_unknown_approval_press", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			ch, p := example(t)
			var mu sync.Mutex
			var outcomes []string
			p.StartTurn = func(ctx context.Context, _ int64, _, _ string) (context.Context, func(string, error)) {
				return ctx, func(outcome string, _ error) {
					mu.Lock()
					outcomes = append(outcomes, outcome)
					mu.Unlock()
				}
			}
			p.Engine = replying(func(string) (string, dialog.Usage, error) {
				return "ok", dialog.Usage{}, nil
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
			ch.Deliver(press("p1", "unknown-approval", true))
			synctest.Wait()
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Contains(outcomes, "skipped") {
				t.Fatalf("outcomes = %v, want skipped", outcomes)
			}
		})
	})
}

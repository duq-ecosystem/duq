package runner_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/triggers"
	"github.com/duq-ecosystem/duq/internal/triggers/runner"
	"github.com/duq-ecosystem/duq/internal/triggers/triggerstest"
)

type firedCall struct {
	origin  string
	trigger triggers.Trigger
	payload string
}

type recorder struct {
	mu        sync.Mutex
	fired     []firedCall
	fallbacks []string
}

func (rec *recorder) fire(_ context.Context, origin string, trig triggers.Trigger, payload string) error {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.fired = append(rec.fired, firedCall{origin: origin, trigger: trig, payload: payload})
	return nil
}

func (rec *recorder) fallback(_ context.Context, connector, uri, content string) error {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.fallbacks = append(rec.fallbacks, connector+"|"+uri+"|"+content)
	return nil
}

func (rec *recorder) snapshot() ([]firedCall, []string) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	f := make([]firedCall, len(rec.fired))
	copy(f, rec.fired)
	fb := make([]string, len(rec.fallbacks))
	copy(fb, rec.fallbacks)
	return f, fb
}

// advanceClock advances virtual time inside a synctest bubble using context.WithDeadline without forbidden timers.
func advanceClock(ctx context.Context, d time.Duration) {
	waitCtx, cancel := context.WithDeadline(ctx, time.Now().Add(d))
	<-waitCtx.Done()
	cancel()
}

func startRunner(t *testing.T, r *runner.Runner) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	synctest.Wait()
	return cancel, done
}

func TestPipelineAnIdleTriggerRunnerWakesZeroTimesWithoutPolling(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		rec := &recorder{}
		r := runner.New(runner.Config{Store: store, Fire: rec.fire, FallbackSignal: rec.fallback})
		cancel, done := startRunner(t, r)

		before := store.ListCalls()
		advanceClock(t.Context(), 24*time.Hour)
		synctest.Wait()
		after := store.ListCalls()

		if after != before {
			t.Fatalf("idle runner polled store: ListCalls changed from %d to %d over 24h", before, after)
		}
		fired, _ := rec.snapshot()
		if len(fired) != 0 {
			t.Fatalf("idle runner fired %+v", fired)
		}

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run: %v", err)
		}
	})
}

func TestPipelineAOneShotTriggerFiresAtItsDeadlineAndDisablesItself(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		rec := &recorder{}
		r := runner.New(runner.Config{Store: store, Fire: rec.fire})
		provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return r.Tools() })

		cancel, done := startRunner(t, r)
		due := time.Now().UTC().Add(10 * time.Second).Truncate(time.Second)
		res, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name":   "tea",
			"prompt": "Tea is steeped",
			"at":     due.Format(time.RFC3339),
		}))
		if err != nil || res.IsError {
			t.Fatalf("trigger_create = (%+v, %v)", res, err)
		}
		var created triggers.Trigger
		if err := json.Unmarshal([]byte(res.Content), &created); err != nil {
			t.Fatal(err)
		}

		advanceClock(t.Context(), 5*time.Second)
		synctest.Wait()
		if fired, _ := rec.snapshot(); len(fired) != 0 {
			t.Fatalf("fired early at +5s: %+v", fired)
		}

		advanceClock(t.Context(), 6*time.Second)
		synctest.Wait()
		fired, _ := rec.snapshot()
		wantOrigin := fmt.Sprintf("trigger:%s:%d", created.ID, due.Unix())
		if len(fired) != 1 || fired[0].origin != wantOrigin || fired[0].trigger.Prompt != "Tea is steeped" || fired[0].payload != "" {
			t.Fatalf("fired = %+v, want 1 fire with origin %q", fired, wantOrigin)
		}

		// Advancing 1 hour more does not fire again, and store shows enabled=false.
		advanceClock(t.Context(), time.Hour)
		synctest.Wait()
		if firedAgain, _ := rec.snapshot(); len(firedAgain) != 1 {
			t.Fatalf("one-shot fired more than once: %+v", firedAgain)
		}
		list, err := store.List(t.Context())
		if err != nil || len(list) != 1 || list[0].Enabled || list[0].NextRunAt != nil {
			t.Fatalf("stored trigger after fire = %+v, %v; want disabled", list, err)
		}

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run: %v", err)
		}
	})
}

func TestRecurringEveryAndDowntimeMisfireCoalescingInRunner(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		rec := &recorder{}
		// Pre-populate an every=10m trigger whose next_run_at was 25 minutes ago (downtime misfire).
		pastDue := time.Now().UTC().Add(-25 * time.Minute)
		_, err := store.Create(t.Context(), triggers.Trigger{
			Name: "heartbeat", Prompt: "check health", Kind: triggers.KindEvery,
			Schedule: "10m", Enabled: true, NextRunAt: &pastDue,
		})
		if err != nil {
			t.Fatal(err)
		}

		r := runner.New(runner.Config{Store: store, Fire: rec.fire})
		cancel, done := startRunner(t, r)

		// Immediately upon startup, the 3 missed ticks (-25m, -15m, -5m) coalesce into ONE fire,
		// and next_run_at advances to +5m preserving cadence.
		fired, _ := rec.snapshot()
		if len(fired) != 1 {
			t.Fatalf("startup misfire coalescing fired %d times, want 1 (%+v)", len(fired), fired)
		}

		// Advancing 5 minutes fires the next cadence tick (+5m).
		advanceClock(t.Context(), 5*time.Minute)
		synctest.Wait()
		fired, _ = rec.snapshot()
		if len(fired) != 2 {
			t.Fatalf("after +5m fired %d times, want 2 (%+v)", len(fired), fired)
		}

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run: %v", err)
		}
	})
}

func TestPipelineAnImmediateEventTriggerFiresOnMatchingSignalAndUnmatchedSignalsFallBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		rec := &recorder{}
		r := runner.New(runner.Config{Store: store, Fire: rec.fire, FallbackSignal: rec.fallback})
		provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return r.Tools() })

		res, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name":      "gh-panic",
			"prompt":    "Investigate crash",
			"connector": "github",
			"uri":       "repo://duq/*",
			"match":     "panic",
		}))
		if err != nil || res.IsError {
			t.Fatalf("trigger_create = (%+v, %v)", res, err)
		}

		// Unmatched signal falls back to FallbackSignal.
		r.OnSignal(t.Context(), "duq-hub", "board://duq/feed", "card updated")
		// Matched signal fires the trigger immediately without calling FallbackSignal.
		r.OnSignal(t.Context(), "github", "repo://duq/issues/42", "goroutine PANIC in worker")

		fired, fb := rec.snapshot()
		if len(fb) != 1 || fb[0] != "duq-hub|board://duq/feed|card updated" {
			t.Fatalf("fallbacks = %+v, want 1 duq-hub fallback", fb)
		}
		if len(fired) != 1 || fired[0].trigger.Name != "gh-panic" || !strings.Contains(fired[0].payload, "connector=github uri=repo://duq/issues/42\ngoroutine PANIC in worker") {
			t.Fatalf("fired = %+v, want 1 immediate gh-panic fire", fired)
		}
	})
}

func TestPipelineAOneShotEventTriggerFiresOnceAndDisablesItself(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		rec := &recorder{}
		r := runner.New(runner.Config{Store: store, Fire: rec.fire, FallbackSignal: rec.fallback})
		provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return r.Tools() })

		res, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name":      "deploy-done",
			"prompt":    "Verify deployment",
			"connector": "ci",
			"once":      true,
		}))
		if err != nil || res.IsError {
			t.Fatalf("trigger_create = (%+v, %v)", res, err)
		}

		r.OnSignal(t.Context(), "ci", "run://1", "green")
		r.OnSignal(t.Context(), "ci", "run://2", "green again")

		fired, fb := rec.snapshot()
		if len(fired) != 1 {
			t.Fatalf("once event trigger fired %d times, want 1 (%+v)", len(fired), fired)
		}
		// Second signal no longer matched any enabled trigger, so it fell back cleanly.
		if len(fb) != 1 || !strings.HasPrefix(fb[0], "ci|run://2|") {
			t.Fatalf("second signal after once-disable fallbacks = %+v, want run://2 fallback", fb)
		}
	})
}

func TestPipelineAnEventTriggerWithACoalescingWindowMergesABurstIntoOneTurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		rec := &recorder{}
		r := runner.New(runner.Config{Store: store, Fire: rec.fire, FallbackSignal: rec.fallback})
		provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return r.Tools() })

		cancel, done := startRunner(t, r)
		res, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name":           "feed-digest",
			"prompt":         "Summarize feed burst",
			"connector":      "duq-hub",
			"uri":            "board://*",
			"window_seconds": 30,
		}))
		if err != nil || res.IsError {
			t.Fatalf("trigger_create = (%+v, %v)", res, err)
		}

		// Emit 50 signals (45 unique + 5 duplicates) inside the 30s window.
		for i := range 45 {
			r.OnSignal(t.Context(), "duq-hub", "board://duq/feed", fmt.Sprintf("event-%02d", i))
		}
		for i := range 5 {
			r.OnSignal(t.Context(), "duq-hub", "board://duq/feed", fmt.Sprintf("event-%02d", i))
		}

		advanceClock(t.Context(), 15*time.Second)
		synctest.Wait()
		if fired, _ := rec.snapshot(); len(fired) != 0 {
			t.Fatalf("window fired before 30s deadline: %+v", fired)
		}

		advanceClock(t.Context(), 16*time.Second)
		synctest.Wait()
		fired, fb := rec.snapshot()
		if len(fb) != 0 {
			t.Fatalf("unexpected fallbacks: %+v", fb)
		}
		if len(fired) != 1 {
			t.Fatalf("window fired %d times, want 1 (%+v)", len(fired), fired)
		}
		// 45 unique events -> 32 stored + (+13 more coalesced events).
		if !strings.Contains(fired[0].payload, "event-00") || !strings.Contains(fired[0].payload, "event-31") ||
			strings.Contains(fired[0].payload, "event-32") || !strings.Contains(fired[0].payload, "(+13 more coalesced events)") {
			t.Fatalf("unexpected coalesced payload:\n%s", fired[0].payload)
		}

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run: %v", err)
		}
	})
}

func TestPipelineCoreTriggerToolsCreateListUpdateAndDeleteTriggersWithoutApproval(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		r := runner.New(runner.Config{Store: store})
		toolList, err := r.Tools()
		if err != nil || len(toolList) != 4 {
			t.Fatalf("Tools() = (%d, %v), want 4 tools", len(toolList), err)
		}
		for _, tl := range toolList {
			if tl.Consequences {
				t.Fatalf("tool %q has Consequences=true, want false", tl.Name)
			}
		}
		provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return toolList, nil })

		// Past `at` timestamp is rejected as a tool error result.
		past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
		pastRes, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "past", "prompt": "p", "at": past,
		}))
		if err != nil || !pastRes.IsError {
			t.Fatalf("past at create = (%+v, %v), want IsError=true", pastRes, err)
		}

		// Conflicting schedule fields are rejected.
		conflictRes, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "both", "prompt": "p", "every": "5m", "cron": "0 9 * * *", "timezone": "UTC",
		}))
		if err != nil || !conflictRes.IsError {
			t.Fatalf("conflicting create = (%+v, %v), want IsError=true", conflictRes, err)
		}

		// Create a valid cron trigger.
		createRes, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name":     "standup",
			"prompt":   "Post daily standup",
			"cron":     "0 10 * * 1-5",
			"timezone": "Europe/Moscow",
		}))
		if err != nil || createRes.IsError {
			t.Fatalf("cron create = (%+v, %v)", createRes, err)
		}
		var created triggers.Trigger
		if err := json.Unmarshal([]byte(createRes.Content), &created); err != nil {
			t.Fatal(err)
		}

		// List triggers.
		listRes, err := provider.Call(t.Context(), "trigger_list", json.RawMessage(`{}`))
		if err != nil || listRes.IsError || !strings.Contains(listRes.Content, created.ID) {
			t.Fatalf("trigger_list = (%+v, %v)", listRes, err)
		}

		// Update prompt, schedule, and disable.
		updRes, err := provider.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id":       created.ID,
			"name":     "standup-v2",
			"prompt":   "Post updated standup",
			"schedule": "30 10 * * 1-5",
			"enabled":  false,
		}))
		if err != nil || updRes.IsError {
			t.Fatalf("trigger_update = (%+v, %v)", updRes, err)
		}
		var updated triggers.Trigger
		if err := json.Unmarshal([]byte(updRes.Content), &updated); err != nil {
			t.Fatal(err)
		}
		if updated.Name != "standup-v2" || updated.Enabled || updated.NextRunAt != nil {
			t.Fatalf("updated = %+v, want disabled with nil NextRunAt", updated)
		}

		// Updating unknown ID returns tool error result.
		missingUpd, err := provider.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": "00000000-0000-7000-8000-000000009999", "enabled": true,
		}))
		if err != nil || !missingUpd.IsError {
			t.Fatalf("missing update = (%+v, %v), want IsError=true", missingUpd, err)
		}

		// Delete trigger, then verify second delete returns not-found tool error.
		delRes, err := provider.Call(t.Context(), "trigger_delete", mustJSON(t, map[string]any{"id": created.ID}))
		if err != nil || delRes.IsError || !strings.Contains(delRes.Content, `"deleted":true`) {
			t.Fatalf("trigger_delete = (%+v, %v)", delRes, err)
		}
		delAgain, err := provider.Call(t.Context(), "trigger_delete", mustJSON(t, map[string]any{"id": created.ID}))
		if err != nil || !delAgain.IsError {
			t.Fatalf("trigger_delete(again) = (%+v, %v), want IsError=true", delAgain, err)
		}

		// Explicit kind + schedule creation and full event field updates.
		evCreate, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "ev", "prompt": "p", "kind": "event", "connector": "hub",
		}))
		if err != nil || evCreate.IsError {
			t.Fatalf("explicit event create = (%+v, %v)", evCreate, err)
		}
		var evTrig triggers.Trigger
		if err := json.Unmarshal([]byte(evCreate.Content), &evTrig); err != nil {
			t.Fatal(err)
		}
		evUpd, err := provider.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id":             evTrig.ID,
			"connector":      "*",
			"uri":            "feed://*",
			"match":          "deploy",
			"window_seconds": 10,
			"once":           true,
		}))
		if err != nil || evUpd.IsError {
			t.Fatalf("event trigger_update = (%+v, %v)", evUpd, err)
		}

		// Validation edge cases on tools.
		for _, badCall := range []struct {
			tool string
			args string
		}{
			{"trigger_create", `{}`},
			{"trigger_create", `{"name":"x","prompt":"p","kind":"at","every":"5m"}`},
			{"trigger_list", `{"unexpected":1}`},
			{"trigger_update", `{"id":"  "}`},
			{"trigger_delete", `{"id":"  "}`},
		} {
			res, cErr := provider.Call(t.Context(), badCall.tool, json.RawMessage(badCall.args))
			if cErr != nil || !res.IsError {
				t.Fatalf("%s(%s) = (%+v, %v), want tool error", badCall.tool, badCall.args, res, cErr)
			}
		}
		if _, nilErr := (*runner.Runner)(nil).Tools(); nilErr == nil {
			t.Fatal("nil runner Tools() should return error")
		}

		// Target resolution on create/update/reset and propagation to Fire.
		targetStore := triggerstest.New()
		targetRec := &recorder{}
		targetRunner := runner.New(runner.Config{
			Store: targetStore,
			Fire:  targetRec.fire,
			ResolveTarget: func(_ context.Context, ch, addr string) (string, string, error) {
				if addr == "" && ch == "" {
					return "telegram", "-1001/topic/77", nil
				}
				if addr == "Dev" && (ch == "" || ch == "telegram") {
					return "telegram", "-1001/topic/42", nil
				}
				if addr == "-1001/topic/99" && ch == "telegram" {
					return "telegram", "-1001/topic/99", nil
				}
				return "", "", fmt.Errorf("target %q %q is not allowlisted", ch, addr)
			},
		})
		targetTools, err := targetRunner.Tools()
		if err != nil {
			t.Fatal(err)
		}
		targetProv := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return targetTools, nil })
		cancel, done := startRunner(t, targetRunner)

		// Omitting channel/address defaults to active non-default topic.
		due := time.Now().UTC().Add(5 * time.Second).Truncate(time.Second)
		defRes, err := targetProv.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "active-topic", "prompt": "Check topic", "at": due.Format(time.RFC3339),
		}))
		if err != nil || defRes.IsError {
			t.Fatalf("default topic create = (%+v, %v)", defRes, err)
		}
		var defTrig triggers.Trigger
		if err := json.Unmarshal([]byte(defRes.Content), &defTrig); err != nil {
			t.Fatal(err)
		}
		if defTrig.Channel != "telegram" || defTrig.Address != "-1001/topic/77" {
			t.Fatalf("default target = (%q, %q), want (telegram, -1001/topic/77)", defTrig.Channel, defTrig.Address)
		}

		// Human title resolves to canonical target and propagates to Fire.
		titleRes, err := targetProv.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "dev-topic", "prompt": "Check dev", "connector": "hub", "address": "Dev",
		}))
		if err != nil || titleRes.IsError {
			t.Fatalf("title create = (%+v, %v)", titleRes, err)
		}
		var titleTrig triggers.Trigger
		if err := json.Unmarshal([]byte(titleRes.Content), &titleTrig); err != nil {
			t.Fatal(err)
		}
		if titleTrig.Channel != "telegram" || titleTrig.Address != "-1001/topic/42" {
			t.Fatalf("resolved title target = (%q, %q), want (telegram, -1001/topic/42)", titleTrig.Channel, titleTrig.Address)
		}

		// Unallowlisted target returns tool error on create and update.
		badCreate, err := targetProv.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "bad-target", "prompt": "p", "every": "5m", "address": "Unknown",
		}))
		if err != nil || !badCreate.IsError || !strings.Contains(badCreate.Content, "not allowlisted") {
			t.Fatalf("bad target create = (%+v, %v), want tool error", badCreate, err)
		}
		badUpd, err := targetProv.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": titleTrig.ID, "address": "Unknown",
		}))
		if err != nil || !badUpd.IsError || !strings.Contains(badUpd.Content, "not allowlisted") {
			t.Fatalf("bad target update = (%+v, %v), want tool error", badUpd, err)
		}

		// Event fire delivers Trigger.Channel and Trigger.Address to Fire.
		targetRunner.OnSignal(t.Context(), "hub", "u://1", "boom")
		advanceClock(t.Context(), 6*time.Second)
		synctest.Wait()
		fired, _ := targetRec.snapshot()
		if len(fired) != 2 {
			t.Fatalf("fired = %+v, want 2 fires", fired)
		}
		if fired[0].trigger.Channel != "telegram" || fired[0].trigger.Address != "-1001/topic/42" ||
			fired[1].trigger.Channel != "telegram" || fired[1].trigger.Address != "-1001/topic/77" {
			t.Fatalf("fired targets = (%q/%q, %q/%q)", fired[0].trigger.Channel, fired[0].trigger.Address, fired[1].trigger.Channel, fired[1].trigger.Address)
		}

		// Update to another allowlisted address, then reset via "main" and via "".
		updTarget, err := targetProv.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": titleTrig.ID, "address": "-1001/topic/99",
		}))
		if err != nil || updTarget.IsError {
			t.Fatalf("update target = (%+v, %v)", updTarget, err)
		}
		var afterTarget triggers.Trigger
		if err := json.Unmarshal([]byte(updTarget.Content), &afterTarget); err != nil {
			t.Fatal(err)
		}
		if afterTarget.Channel != "telegram" || afterTarget.Address != "-1001/topic/99" {
			t.Fatalf("updated target = (%q, %q), want (telegram, -1001/topic/99)", afterTarget.Channel, afterTarget.Address)
		}

		resetMain, err := targetProv.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": titleTrig.ID, "address": "main",
		}))
		if err != nil || resetMain.IsError {
			t.Fatalf("reset main = (%+v, %v)", resetMain, err)
		}
		var afterMain triggers.Trigger
		if err := json.Unmarshal([]byte(resetMain.Content), &afterMain); err != nil {
			t.Fatal(err)
		}
		if afterMain.Channel != "" || afterMain.Address != "" {
			t.Fatalf("after main reset = (%q, %q), want empty", afterMain.Channel, afterMain.Address)
		}

		updTitleAgain, err := targetProv.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": titleTrig.ID, "address": "Dev",
		}))
		if err != nil || updTitleAgain.IsError {
			t.Fatalf("update Dev again = (%+v, %v)", updTitleAgain, err)
		}
		resetEmpty, err := targetProv.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": titleTrig.ID, "address": "",
		}))
		if err != nil || resetEmpty.IsError {
			t.Fatalf("reset empty = (%+v, %v)", resetEmpty, err)
		}
		var afterEmpty triggers.Trigger
		if err := json.Unmarshal([]byte(resetEmpty.Content), &afterEmpty); err != nil {
			t.Fatal(err)
		}
		if afterEmpty.Channel != "" || afterEmpty.Address != "" {
			t.Fatalf("after empty reset = (%q, %q), want empty", afterEmpty.Channel, afterEmpty.Address)
		}

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run: %v", err)
		}
	})
}

func TestEventTriggerRecordsLastRunAtAndLogsErrors(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		var logBuf bytes.Buffer
		log := slog.New(slog.NewTextHandler(&logBuf, nil))
		r := runner.New(runner.Config{
			Store: store,
			Log:   log,
			Fire: func(context.Context, string, triggers.Trigger, string) error {
				return errors.New("fire boom")
			},
			FallbackSignal: func(context.Context, string, string, string) error {
				return errors.New("fallback boom")
			},
		})
		provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return r.Tools() })
		res, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "watch", "prompt": "check", "kind": "event", "connector": "hub",
		}))
		if err != nil || res.IsError {
			t.Fatalf("trigger_create = (%+v, %v)", res, err)
		}

		r.OnSignal(t.Context(), "other", "u://1", "noise")
		r.OnSignal(t.Context(), "hub", "u://2", "alert")

		list, err := store.List(t.Context())
		if err != nil || len(list) != 1 || list[0].LastRunAt == nil || !list[0].Enabled {
			t.Fatalf("after event fire, stored = (%+v, %v); want Enabled=true and LastRunAt set", list, err)
		}
		logs := logBuf.String()
		if !strings.Contains(logs, "fallback boom") || !strings.Contains(logs, "fire boom") {
			t.Fatalf("expected warning logs for fallback/fire errors, got:\n%s", logs)
		}
	})
}

func TestWindowSyncOnUpdateAndExactMaxWindowItemsBoundary(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := triggerstest.New()
		rec := &recorder{}
		r := runner.New(runner.Config{Store: store, Fire: rec.fire})
		provider := tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) { return r.Tools() })

		cancel, done := startRunner(t, r)
		res, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "burst", "prompt": "old prompt", "connector": "hub", "match": "err", "window_seconds": 30,
		}))
		if err != nil || res.IsError {
			t.Fatalf("trigger_create = (%+v, %v)", res, err)
		}
		var created triggers.Trigger
		if err := json.Unmarshal([]byte(res.Content), &created); err != nil {
			t.Fatal(err)
		}

		// Emit exactly 32 unique matching signals: zero overflow line expected.
		for i := range 32 {
			r.OnSignal(t.Context(), "hub", "feed://1", fmt.Sprintf("err-%02d", i))
		}

		// Update prompt and shorten window_seconds from 30 to 20 while filter stays unchanged: keeps buffer and fires at +20s.
		updRes, err := provider.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": created.ID, "prompt": "new prompt", "window_seconds": 20,
		}))
		if err != nil || updRes.IsError {
			t.Fatalf("trigger_update(window=20) = (%+v, %v)", updRes, err)
		}

		advanceClock(t.Context(), 21*time.Second)
		synctest.Wait()
		fired, _ := rec.snapshot()
		if len(fired) != 1 || fired[0].trigger.Prompt != "new prompt" || strings.Contains(fired[0].payload, "more coalesced events") {
			t.Fatalf("fired after window sync = %+v; want 1 fire with 'new prompt' and zero overflow line at 32 items", fired)
		}

		// Filter change clears buffered window events so old unmatched signals do not fire.
		r.OnSignal(t.Context(), "hub", "feed://1", "err-stale")
		updMatch, err := provider.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": created.ID, "match": "panic",
		}))
		if err != nil || updMatch.IsError {
			t.Fatalf("trigger_update(match=panic) = (%+v, %v)", updMatch, err)
		}
		advanceClock(t.Context(), 25*time.Second)
		synctest.Wait()
		if firedAfter, _ := rec.snapshot(); len(firedAfter) != 1 {
			t.Fatalf("stale buffer should have been cleared on match update: %+v", firedAfter)
		}

		// Target channel/address change also clears buffered window events.
		r.OnSignal(t.Context(), "hub", "feed://1", "panic-stale")
		updChanAddr, err := provider.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": created.ID, "channel": "telegram", "address": "-1001/topic/77",
		}))
		if err != nil || updChanAddr.IsError {
			t.Fatalf("trigger_update(channel/address) = (%+v, %v)", updChanAddr, err)
		}
		advanceClock(t.Context(), 25*time.Second)
		synctest.Wait()
		if firedAfterTarget, _ := rec.snapshot(); len(firedAfterTarget) != 1 {
			t.Fatalf("stale buffer should have been cleared on target update: %+v", firedAfterTarget)
		}

		// Shorthand + explicit schedule conflict and re-enabling past `at` trigger are rejected.
		past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
		pastCreated, err := store.Create(t.Context(), triggers.Trigger{
			Name: "old", Prompt: "p", Kind: triggers.KindAt, Schedule: past, Once: true, Enabled: false,
		})
		if err != nil {
			t.Fatal(err)
		}
		reEnablePast, err := provider.Call(t.Context(), "trigger_update", mustJSON(t, map[string]any{
			"id": pastCreated.ID, "enabled": true,
		}))
		if err != nil || !reEnablePast.IsError {
			t.Fatalf("re-enable past at = (%+v, %v), want tool error", reEnablePast, err)
		}
		ambig, err := provider.Call(t.Context(), "trigger_create", mustJSON(t, map[string]any{
			"name": "ambig", "prompt": "p", "every": "5m", "schedule": "10m",
		}))
		if err != nil || !ambig.IsError {
			t.Fatalf("ambiguous every+schedule = (%+v, %v), want tool error", ambig, err)
		}

		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Run: %v", err)
		}
	})
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

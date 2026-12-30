package triggers_test

import (
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/triggers"
)

func TestValidateAndPrepare(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)

	t.Run("at_valid_and_disabled", func(t *testing.T) {
		t.Parallel()
		got, err := triggers.ValidateAndPrepare(triggers.Trigger{
			Name:     "  dentist ",
			Prompt:   "  Remind about dentist ",
			Kind:     triggers.KindAt,
			Schedule: "2026-05-10T15:00:00+03:00",
			Enabled:  true,
		}, now)
		if err != nil {
			t.Fatalf("ValidateAndPrepare(at): %v", err)
		}
		want := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
		if !got.Once || got.Name != "dentist" || got.Prompt != "Remind about dentist" || got.NextRunAt == nil || !got.NextRunAt.Equal(want) {
			t.Fatalf("got %+v, want NextRunAt=%v Once=true", got, want)
		}

		disabled, err := triggers.ValidateAndPrepare(triggers.Trigger{
			Name: "dentist", Prompt: "p", Kind: triggers.KindAt, Schedule: "2026-05-10T15:00:00Z", Enabled: false,
		}, now)
		if err != nil || disabled.NextRunAt != nil {
			t.Fatalf("disabled at = (%+v, %v), want nil NextRunAt", disabled, err)
		}
	})

	t.Run("every_valid", func(t *testing.T) {
		t.Parallel()
		got, err := triggers.ValidateAndPrepare(triggers.Trigger{
			Name: "poll", Prompt: "check", Kind: triggers.KindEvery, Schedule: "15m", Once: true, Enabled: true,
		}, now)
		if err != nil {
			t.Fatalf("ValidateAndPrepare(every): %v", err)
		}
		want := now.Add(15 * time.Minute)
		if got.Once || got.NextRunAt == nil || !got.NextRunAt.Equal(want) {
			t.Fatalf("got %+v, want Once=false NextRunAt=%v", got, want)
		}
	})

	t.Run("cron_valid", func(t *testing.T) {
		t.Parallel()
		got, err := triggers.ValidateAndPrepare(triggers.Trigger{
			Name: "morning", Prompt: "brief", Kind: triggers.KindCron, Schedule: "30 9 * * 1-5", Timezone: "Europe/Moscow", Enabled: true,
		}, now)
		if err != nil {
			t.Fatalf("ValidateAndPrepare(cron): %v", err)
		}
		// 2026-05-10 is Sunday; next weekday 09:30 MSK (UTC+3) is Monday 2026-05-11 06:30 UTC.
		want := time.Date(2026, 5, 11, 6, 30, 0, 0, time.UTC)
		if got.NextRunAt == nil || !got.NextRunAt.Equal(want) {
			t.Fatalf("got NextRunAt=%v, want %v", got.NextRunAt, want)
		}
	})

	t.Run("event_valid", func(t *testing.T) {
		t.Parallel()
		got, err := triggers.ValidateAndPrepare(triggers.Trigger{
			Name: "board", Prompt: "triage", Kind: triggers.KindEvent, Connector: "duq-hub", URI: "board://*", Match: "urgent", WindowSeconds: 30, Enabled: true,
		}, now)
		if err != nil || got.NextRunAt != nil {
			t.Fatalf("ValidateAndPrepare(event) = (%+v, %v)", got, err)
		}
	})

	t.Run("channel_and_address_target", func(t *testing.T) {
		t.Parallel()
		emptyTarget, err := triggers.ValidateAndPrepare(triggers.Trigger{
			Name: "dm", Prompt: "p", Kind: triggers.KindEvery, Schedule: "5m",
			Channel: "  ", Address: " \t ", Enabled: true,
		}, now)
		if err != nil || emptyTarget.Channel != "" || emptyTarget.Address != "" {
			t.Fatalf("empty target = (%+v, %v), want empty Channel/Address", emptyTarget, err)
		}

		topicTarget, err := triggers.ValidateAndPrepare(triggers.Trigger{
			Name: "topic", Prompt: "p", Kind: triggers.KindEvery, Schedule: "5m",
			Channel: "  telegram ", Address: " -1001/topic/77  ", Enabled: true,
		}, now)
		if err != nil || topicTarget.Channel != "telegram" || topicTarget.Address != "-1001/topic/77" {
			t.Fatalf("topic target = (%+v, %v), want trimmed Channel/Address", topicTarget, err)
		}
	})

	t.Run("validation_errors", func(t *testing.T) {
		t.Parallel()
		bad := []triggers.Trigger{
			{Name: "", Prompt: "p", Kind: triggers.KindAt, Schedule: "2026-05-11T00:00:00Z"},
			{Name: "n", Prompt: "  ", Kind: triggers.KindAt, Schedule: "2026-05-11T00:00:00Z"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "5m", Channel: "telegram"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "5m", Channel: "telegram", Address: "   "},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "5m", Address: "-1001/topic/77"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "5m", Channel: "   ", Address: "-1001/topic/77"},
			{Name: "n", Prompt: "p", Kind: "bogus"},
			{Name: "n", Prompt: "p", Kind: triggers.KindAt, Schedule: "not-rfc3339"},
			{Name: "n", Prompt: "p", Kind: triggers.KindAt, Schedule: "2026-05-11T00:00:00Z", Timezone: "UTC"},
			{Name: "n", Prompt: "p", Kind: triggers.KindAt, Schedule: "2026-05-11T00:00:00Z", Connector: "c"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "500ms"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "bad"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "10s", Timezone: "UTC"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvery, Schedule: "10s", Connector: "c"},
			{Name: "n", Prompt: "p", Kind: triggers.KindCron, Schedule: "0 9 * * *"},
			{Name: "n", Prompt: "p", Kind: triggers.KindCron, Schedule: "0 9 * * *", Timezone: "NoSuch/Zone"},
			{Name: "n", Prompt: "p", Kind: triggers.KindCron, Schedule: "99 9 * * *", Timezone: "UTC"},
			{Name: "n", Prompt: "p", Kind: triggers.KindCron, Schedule: "0 9 * * *", Timezone: "UTC", URI: "x"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvent},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvent, Connector: "*", Schedule: "10s"},
			{Name: "n", Prompt: "p", Kind: triggers.KindEvent, Connector: "*", WindowSeconds: -1},
		}
		for i, tc := range bad {
			if _, err := triggers.ValidateAndPrepare(tc, now); err == nil {
				t.Errorf("case %d (%+v): expected error, got nil", i, tc)
			}
		}
	})
}

func TestPipelineARecurringIntervalTriggerAdvancesOnCadenceAndCoalescesMissedRuns(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 10, 12, 35, 0, 0, time.UTC)
	due35mAgo := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)

	next, enabled := triggers.Advance(triggers.Trigger{
		Kind:      triggers.KindEvery,
		Schedule:  "10m",
		Enabled:   true,
		NextRunAt: &due35mAgo,
	}, now)
	want := time.Date(2026, 5, 10, 12, 40, 0, 0, time.UTC)
	if !enabled || next == nil || !next.Equal(want) {
		t.Fatalf("Advance(every 10m from 12:00 at 12:35) = (%v, %v), want (%v, true)", next, enabled, want)
	}

	// Exact boundary (now == NextRunAt) advances by 1 step.
	exactNext, exactEnabled := triggers.Advance(triggers.Trigger{
		Kind: triggers.KindEvery, Schedule: "10m", Enabled: true, NextRunAt: &now,
	}, now)
	if !exactEnabled || exactNext == nil || !exactNext.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("Advance(exact) = (%v, %v)", exactNext, exactEnabled)
	}

	// One-shot at and once cron both disable.
	if n, en := triggers.Advance(triggers.Trigger{Kind: triggers.KindAt, Enabled: true}, now); en || n != nil {
		t.Fatalf("Advance(at) = (%v, %v), want (nil, false)", n, en)
	}
	if n, en := triggers.Advance(triggers.Trigger{Kind: triggers.KindCron, Schedule: "0 * * * *", Timezone: "UTC", Once: true, Enabled: true}, now); en || n != nil {
		t.Fatalf("Advance(cron once) = (%v, %v), want (nil, false)", n, en)
	}

	// Recurring cron coalesces missed ticks to strictly > now.
	cronNext, cronEnabled := triggers.Advance(triggers.Trigger{
		Kind: triggers.KindCron, Schedule: "0 * * * *", Timezone: "UTC", Enabled: true,
	}, now)
	wantCron := time.Date(2026, 5, 10, 13, 0, 0, 0, time.UTC)
	if !cronEnabled || cronNext == nil || !cronNext.Equal(wantCron) {
		t.Fatalf("Advance(cron) = (%v, %v), want (%v, true)", cronNext, cronEnabled, wantCron)
	}
}

func TestMatchesEvent(t *testing.T) {
	t.Parallel()
	trig := triggers.Trigger{
		Kind:      triggers.KindEvent,
		Connector: "github",
		URI:       "repo://duq/*",
		Match:     "PANIC",
		Enabled:   true,
	}
	if !trig.MatchesEvent("github", "repo://duq/issues/1", "worker panic in handler") {
		t.Fatal("expected match on connector, prefix URI, and case-insensitive substring")
	}
	if trig.MatchesEvent("gitlab", "repo://duq/issues/1", "panic") {
		t.Fatal("unexpected match on wrong connector")
	}
	if trig.MatchesEvent("github", "repo://other/issues/1", "panic") {
		t.Fatal("unexpected match on wrong URI prefix")
	}
	if trig.MatchesEvent("github", "repo://duq/issues/1", "all healthy") {
		t.Fatal("unexpected match when content misses match text")
	}

	disabled := trig
	disabled.Enabled = false
	if disabled.MatchesEvent("github", "repo://duq/issues/1", "panic") {
		t.Fatal("disabled trigger should not match")
	}

	wildcard := triggers.Trigger{Kind: triggers.KindEvent, Connector: "*", Enabled: true}
	if !wildcard.MatchesEvent("any-conn", "any://uri", "anything") {
		t.Fatal("wildcard connector and empty URI/match should match everything")
	}

	exactURI := triggers.Trigger{Kind: triggers.KindEvent, Connector: "hub", URI: "board://feed", Enabled: true}
	if !exactURI.MatchesEvent("hub", "board://feed", "x") || exactURI.MatchesEvent("hub", "board://feed/2", "x") {
		t.Fatal("exact URI matching failed")
	}
}

func TestTriggerEveryAndEventBoundaries(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)

	oneSec, err := triggers.ValidateAndPrepare(triggers.Trigger{
		Name: "sec", Prompt: "tick", Kind: triggers.KindEvery, Schedule: "1s", Enabled: true,
	}, now)
	if err != nil || oneSec.NextRunAt == nil || !oneSec.NextRunAt.Equal(now.Add(time.Second)) {
		t.Fatalf("ValidateAndPrepare(every=1s) = (%+v, %v)", oneSec, err)
	}
	if _, err := triggers.ValidateAndPrepare(triggers.Trigger{
		Name: "subsec", Prompt: "tick", Kind: triggers.KindEvery, Schedule: "999ms", Enabled: true,
	}, now); err == nil {
		t.Fatal("ValidateAndPrepare(every=999ms): expected error")
	}

	evZero, err := triggers.ValidateAndPrepare(triggers.Trigger{
		Name: "ev0", Prompt: "p", Kind: triggers.KindEvent, Connector: "hub", WindowSeconds: 0, Enabled: true,
	}, now)
	if err != nil || evZero.WindowSeconds != 0 {
		t.Fatalf("ValidateAndPrepare(window=0) = (%+v, %v)", evZero, err)
	}
	if _, err := triggers.ValidateAndPrepare(triggers.Trigger{
		Name: "evneg", Prompt: "p", Kind: triggers.KindEvent, Connector: "hub", WindowSeconds: -1, Enabled: true,
	}, now); err == nil {
		t.Fatal("ValidateAndPrepare(window=-1): expected error")
	}

	if next, ok := triggers.Advance(triggers.Trigger{Kind: triggers.KindEvery, Schedule: "bad"}, now); ok || next != nil {
		t.Fatalf("Advance(bad duration) = (%v, %t), want (nil, false)", next, ok)
	}
	if next, ok := triggers.Advance(triggers.Trigger{Kind: triggers.KindEvery, Schedule: "999ms"}, now); ok || next != nil {
		t.Fatalf("Advance(999ms) = (%v, %t), want (nil, false)", next, ok)
	}
	if next, ok := triggers.Advance(triggers.Trigger{Kind: triggers.KindEvery, Schedule: "1s"}, now); !ok || next == nil || !next.Equal(now.Add(time.Second)) {
		t.Fatalf("Advance(1s, nil anchor) = (%v, %t), want +1s", next, ok)
	}
}

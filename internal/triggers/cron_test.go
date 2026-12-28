package triggers_test

import (
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/triggers"
)

func TestPipelineACronTriggerComputesNextOccurrenceInItsIANATimezoneAcrossDST(t *testing.T) {
	t.Parallel()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("LoadLocation(America/New_York): %v", err)
	}
	msk, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatalf("LoadLocation(Europe/Moscow): %v", err)
	}

	// Normal timezone conversion: 09:15 Europe/Moscow (UTC+3) after 06:00 UTC -> 06:15 UTC same day.
	got, err := triggers.NextCron("15 9 * * *", msk, time.Date(2026, 1, 15, 6, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NextCron(Moscow): %v", err)
	}
	if want := time.Date(2026, 1, 15, 6, 15, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("NextCron(Moscow) = %v, want %v", got, want)
	}

	// Spring-forward DST gap in America/New_York: 2026-03-08 02:00 jumps to 03:00 EDT (UTC-4).
	// 02:30 local does not exist on 2026-03-08; next real 02:30 EDT is 2026-03-09 02:30 EDT = 06:30 UTC.
	beforeGap := time.Date(2026, 3, 8, 6, 0, 0, 0, time.UTC) // 01:00 EST
	gotGap, err := triggers.NextCron("30 2 * * *", ny, beforeGap)
	if err != nil {
		t.Fatalf("NextCron(DST gap): %v", err)
	}
	if want := time.Date(2026, 3, 9, 6, 30, 0, 0, time.UTC); !gotGap.Equal(want) {
		t.Fatalf("NextCron(DST gap) = %v (%v), want %v", gotGap, gotGap.In(ny), want)
	}

	// 03:00 local on spring-forward day fires immediately after 01:59 EST (at 07:00 UTC).
	got3am, err := triggers.NextCron("0 3 * * *", ny, beforeGap)
	if err != nil {
		t.Fatalf("NextCron(03:00 after gap): %v", err)
	}
	if want := time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC); !got3am.Equal(want) {
		t.Fatalf("NextCron(03:00 after gap) = %v, want %v", got3am, want)
	}

	// Fall-back DST overlap in America/New_York: 2026-11-01 01:00..01:59 occurs in EDT (05:00..05:59 UTC)
	// and again in EST (06:00..06:59 UTC). Asking after 01:45 EDT (05:45 UTC) reaches 01:30 EST (06:30 UTC).
	inFirst1am := time.Date(2026, 11, 1, 5, 45, 0, 0, time.UTC)
	gotOverlap, err := triggers.NextCron("30 1 * * *", ny, inFirst1am)
	if err != nil {
		t.Fatalf("NextCron(DST overlap): %v", err)
	}
	if want := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC); !gotOverlap.Equal(want) {
		t.Fatalf("NextCron(DST overlap) = %v, want %v", gotOverlap, want)
	}
}

func TestCronSyntaxAndPOSIXDaySemantics(t *testing.T) {
	t.Parallel()
	after := time.Date(2026, 5, 10, 10, 0, 0, 0, time.UTC) // Sunday May 10, 2026

	// Both 0 and 7 mean Sunday.
	for _, expr := range []string{"0 12 * * 0", "0 12 * * 7"} {
		got, err := triggers.NextCron(expr, time.UTC, after)
		if err != nil {
			t.Fatalf("NextCron(%q): %v", expr, err)
		}
		if want := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC); !got.Equal(want) {
			t.Fatalf("NextCron(%q) = %v, want %v", expr, got, want)
		}
	}

	// POSIX OR rule: when both dom (15 = Friday May 15) and dow (1 = Monday May 11) are restricted, either matches!
	gotOR, err := triggers.NextCron("0 8 15 * 1", time.UTC, after)
	if err != nil {
		t.Fatalf("NextCron(dom+dow OR): %v", err)
	}
	if want := time.Date(2026, 5, 11, 8, 0, 0, 0, time.UTC); !gotOR.Equal(want) {
		t.Fatalf("NextCron(dom+dow OR) = %v, want Monday %v", gotOR, want)
	}

	// Step and list syntax: */15 and 1-5/2.
	gotStep, err := triggers.NextCron("*/15 1,3,5-11/2 * * *", time.UTC, time.Date(2026, 5, 10, 10, 14, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NextCron(step/list): %v", err)
	}
	if want := time.Date(2026, 5, 10, 11, 0, 0, 0, time.UTC); !gotStep.Equal(want) {
		t.Fatalf("NextCron(step/list) = %v, want %v", gotStep, want)
	}

	// Impossible date (Feb 31) and malformed expressions fail cleanly.
	for _, bad := range []string{
		"",
		"* * * *",
		"* * * * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * * 13 *",
		"* * * * 8",
		"*/0 * * * *",
		"5-2 * * * *",
		"1-2-3 * * * *",
		"1/2/3 * * * *",
		"1,,2 * * * *",
		"0 0 31 2 *",
	} {
		if _, err := triggers.NextCron(bad, time.UTC, after); err == nil {
			t.Errorf("NextCron(%q): expected error, got nil", bad)
		}
	}
	if _, err := triggers.NextCron("* * * * *", nil, after); err == nil {
		t.Error("NextCron(nil loc): expected error")
	}

	// Non-leap century year 2100 skips Feb 29 and resolves to 2104-02-29 within the 8-year horizon.
	gotCenturyLeap, err := triggers.NextCron("0 0 29 2 *", time.UTC, time.Date(2096, 3, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NextCron(2100 century leap skip): %v", err)
	}
	if want := time.Date(2104, 2, 29, 0, 0, 0, 0, time.UTC); !gotCenturyLeap.Equal(want) {
		t.Fatalf("NextCron(2100 century leap skip) = %v, want %v", gotCenturyLeap, want)
	}

	// Exact min/max boundary acceptance (0..59, 0..23, 1..31, 1..12, 0..7) and comma list ordering.
	gotBounds, err := triggers.NextCron("0,59 0,23 1,31 1,12 0,7", time.UTC, time.Date(2026, 12, 31, 23, 58, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NextCron(exact bounds): %v", err)
	}
	if want := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC); !gotBounds.Equal(want) {
		t.Fatalf("NextCron(exact bounds) = %v, want %v", gotBounds, want)
	}

	for _, bad := range []string{
		"*/ * * * *",
		"-1 * * * *",
		"* * 32 * *",
		"* * * 0 *",
		"0-60 * * * *",
		"* * 1-32 * *",
		"* * * 0-12 *",
		"* * * * 0-8",
	} {
		if _, err := triggers.NextCron(bad, time.UTC, after); err == nil {
			t.Errorf("NextCron(%q): expected bounds error", bad)
		}
	}
}

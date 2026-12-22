// Package journaltest holds the contract of the journal port as one suite of tests, and the journal in memory that
// passes it. It is imported by tests only.
package journaltest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// Contract runs the contract of the journal port against the journals open returns, a new empty one for each test.
func Contract(t *testing.T, open func(t *testing.T) journal.Journal) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, j journal.Journal)
	}{
		{name: "appended_events_are_read_in_order", run: func(t *testing.T, j journal.Journal) {
			first := journal.Event{Type: "input.received", Origin: "a", Data: json.RawMessage(`{"n":1}`)}
			if err := j.Append(t.Context(), first); err != nil {
				t.Fatalf("Append(%+v) = %v; want nil", first, err)
			}
			events, err := j.Read(t.Context(), 0)
			if err != nil || len(events) != 1 {
				t.Fatalf("Read(0) = %+v, %v; want the one event %+v, nil", events, err, first)
			}
			turn := events[0].Seq
			second := journal.Event{Turn: turn, Type: "turn.started", Data: json.RawMessage(`{"n":2}`)}
			third := journal.Event{Turn: turn, Type: "turn.finished", Data: json.RawMessage(`{"n":3}`)}
			if err := j.Append(t.Context(), second, third); err != nil {
				t.Fatalf("Append(%+v, %+v) = %v; want nil", second, third, err)
			}

			events, err = j.Read(t.Context(), 0)
			if err != nil {
				t.Fatalf("Read(0) = %v; want nil", err)
			}
			if got := types(events); !slices.Equal(got, []string{"input.received", "turn.started", "turn.finished"}) {
				t.Fatalf("Read(0) returned the types %v; want %v", got, []string{"input.received", "turn.started", "turn.finished"})
			}
			if events[0].Seq >= events[1].Seq || events[1].Seq >= events[2].Seq {
				t.Errorf("Read(0) returned the seqs %d, %d, %d; want them rising", events[0].Seq, events[1].Seq, events[2].Seq)
			}
			if events[0].Origin != "a" || events[0].Turn != 0 || events[1].Turn != turn || !sameJSON(t, events[2].Data, third.Data) {
				t.Errorf("Read(0) = %+v; want %+v, %+v and %+v with the seqs it gave", events, first, second, third)
			}
			after, err := j.Read(t.Context(), events[0].Seq)
			if err != nil {
				t.Fatalf("Read(%d) = %v; want nil", events[0].Seq, err)
			}
			if got := types(after); !slices.Equal(got, []string{"turn.started", "turn.finished"}) {
				t.Errorf("Read(%d) returned the types %v; want %v", events[0].Seq, got, []string{"turn.started", "turn.finished"})
			}
		}},
		{name: "an_origin_appended_again_is_a_duplicate_and_appends_nothing", run: func(t *testing.T, j journal.Journal) {
			if err := j.Append(t.Context(), received("a")); err != nil {
				t.Fatalf("Append(%+v) = %v; want nil", received("a"), err)
			}
			refused(t, j, 1, received("b"), received("a"))
		}},
		{name: "an_origin_twice_in_one_append_is_a_duplicate_and_appends_nothing", run: func(t *testing.T, j journal.Journal) {
			refused(t, j, 0, received("a"), received("a"))
		}},
		{name: "Pipeline_An_event_that_holds_the_escape_of_the_zero_character_is_appended_and_read_back", run: func(t *testing.T, j journal.Journal) {
			zero := journal.Event{Type: "input.received", Origin: "a", Data: json.RawMessage(`{"content":"a\u0000b"}`)}
			if err := j.Append(t.Context(), zero); err != nil {
				t.Fatalf("Append(%s) = %v; want nil", zero.Data, err)
			}
			events, err := j.Read(t.Context(), 0)
			if err != nil || len(events) != 1 || !sameJSON(t, events[0].Data, zero.Data) {
				t.Errorf("Read(0) = %+v, %v; want the one event holding %s", events, err, zero.Data)
			}
		}},
		{name: "Pipeline_An_append_in_an_ended_context_appends_nothing_and_returns_the_contexts_error", run: func(t *testing.T, j journal.Journal) {
			ended, end := context.WithCancel(t.Context())
			end()
			if err := j.Append(ended, received("a")); !errors.Is(err, context.Canceled) {
				t.Errorf("Append in an ended context = %v; want %v", err, context.Canceled)
			}
			if kept, err := j.Read(t.Context(), 0); err != nil || len(kept) != 0 {
				t.Errorf("Read(0) = %+v, %v; want no event, nil", kept, err)
			}
		}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) { t.Parallel(); scenario.run(t, open(t)) })
	}
}

// received is an input event of the origin.
func received(origin string) journal.Event {
	return journal.Event{Type: "input.received", Origin: origin, Data: json.RawMessage(`{}`)}
}

// refused checks that appending the events is a duplicate and leaves the journal with the count of events it held.
func refused(t *testing.T, j journal.Journal, held int, events ...journal.Event) {
	t.Helper()
	if err := j.Append(t.Context(), events...); !errors.Is(err, journal.ErrDuplicate) {
		t.Errorf("Append(%+v) = %v; want %v", events, err, journal.ErrDuplicate)
	}
	kept, err := j.Read(t.Context(), 0)
	if err != nil {
		t.Fatalf("Read(0) = %v; want nil", err)
	}
	if len(kept) != held {
		t.Errorf("Read(0) = %+v; want %d events", kept, held)
	}
}

// sameJSON reports whether a and b hold the same JSON value: a journal keeps the value of an event's data, not the
// spacing of its text.
func sameJSON(t *testing.T, a, b json.RawMessage) bool {
	t.Helper()
	var va, vb any
	if err := json.Unmarshal(a, &va); err != nil {
		t.Fatalf("json.Unmarshal(%s) = %v; want nil", a, err)
	}
	if err := json.Unmarshal(b, &vb); err != nil {
		t.Fatalf("json.Unmarshal(%s) = %v; want nil", b, err)
	}
	return reflect.DeepEqual(va, vb)
}

// types returns the types of the events, in order.
func types(events []journal.Event) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

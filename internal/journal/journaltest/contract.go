// Package journaltest holds the contract of the journal port as one suite of tests, and the journal in memory that
// passes it. It is imported by tests only.
package journaltest

import (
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
	t.Run("appended events are read in order", func(t *testing.T) { t.Parallel(); appendedInOrder(t, open(t)) })
	t.Run("an origin appended again is a duplicate and appends nothing", func(t *testing.T) { t.Parallel(); duplicateOrigin(t, open(t)) })
	t.Run("an origin twice in one append is a duplicate and appends nothing", func(t *testing.T) { t.Parallel(); duplicateInOneAppend(t, open(t)) })
}

// appendedInOrder checks that appended events are read in order.
func appendedInOrder(t *testing.T, j journal.Journal) {
	t.Helper()
	first := journal.Event{Type: "input.received", Origin: "a", Data: json.RawMessage(`{"n":1}`)}
	if err := j.Append(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	events, err := j.Read(t.Context(), 0)
	if err != nil || len(events) != 1 {
		t.Fatalf("Read returned %v and %v, want the one event", events, err)
	}
	turn := events[0].Seq
	second := journal.Event{Turn: turn, Type: "turn.started", Data: json.RawMessage(`{"n":2}`)}
	third := journal.Event{Turn: turn, Type: "turn.finished", Data: json.RawMessage(`{"n":3}`)}
	if err := j.Append(t.Context(), second, third); err != nil {
		t.Fatal(err)
	}

	events, err = j.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := types(events); !slices.Equal(got, []string{"input.received", "turn.started", "turn.finished"}) {
		t.Fatalf("Read returned the types %v, want them in the order appended", got)
	}
	assertRising(t, events)
	if events[0].Origin != "a" || events[1].Turn != turn || !sameJSON(t, events[2].Data, third.Data) {
		t.Fatalf("Read returned %+v, want the events as appended", events)
	}
	after, err := j.Read(t.Context(), events[0].Seq)
	if err != nil {
		t.Fatal(err)
	}
	if got := types(after); !slices.Equal(got, []string{"turn.started", "turn.finished"}) {
		t.Fatalf("Read after the first event returned %v, want the two after it", got)
	}
}

// duplicateOrigin checks that an append holding an origin the journal has is a duplicate and appends nothing.
func duplicateOrigin(t *testing.T, j journal.Journal) {
	t.Helper()
	if err := j.Append(t.Context(), received("a")); err != nil {
		t.Fatal(err)
	}
	refused(t, j, 1, received("b"), received("a"))
}

// duplicateInOneAppend checks that an origin twice in one append is a duplicate and appends nothing.
func duplicateInOneAppend(t *testing.T, j journal.Journal) {
	t.Helper()
	refused(t, j, 0, received("a"), received("a"))
}

// received is an input event of the origin.
func received(origin string) journal.Event {
	return journal.Event{Type: "input.received", Origin: origin, Data: json.RawMessage(`{}`)}
}

// refused checks that appending the events is a duplicate and leaves the journal with the count of events it held.
func refused(t *testing.T, j journal.Journal, held int, events ...journal.Event) {
	t.Helper()
	if err := j.Append(t.Context(), events...); !errors.Is(err, journal.ErrDuplicate) {
		t.Fatalf("Append returned %v, want %v", err, journal.ErrDuplicate)
	}
	kept, err := j.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != held {
		t.Fatalf("the journal holds %+v, want %d", kept, held)
	}
}

// assertRising fails the test unless the seq of each event is above the seq of the event before it.
func assertRising(t *testing.T, events []journal.Event) {
	t.Helper()
	for i := 1; i < len(events); i++ {
		if events[i].Seq <= events[i-1].Seq {
			t.Fatalf("the seq %d follows %d, want it above", events[i].Seq, events[i-1].Seq)
		}
	}
}

// sameJSON reports whether a and b hold the same JSON value: a journal keeps the value of an event's data, not the
// spacing of its text.
func sameJSON(t *testing.T, a, b json.RawMessage) bool {
	t.Helper()
	var va, vb any
	if err := json.Unmarshal(a, &va); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &vb); err != nil {
		t.Fatal(err)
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

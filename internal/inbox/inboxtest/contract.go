// Package inboxtest holds the contract of the inbox port as one suite of tests, and the inbox in memory that passes
// it. It is imported by tests only.
package inboxtest

import (
	"context"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/inbox"
)

// Contract runs the contract of the inbox port against the inboxes open returns, a new empty one for each test.
func Contract(t *testing.T, open func(t *testing.T) inbox.Inbox) {
	tests := []struct {
		name string
		run  func(t *testing.T, in inbox.Inbox)
	}{
		{"an input is consumed", consumed},
		{"an origin put twice is delivered once", deliveredOnce},
		{"an invalid input is refused", invalidRefused},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			test.run(t, open(t))
		})
	}
}

// consumed checks that an input is consumed.
func consumed(t *testing.T, in inbox.Inbox) {
	input := inbox.Input{Origin: "telegram:1", Channel: "telegram", Address: "42", User: "u", Text: "hello"}
	if err := in.Put(t.Context(), input); err != nil {
		t.Fatal(err)
	}

	got := consumeUntil(t, in, "telegram:1", nil)

	if !slices.Equal(got, []inbox.Input{input}) {
		t.Fatalf("Consume handed %+v, want %+v", got, input)
	}
}

// deliveredOnce checks that an origin put twice is delivered once.
func deliveredOnce(t *testing.T, in inbox.Inbox) {
	for _, origin := range []string{"telegram:1", "telegram:1", "telegram:2"} {
		if err := in.Put(t.Context(), inbox.Input{Origin: origin, Channel: "telegram", Address: "42", Text: origin}); err != nil {
			t.Fatal(err)
		}
	}

	got := consumeUntil(t, in, "telegram:2", nil)

	if origins := originsOf(got); !slices.Equal(origins, []string{"telegram:1", "telegram:2"}) {
		t.Fatalf("Consume handed the origins %v, want telegram:1 once and then telegram:2", origins)
	}
}

// invalidRefused checks that an invalid input is refused.
func invalidRefused(t *testing.T, in inbox.Inbox) {
	for _, origin := range []string{"telegram:1", "", "telegram:2"} {
		if err := in.Put(t.Context(), inbox.Input{Origin: origin, Channel: "telegram", Address: "42", Text: origin}); err != nil {
			t.Fatal(err)
		}
	}

	got := consumeUntil(t, in, "telegram:2", func(input inbox.Input) error {
		if input.Origin == "telegram:1" {
			return inbox.ErrInvalid
		}
		return nil
	})

	if origins := originsOf(got); !slices.Equal(origins, []string{"telegram:1", "telegram:2"}) {
		t.Fatalf("Consume handed the origins %v, want telegram:1 and telegram:2, and no input without an origin", origins)
	}
	if err := in.Put(t.Context(), inbox.Input{Origin: "telegram:3", Channel: "telegram", Address: "42", Text: "3"}); err != nil {
		t.Fatal(err)
	}
	if origins := originsOf(consumeUntil(t, in, "telegram:3", nil)); !slices.Equal(origins, []string{"telegram:3"}) {
		t.Fatalf("the next Consume handed the origins %v, want telegram:3 alone", origins)
	}
}

// originsOf returns the origins of the inputs, in order.
func originsOf(inputs []inbox.Input) []string {
	out := make([]string, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, in.Origin)
	}
	return out
}

// consumeUntil consumes the inbox until the input of the origin last has been handed over, and returns every input
// handed over. Each input is answered with what refuse returns for it, nil when refuse is nil.
func consumeUntil(t *testing.T, in inbox.Inbox, last string, refuse func(inbox.Input) error) []inbox.Input {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var handed []inbox.Input
	err := in.Consume(ctx, func(_ context.Context, input inbox.Input) error {
		handed = append(handed, input)
		if input.Origin == last {
			stop()
		}
		if refuse == nil {
			return nil
		}
		return refuse(input)
	})
	if err != nil {
		t.Fatalf("Consume returned %v", err)
	}
	return handed
}

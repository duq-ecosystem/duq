package enginecommand_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
)

// run runs the engine command of a core on three, among one, two and three, whose switch does switchTo, as the call
// example:7 with the words in ctx, and returns its replies and its error.
func run(ctx context.Context, switchTo func(context.Context, string, string) error, words ...string) ([]command.Reply, error) {
	var replies []command.Reply
	c := enginecommand.New("three", []string{"one", "two", "three"}, switchTo)
	err := c.Run(ctx, command.Call{ID: "example:7", Words: words, Reply: func(_ context.Context, r command.Reply) error {
		replies = append(replies, r)
		return nil
	}})
	return replies, err
}

func TestTheEngineCommandAnswersEveryCall(t *testing.T) {
	t.Parallel()
	texts := func(texts ...string) (out []command.Reply) {
		for _, text := range texts {
			out = append(out, command.Reply{Text: text})
		}
		return out
	}
	for _, c := range []struct {
		name  string
		words []string
		err   error
		want  []command.Reply
		asked []string
	}{
		{"the menu offers every other engine", nil, nil, []command.Reply{{Text: "Engine: three",
			Choices: []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}},
			Plain:   "Switch: /engine one, /engine two"}}, nil},
		{"the engine the core runs on is answered without the node", []string{"three"}, nil, texts("Engine: three"), nil},
		{"the node's error is told", []string{"two"}, errors.New("boom"),
			texts("Switching the engine to two.", "Engine not switched: boom"), []string{"example:7 two"}},
		{"a switch that did not restart the core is told", []string{"two"}, nil,
			texts("Switching the engine to two.", "Engine not switched: the stack was not started again."), []string{"example:7 two"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asked []string

			got, err := run(t.Context(), func(_ context.Context, requestID, engine string) error {
				asked = append(asked, requestID+" "+engine)
				return c.err
			}, c.words...)

			if err != nil || !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(asked, c.asked) {
				t.Fatalf("Run returned %v, replied %+v and asked %q; want %+v and %q", err, got, asked, c.want, c.asked)
			}
		})
	}
}

func TestASwitchCutShortByTheEndOfTheCoreFails(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())

	got, err := run(ctx, func(ctx context.Context, _, _ string) error {
		cancel()
		return ctx.Err()
	}, "two")

	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, []command.Reply{{Text: "Switching the engine to two."}}) {
		t.Fatalf("Run returned %v and replied %+v, want %v, which leaves the message unconfirmed, after the first reply", err, got, context.Canceled)
	}
}

func TestPipelineTheEngineCommandDoesNotSeeALaterChangeOfTheNamesItWasGiven(t *testing.T) {
	t.Parallel()
	names := []string{"one", "three"}
	c := enginecommand.New("three", names, nil)
	names[0] = "changed"
	var got command.Reply

	err := c.Run(t.Context(), command.Call{Reply: func(_ context.Context, r command.Reply) error { got = r; return nil }})

	if err != nil || got.Plain != "Switch: /engine one" {
		t.Fatalf("Run returned %v and replied %+v, want the choice of one", err, got)
	}
}

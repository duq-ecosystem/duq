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
		{
			name: "the_menu_offers_every_other_engine",
			want: []command.Reply{{
				Text:    "Engine: three",
				Choices: []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}},
				Plain:   "Switch: /engine one, /engine two",
			}},
		},
		{
			name:  "the_engine_the_core_runs_on_is_answered_without_the_node",
			words: []string{"three"},
			want:  texts("Engine: three"),
		},
		{
			name:  "the_nodes_error_is_told",
			words: []string{"two"},
			err:   errors.New("boom"),
			want:  texts("Switching the engine to two.", "Engine not switched: boom"),
			asked: []string{"example:7 two"},
		},
		{
			name:  "a_switch_that_did_not_restart_the_core_is_told",
			words: []string{"two"},
			want:  texts("Switching the engine to two.", "Engine not switched: the stack was not started again."),
			asked: []string{"example:7 two"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asked []string

			got, err := run(t.Context(), func(_ context.Context, requestID, engine string) error {
				asked = append(asked, requestID+" "+engine)
				return c.err
			}, c.words...)

			if err != nil || !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(asked, c.asked) {
				t.Errorf("Run(%q) = %v, replied %+v and asked %q; want nil, %+v and %q", c.words, err, got, asked, c.want, c.asked)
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

	want := []command.Reply{{Text: "Switching the engine to two."}}
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, want) {
		t.Errorf("Run(two) = %v and replied %+v; want %v, which leaves the message unconfirmed, and %+v",
			err, got, context.Canceled, want)
	}
}

func TestPipelineTheEngineCommandDoesNotSeeALaterChangeOfTheNamesItWasGiven(t *testing.T) {
	t.Parallel()
	names := []string{"one", "three"}
	c := enginecommand.New("three", names, nil)
	names[0] = "changed"
	var got command.Reply

	err := c.Run(t.Context(), command.Call{Reply: func(_ context.Context, r command.Reply) error { got = r; return nil }})

	if want := []command.Choice{{Argument: "one", Label: "one"}}; err != nil || !reflect.DeepEqual(got.Choices, want) || got.Plain != "Switch: /engine one" {
		t.Errorf("Run() = %v and replied %+v; want nil, the one choice %+v and the plain line %q", err, got, want, "Switch: /engine one")
	}
}

// Pipeline: A reply that fails leaves the command's message unaccepted.
func TestAReplyThatFailsIsTheErrorOfTheCommand(t *testing.T) {
	t.Parallel()
	failed := errors.New("reply failed")
	for _, c := range []struct {
		name  string
		words []string
	}{
		{name: "the_menu"},
		{name: "the_engine_the_core_runs_on", words: []string{"three"}},
		{name: "a_switch", words: []string{"two"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asked []string
			cmd := enginecommand.New("three", []string{"one", "two", "three"}, func(_ context.Context, requestID, engine string) error {
				asked = append(asked, requestID+" "+engine)
				return nil
			})

			err := cmd.Run(t.Context(), command.Call{ID: "example:7", Words: c.words, Reply: func(context.Context, command.Reply) error {
				return failed
			}})

			if !errors.Is(err, failed) || len(asked) != 0 {
				t.Errorf("Run(%q) with a failing reply = %v and asked %q; want %v and no switch", c.words, err, asked, failed)
			}
		})
	}
}

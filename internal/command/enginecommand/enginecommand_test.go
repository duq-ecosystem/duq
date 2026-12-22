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
	err := c.Run(ctx, command.Call{ID: "example:7", Words: words, Reply: func(_ context.Context, r command.Reply) {
		replies = append(replies, r)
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
			name:  "Pipeline_The_engine_the_core_runs_on_is_asked_of_the_node",
			words: []string{"three"},
			want: []command.Reply{{Text: "Switching the engine to three."}, {
				Text:    "Engine: three",
				Choices: []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}},
				Plain:   "Switch: /engine one, /engine two",
			}},
			asked: []string{"example:7 three"},
		},
		{
			name:  "Pipeline_A_switch_to_the_engine_the_core_runs_on_that_fails_is_told",
			words: []string{"three"},
			err:   errors.New("boom"),
			want:  texts("Switching the engine to three.", "Engine not switched: boom"),
			asked: []string{"example:7 three"},
		},
		{
			name:  "Pipeline_The_nodes_error_of_a_switch_is_told_to_the_owner",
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

func TestPipelineASwitchCutShortByTheEndOfTheCoreSaysNothingMore(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())

	got, err := run(ctx, func(ctx context.Context, _, _ string) error {
		cancel()
		return ctx.Err()
	}, "two")

	want := []command.Reply{{Text: "Switching the engine to two."}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Run(two) = %v and replied %+v; want nil and %+v, the answer left to the core that starts", err, got, want)
	}
}

func TestPipelineTheEngineCommandAnswersACallRunAgainWithTheEngineAndTheChoices(t *testing.T) {
	t.Parallel()
	asked := false
	c := enginecommand.New("three", []string{"one", "two", "three"}, func(context.Context, string, string) error {
		asked = true
		return nil
	})
	var got []command.Reply

	err := c.Run(t.Context(), command.Call{
		ID: "example:7", Words: []string{"three"}, Again: true, Reply: func(_ context.Context, r command.Reply) { got = append(got, r) },
	})

	want := []command.Reply{{
		Text:    "Engine: three",
		Choices: []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}},
		Plain:   "Switch: /engine one, /engine two",
	}}
	if err != nil || asked || !reflect.DeepEqual(got, want) {
		t.Errorf("Run(three, again) = %v, replied %+v and asked the switch: %t; want nil, %+v and no switch", err, got, asked, want)
	}
}

func TestPipelineTheEngineCommandDoesNotSeeALaterChangeOfTheNamesItWasGiven(t *testing.T) {
	t.Parallel()
	names := []string{"one", "three"}
	c := enginecommand.New("three", names, nil)
	names[0] = "changed"
	var got command.Reply

	err := c.Run(t.Context(), command.Call{Reply: func(_ context.Context, r command.Reply) { got = r }})

	if want := []command.Choice{{Argument: "one", Label: "one"}}; err != nil || !reflect.DeepEqual(got.Choices, want) || got.Plain != "Switch: /engine one" {
		t.Errorf("Run() = %v and replied %+v; want nil, the one choice %+v and the plain line %q", err, got, want, "Switch: /engine one")
	}
}

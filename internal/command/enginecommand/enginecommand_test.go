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
	return runAgain(ctx, false, switchTo, words...)
}

// runAgain is run with call.Again set to again.
func runAgain(ctx context.Context, again bool, switchTo func(context.Context, string, string) error, words ...string) ([]command.Reply, error) {
	var replies []command.Reply
	c := enginecommand.New(enginecommand.NewEngines("three", []string{"one", "two", "three"}, switchTo))
	err := c.Run(ctx, command.Call{ID: "example:7", Words: words, Again: again, Reply: func(_ context.Context, r command.Reply) {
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
	menu := []command.Reply{{
		Text:    "Engine: three",
		Choices: []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}},
		Plain:   "Switch: /engine one, /engine two",
	}}
	for _, c := range []struct {
		name    string
		words   []string
		again   bool
		err     error
		want    []command.Reply
		wantErr string
		asked   []string
	}{
		{
			// Pipeline: The choices are the registered adapters without the running one.
			name: "the_menu_offers_every_other_engine",
			want: menu,
		},
		{
			name:  "Pipeline_The_engine_the_core_runs_on_is_answered_without_the_node",
			words: []string{"three"},
			err:   errors.New("boom"),
			want:  menu,
		},
		{
			name:  "a_switch_run_again_on_the_target_engine_answers_with_the_menu",
			words: []string{"three"},
			again: true,
			err:   errors.New("boom"),
			want:  menu,
		},
		{
			// Pipeline: The node's error is told.
			// Pipeline: The switch is asked with the identifier of its message.
			name:    "Pipeline_The_nodes_error_of_a_switch_is_told_to_the_owner",
			words:   []string{"two"},
			err:     errors.New("boom"),
			want:    texts("Switching the engine to two."),
			wantErr: "the engine was not switched: boom",
			asked:   []string{"example:7 two"},
		},
		{
			// Pipeline: A switch that did not restart the core is told.
			name:    "a_switch_that_did_not_restart_the_core_is_told",
			words:   []string{"two"},
			want:    texts("Switching the engine to two."),
			wantErr: "the engine was not switched: the stack was not started again",
			asked:   []string{"example:7 two"},
		},
		{
			name:    "Pipeline_A_repeated_switch_on_the_old_engine_does_not_ask_the_node_again",
			words:   []string{"two"},
			again:   true,
			err:     errors.New("boom"),
			wantErr: "the engine was not switched: Duq was started again and runs on three",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asked []string

			got, err := runAgain(t.Context(), c.again, func(_ context.Context, requestID, engine string) error {
				asked = append(asked, requestID+" "+engine)
				return c.err
			}, c.words...)

			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if gotErr != c.wantErr || !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(asked, c.asked) {
				t.Errorf("Run(%q, again=%t) = %q, replied %+v and asked %q; want %q, %+v and %q",
					c.words, c.again, gotErr, got, asked, c.wantErr, c.want, c.asked)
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

func TestPipelineTheEngineCommandDoesNotSeeALaterChangeOfTheNamesItWasGiven(t *testing.T) {
	t.Parallel()
	names := []string{"one", "three"}
	c := enginecommand.New(enginecommand.NewEngines("three", names, nil))
	names[0] = "changed"
	var got command.Reply

	err := c.Run(t.Context(), command.Call{Reply: func(_ context.Context, r command.Reply) { got = r }})

	if want := []command.Choice{{Argument: "one", Label: "one"}}; err != nil || !reflect.DeepEqual(got.Choices, want) || got.Plain != "Switch: /engine one" {
		t.Errorf("Run() = %v and replied %+v; want nil, the one choice %+v and the plain line %q", err, got, want, "Switch: /engine one")
	}
}

package enginecommand_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
)

// switching returns the engine command of a core on three, among one, two and three, whose switch returns err, and
// the switches it was asked for, each as its request identifier and its engine.
func switching(err error) (command.Command, *[][2]string) {
	asked := &[][2]string{}
	return enginecommand.New("three", []string{"one", "two", "three"},
		func(_ context.Context, requestID, engine string) error {
			*asked = append(*asked, [2]string{requestID, engine})
			return err
		}), asked
}

// replies records the replies of the calls of a command.
type replies struct {
	sent []command.Reply
}

// call returns the call example:7 of the command with the words, whose replies r records.
func (r *replies) call(words ...string) command.Call {
	return command.Call{ID: "example:7", Words: words, Reply: func(_ context.Context, reply command.Reply) error {
		r.sent = append(r.sent, reply)
		return nil
	}}
}

// Texts returns the texts of the replies, in order.
func (r *replies) Texts() []string {
	out := make([]string, 0, len(r.sent))
	for _, reply := range r.sent {
		out = append(out, reply.Text)
	}
	return out
}

func TestTheMenuOffersEveryOtherEngine(t *testing.T) {
	t.Parallel()
	c, asked := switching(nil)
	r := &replies{}

	if err := c.Run(t.Context(), r.call()); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []command.Reply{{
		Text:    "Engine: three",
		Choices: []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}},
		Plain:   "Switch: /engine one, /engine two",
	}}
	if !reflect.DeepEqual(r.sent, want) {
		t.Errorf("Run() replied %+v, want %+v", r.sent, want)
	}
	if len(*asked) != 0 {
		t.Errorf("Run() asked for the switches %q, want none", *asked)
	}
}

func TestTheEngineTheCoreRunsOnIsAnsweredWithoutTheNode(t *testing.T) {
	t.Parallel()
	c, asked := switching(nil)
	r := &replies{}

	if err := c.Run(t.Context(), r.call("three")); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	if got, want := r.Texts(), []string{"Engine: three"}; !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
	if len(*asked) != 0 {
		t.Errorf("Run() asked for the switches %q, want none", *asked)
	}
}

func TestTheNodesErrorIsTold(t *testing.T) {
	t.Parallel()
	c, asked := switching(errors.New("boom"))
	r := &replies{}

	if err := c.Run(t.Context(), r.call("two")); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []string{"Switching the engine to two.", "Engine not switched: boom"}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
	if want := [][2]string{{"example:7", "two"}}; !slices.Equal(*asked, want) {
		t.Errorf("Run() asked for the switches %q, want %q", *asked, want)
	}
}

func TestASwitchThatDidNotRestartTheCoreIsTold(t *testing.T) {
	t.Parallel()
	c, _ := switching(nil)
	r := &replies{}

	if err := c.Run(t.Context(), r.call("two")); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []string{"Switching the engine to two.", "Engine not switched: the stack was not started again."}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
}

func TestASwitchCutShortByTheEndOfTheCoreFails(t *testing.T) {
	t.Parallel()
	asked := make(chan struct{})
	c := enginecommand.New("three", []string{"one", "two", "three"},
		func(ctx context.Context, _, _ string) error {
			close(asked)
			<-ctx.Done()
			return ctx.Err()
		})
	r := &replies{}
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)

	go func() { ran <- c.Run(ctx, r.call("two")) }()
	<-asked
	cancel()

	if err := <-ran; !errors.Is(err, context.Canceled) {
		t.Errorf("Run() returned %v, want %v, which leaves the message unconfirmed", err, context.Canceled)
	}
	if got, want := r.Texts(), []string{"Switching the engine to two."}; !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
}

func TestPipelineTheEngineCommandDoesNotSeeALaterChangeOfTheNamesItWasGiven(t *testing.T) {
	t.Parallel()
	names := []string{"one", "two", "three"}
	c := enginecommand.New("three", names, func(context.Context, string, string) error { return nil })
	names[0] = "changed"
	r := &replies{}

	if err := c.Run(t.Context(), r.call()); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}}
	if len(r.sent) != 1 || !reflect.DeepEqual(r.sent[0].Choices, want) {
		t.Errorf("Run() replied %+v, want the choices %+v", r.sent, want)
	}
}

package agent

import (
	"errors"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/commandtest"
)

// Pipeline: The start shows the commands of the core in a channel with a menu.
func TestPipelineTheStartShowsTheCommandsOfTheCoreInAChannelWithAMenu(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("example")
	p := parts(t, ch.Menu())
	p.Commands = []command.Command{commandtest.New("probe", command.Reply{}, nil), commandtest.New("engine", command.Reply{}, nil)}

	started(t, p)

	want := []channel.Command{{Name: "probe", Description: "the command probe"}, {Name: "engine", Description: "the command engine"}}
	if got := ch.Offered(); !slices.Equal(got, want) {
		t.Errorf("the channel offers the commands %+v; want %+v, the commands of the agent in their order", got, want)
	}
}

// Pipeline: A menu the platform does not take stops the start.
func TestPipelineAMenuThePlatformDoesNotTakeStopsTheStart(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("example")
	p := parts(t, ch.Menu())
	failure := errors.New("the platform refuses the commands")
	ch.Fail(failure)
	a, err := New(p)
	if err != nil {
		t.Fatal(err)
	}

	err = a.Start(t.Context())

	if want := "the menu of the channel example: the platform refuses the commands"; !errors.Is(err, failure) || err.Error() != want {
		t.Errorf("Start = %v; want %s", err, want)
	}
}

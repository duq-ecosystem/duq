// Package enginecommand is the command of the core that shows the engine the core runs on and switches it.
package enginecommand

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/command"
)

// name is the name of the command.
const name = "engine"

// Engines is the engine the core runs on, the engines there are, and the switch to another.
type Engines struct {
	current  string
	names    []string
	switchTo func(ctx context.Context, requestID, engine string) error
}

// NewEngines returns the engine actions for current, among names, switching via switchTo.
func NewEngines(current string, names []string, switchTo func(ctx context.Context, requestID, engine string) error) *Engines {
	return &Engines{current: current, names: slices.Clone(names), switchTo: switchTo}
}

// Current returns the engine the core runs on and the available engine names.
func (e *Engines) Current() (string, []string) {
	return e.current, slices.Clone(e.names)
}

// Switch asks the node to switch the core to engine.
func (e *Engines) Switch(ctx context.Context, requestID, engine string) error {
	return e.switchTo(ctx, requestID, engine)
}

// Command is the command of the core that shows the engine and switches it.
type Command struct {
	engines *Engines
}

// New returns the command of the core over engines.
func New(engines *Engines) *Command {
	return &Command{engines: engines}
}

var _ command.Command = (*Command)(nil)

// Name returns the name of the command, engine.
func (*Command) Name() string { return name }

// Description returns what the command does.
func (*Command) Description() string { return "Show the engine I run on, or switch it" }

// Run switches to the engine of the one word of the call when it is another than the core runs on, and otherwise
// shows the menu. What engine the core runs on, the core knows itself: the node is asked for a switch only. So the
// core that starts after a switch, which runs the call of the switch again, answers it with the menu. A call that was
// already begun before a restart and still names another engine does not ask the node again.
func (c *Command) Run(ctx context.Context, call command.Call) error {
	current, _ := c.engines.Current()
	if len(call.Words) == 1 && call.Words[0] != current {
		if call.Again {
			return fmt.Errorf("the engine was not switched: Duq was started again and runs on %s", current)
		}
		return c.switchEngine(ctx, call, call.Words[0])
	}
	call.Reply(ctx, c.menu())
	return nil
}

// switchEngine asks for the switch to the engine, another than the core runs on, at the request of the call. A switch
// that succeeded ends the core; a core that still runs after one was not started again on the engine, and its error is
// returned so the application tells the owner and notes the failure to the model.
func (c *Command) switchEngine(ctx context.Context, call command.Call, engine string) error {
	tell(ctx, call, "Switching the engine to "+engine+".")
	err := c.engines.Switch(ctx, call.ID, engine)
	if ctx.Err() != nil {
		// The core is stopping, as the switch stops it: the core that starts on the engine runs the call again.
		return nil //nolint:nilerr // The core is stopping for the switch; the next core answers the call.
	}
	if err != nil {
		return fmt.Errorf("the engine was not switched: %w", err)
	}
	return errors.New("the engine was not switched: the stack was not started again")
}

// menu is the engine the core runs on, with a choice for every other engine, and the command of every other engine
// for a channel without choices.
func (c *Command) menu() command.Reply {
	current, names := c.engines.Current()
	menu := command.Reply{Text: "Engine: " + current}
	var commands []string
	for _, engine := range names {
		if engine != current {
			menu.Choices = append(menu.Choices, command.Choice{Argument: engine, Label: engine})
			commands = append(commands, "/"+name+" "+engine)
		}
	}
	menu.Plain = "Switch: " + strings.Join(commands, ", ")
	return menu
}

// tell replies the text to the call.
func tell(ctx context.Context, call command.Call, text string) {
	call.Reply(ctx, command.Reply{Text: text})
}

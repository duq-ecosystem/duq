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

// Command is the engine the core runs on, the engines there are, and the switch to another.
type Command struct {
	current  string
	names    []string
	switchTo func(ctx context.Context, requestID, engine string) error
}

// New returns the command of the core that runs on the engine current, among the engines names, and switches to
// another by switchTo.
func New(current string, names []string, switchTo func(ctx context.Context, requestID, engine string) error) *Command {
	return &Command{current: current, names: slices.Clone(names), switchTo: switchTo}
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
	if len(call.Words) == 1 && call.Words[0] != c.current {
		if call.Again {
			return fmt.Errorf("the engine was not switched: Duq was started again and runs on %s", c.current)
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
	err := c.switchTo(ctx, call.ID, engine)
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
	menu := command.Reply{Text: "Engine: " + c.current}
	var commands []string
	for _, engine := range c.names {
		if engine != c.current {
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

// Package enginecommand is the command of the core that shows the engine the core runs on and switches it.
package enginecommand

import (
	"context"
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

var (
	_ command.Command = (*Command)(nil)
	_ command.Resumer = (*Command)(nil)
)

// Name returns the name of the command, engine.
func (*Command) Name() string { return name }

// Run switches to the engine of the one word of the call, and otherwise shows the menu.
func (c *Command) Run(ctx context.Context, call command.Call) error {
	if len(call.Words) == 1 {
		return c.switchEngine(ctx, call, call.Words[0])
	}
	call.Reply(ctx, c.menu())
	return nil
}

// Resume answers a call the end of the core cut short, a switch among them, with the menu: the engine the core
// that started runs on.
func (c *Command) Resume(ctx context.Context, call command.Call) error {
	call.Reply(ctx, c.menu())
	return nil
}

// switchEngine switches to the engine at the request of the call, and tells how it went.
func (c *Command) switchEngine(ctx context.Context, call command.Call, engine string) error {
	if engine == c.current {
		tell(ctx, call, "Engine: "+engine)
		return nil
	}
	tell(ctx, call, "Switching the engine to "+engine+".")
	why := "the stack was not started again."
	if err := c.switchTo(ctx, call.ID, engine); err != nil {
		why = err.Error()
	}
	if ctx.Err() == nil {
		// Otherwise the core is stopping, as the switch stops it: the core that starts on the engine resumes the call.
		tell(ctx, call, "Engine not switched: "+why)
	}
	return nil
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

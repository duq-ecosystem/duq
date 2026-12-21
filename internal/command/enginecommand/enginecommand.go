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

var _ command.Command = (*Command)(nil)

// Name returns the name of the command, engine.
func (*Command) Name() string { return name }

// Run switches to the engine of the one word of the call, and otherwise shows the menu.
func (c *Command) Run(ctx context.Context, call command.Call) error {
	if len(call.Words) == 1 {
		return c.switchEngine(ctx, call, call.Words[0])
	}
	return call.Reply(ctx, c.menu())
}

// switchEngine switches to the engine at the request of the call, and tells how it went.
func (c *Command) switchEngine(ctx context.Context, call command.Call, engine string) error {
	if engine == c.current {
		return tell(ctx, call, "Engine: "+engine)
	}
	if err := tell(ctx, call, "Switching the engine to "+engine+"."); err != nil {
		return err
	}
	err := c.switchTo(ctx, call.ID, engine)
	if ctx.Err() != nil {
		// The core is stopping, as the switch stops it: the message stays unconfirmed, and the platform delivers it
		// again to the core that starts on the engine.
		return ctx.Err()
	}
	if err != nil {
		return tell(ctx, call, "Engine not switched: "+err.Error())
	}
	return tell(ctx, call, "Engine not switched: the stack was not started again.")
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
func tell(ctx context.Context, call command.Call, text string) error {
	return call.Reply(ctx, command.Reply{Text: text})
}

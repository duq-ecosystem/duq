package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// engineCommand is the name of the command of the core that shows and switches the engine.
const engineCommand = "engine"

// engineChoice begins the identifier of the choice of an engine, followed by the engine's name.
const engineChoice = "engine:"

// Engines is the engine the core runs on, the engines there are, and the switch to another.
type Engines struct {
	Current string
	Names   []string
	Switch  func(ctx context.Context, requestID, engine string) error
}

// others returns the names of the engines but the current one, in their order.
func (e Engines) others() []string {
	var out []string
	for _, name := range e.Names {
		if name != e.Current {
			out = append(out, name)
		}
	}
	return out
}

// choose answers the press m on a choice in ch: a press of the owner, byOwner, on the choice of an engine switches to
// that engine; any other press is ignored.
func (a *Agent) choose(ctx context.Context, ch channel.Channel, m channel.Inbound, byOwner bool) error {
	name, isEngine := strings.CutPrefix(m.Choice.ID, engineChoice)
	if !byOwner || !isEngine {
		return nil
	}
	return a.switchEngine(ctx, ch, m, name)
}

// answerEngine answers the engine command m of the owner in ch: with exactly one word after the command it switches
// to the engine of that name, otherwise it shows the menu.
func (a *Agent) answerEngine(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	if words := strings.Fields(m.Text); len(words) == 2 {
		return a.switchEngine(ctx, ch, m, words[1])
	}
	return a.menu(ctx, ch, m)
}

// switchEngine switches to the engine name at the request of the message m of the owner in ch, and tells the address
// of m how it went.
func (a *Agent) switchEngine(ctx context.Context, ch channel.Channel, m channel.Inbound, name string) error {
	if name == a.engines.Current {
		return a.tell(ctx, ch, m, "Engine: "+name)
	}
	if err := a.tell(ctx, ch, m, "Switching the engine to "+name+"."); err != nil {
		return err
	}
	err := a.engines.Switch(ctx, ch.Name()+":"+m.ID, name)
	if ctx.Err() != nil {
		// The core is stopping, as the switch stops it: the message stays unconfirmed, and the platform delivers it
		// again to the core that starts on the engine.
		return ctx.Err()
	}
	if err != nil {
		return a.tell(ctx, ch, m, "Engine not switched: "+err.Error())
	}
	return a.tell(ctx, ch, m, "Engine not switched: the stack was not started again.")
}

// tell sends text to the address of the message m of ch.
func (a *Agent) tell(ctx context.Context, ch channel.Channel, m channel.Inbound, text string) error {
	if err := ch.Send(ctx, m.Address, text); err != nil {
		return fmt.Errorf("message %s:%s: send %q: %w", ch.Name(), m.ID, text, err)
	}
	return nil
}

// menu sends to the address of m the engine the core runs on, and in a channel with choices a button for every other
// engine, in any other channel the command of every other engine.
func (a *Agent) menu(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	text := "Engine: " + a.engines.Current
	others := a.engines.others()
	var err error
	if choices, ok := ch.(channel.Choices); ok {
		buttons := make([]channel.Choice, 0, len(others))
		for _, name := range others {
			buttons = append(buttons, channel.Choice{ID: engineChoice + name, Label: name})
		}
		err = choices.SendChoices(ctx, m.Address, text, buttons)
	} else {
		commands := make([]string, 0, len(others))
		for _, name := range others {
			commands = append(commands, "/"+engineCommand+" "+name)
		}
		err = ch.Send(ctx, m.Address, text+"\nSwitch: "+strings.Join(commands, ", "))
	}
	if err != nil {
		return fmt.Errorf("message %s:%s: send the engine: %w", ch.Name(), m.ID, err)
	}
	return nil
}

// Package command is the port of the commands of the core: inputs of the owner that the core answers itself, past
// the journal.
package command

import "context"

// Command is an input of the owner that the core answers itself, past the journal.
type Command interface {
	// Name is the name the owner calls the command by, without its slash.
	Name() string
	// Run answers one call of the command.
	Run(ctx context.Context, call Call) error
}

// Call is one call of a command.
type Call struct {
	// ID is "<channel>:<message id>" of the message or the press that called the command.
	ID string
	// Words are the words after the command; of a press on a choice, its argument alone.
	Words []string
	// Reply sends a reply to whoever called the command.
	Reply func(ctx context.Context, r Reply) error
}

// Reply is what a command answers.
type Reply struct {
	Text string
	// Choices are one button each, in a channel with choices.
	Choices []Choice
	// Plain is a line added after Text in a channel without choices; empty adds none.
	Plain string
}

// Choice is a button that calls the command again with its argument.
type Choice struct {
	Argument string
	Label    string
}

// Package command is the port of the commands of the core: what the owner sends that the core answers itself, in
// the order of the journal, which is given no word of it.
package command

import "context"

// Command is what the owner sends that the core answers itself.
type Command interface {
	// Name is the name the owner calls the command by, without its slash.
	Name() string
	// Run answers one call of the command. Its error is the failure of the command, which the application tells the
	// owner and logs.
	Run(ctx context.Context, call Call) error
}

// Resumer is a command that answers a call the end of the core cut short. A command without it is told to the owner
// as not finished.
type Resumer interface {
	// Resume answers the call, which was not run or not run to its end by the core before this one, and has no
	// words: they were kept nowhere. Its error is treated as an error of Run.
	Resume(ctx context.Context, call Call) error
}

// Call is one call of a command.
type Call struct {
	// ID is "<channel>:<message id>" of the message or the press that called the command.
	ID string
	// Words are the words after the command; of a press on a choice, its argument alone; none of a call resumed.
	Words []string
	// Reply sends a reply to whoever called the command.
	Reply func(ctx context.Context, r Reply)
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

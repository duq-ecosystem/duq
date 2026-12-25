// Package command is the port of the commands of the core: what the owner sends that the core answers itself, in
// the order of the journal, which keeps the call.
package command

import "context"

// Command is what the owner sends that the core answers itself.
type Command interface {
	// Name is the name the owner calls the command by, without its slash.
	Name() string
	// Description says what the command does, in one line: what a channel with a menu of commands shows beside the name.
	Description() string
	// Run answers one call of the command. Its error is the failure of the command, which the application tells the
	// owner and logs. A call the end of the core cut short is run again by the core that starts.
	Run(ctx context.Context, call Call) error
}

// Keeper is a command whose call carries a secret, which the journal must not be given.
type Keeper interface {
	// Keep is given the words of a call before the journal is given anything of it. It keeps the secret among them
	// and returns the words the journal keeps, which Run is called with. Its error fails the handing over of the
	// message: nothing of the call is kept by the journal.
	Keep(ctx context.Context, words []string) ([]string, error)
}

// Redactor is a command a secret of which a message that calls no command may carry.
type Redactor interface {
	// Redact is given the text of the message before the journal is. It keeps the secrets in it and returns the text
	// the journal and the model are given. Its error fails the handing over of the message: nothing of it is kept by
	// the journal.
	Redact(ctx context.Context, text string) (string, error)
}

// Call is one call of a command.
type Call struct {
	// ID is "<channel>:<message id>" of the message or the press that called the command.
	ID string
	// Words are the words after the command; of a press on a choice, its argument alone; of a Keeper, the words its
	// Keep returned.
	Words []string
	// Again is whether this call was already begun before the core stopped.
	Again bool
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

package screen

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// plain asks and answers in lines, for an installer without a terminal: the deployment and the tests.
type plain struct {
	// answers reads the answers, line by line.
	answers *bufio.Reader
	out     io.Writer
	errOut  io.Writer
}

// Plain returns the screen that reads the answers from in, prints to out, and gives a step out and errOut.
func Plain(in io.Reader, out, errOut io.Writer) Screen {
	return &plain{answers: bufio.NewReader(in), out: out, errOut: errOut}
}

// PlainSignIn returns the sign-in that reads the answers from in and prints to out.
func PlainSignIn(in io.Reader, out io.Writer) SignIn {
	return plainSignIn{&plain{answers: bufio.NewReader(in), out: out}}
}

// plainSignIn is the plain screen of a sign-in: the screen's Link, and its own Ask.
type plainSignIn struct {
	*plain
}

// Refused prints the text as a line.
func (p plainSignIn) Refused(_ context.Context, text string) error {
	_, err := fmt.Fprintln(p.out, text)
	return err
}

// Check runs run and prints "Signed in" as a line after a success.
func (p plainSignIn) Check(ctx context.Context, run func(ctx context.Context) error) error {
	return p.Wait(ctx, checking, func(ctx context.Context) (string, error) {
		return signedIn, run(ctx)
	})
}

// Ask asks with the question until a line is not empty.
func (p plainSignIn) Ask(ctx context.Context, question string) (string, error) {
	for {
		answer, err := p.ask(ctx, question+": ")
		if err != nil || answer != "" {
			return answer, err
		}
	}
}

// Header prints nothing.
func (*plain) Header() error { return nil }

// Step runs run on the installer's own output and prints nothing of its own.
func (p *plain) Step(ctx context.Context, _ string, run func(ctx context.Context, stdout, stderr io.Writer) error) error {
	return run(ctx, p.out, p.errOut)
}

// Choose prints the options by number and asks for a number until one names an option.
func (p *plain) Choose(ctx context.Context, question string, options []Option) (string, error) {
	for n, option := range options {
		if _, err := fmt.Fprintf(p.out, "%d) %s\n", n+1, option.Name); err != nil {
			return "", err
		}
	}
	prompt := fmt.Sprintf("%s [1-%d]: ", question, len(options))
	for {
		answer, err := p.ask(ctx, prompt)
		if err != nil {
			return "", err
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			return options[n-1].Name, nil
		}
	}
}

// Ask asks with the question's prompt until check accepts the answer, printing each problem as a line.
func (p *plain) Ask(ctx context.Context, question Question, check Check) (string, error) {
	for {
		answer, err := p.ask(ctx, question.Prompt)
		if err != nil {
			return "", err
		}
		problem, err := check(ctx, answer)
		switch {
		case err != nil:
			return "", err
		case problem == "":
			return answer, nil
		}
		if _, err := fmt.Fprintln(p.out, problem); err != nil {
			return "", err
		}
	}
}

// Link prints the prompt and the link as one line.
func (p *plain) Link(_ context.Context, prompt, link string) error {
	_, err := fmt.Fprintf(p.out, "%s: %s\n", prompt, link)
	return err
}

// Wait runs run and prints the line it returned.
func (p *plain) Wait(ctx context.Context, _ string, run func(ctx context.Context) (string, error)) error {
	line, err := run(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(p.out, line)
	return err
}

// Done prints the title.
func (p *plain) Done(title, _ string) error {
	_, err := fmt.Fprintln(p.out, title)
	return err
}

// ask prints the prompt and returns the next line of the answers without the spaces around it. A cancelled ctx ends
// the wait for the answer: a read of a terminal cannot be cancelled, so the read is left to end with the process.
func (p *plain) ask(ctx context.Context, prompt string) (string, error) {
	if _, err := fmt.Fprint(p.out, prompt); err != nil {
		return "", err
	}
	type answer struct {
		line string
		err  error
	}
	read := make(chan answer, 1)
	go func() {
		line, err := p.answers.ReadString('\n')
		read <- answer{line, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case a := <-read:
		if errors.Is(a.err, io.EOF) && a.line == "" {
			return "", fmt.Errorf("no answer to the question %q", strings.TrimSpace(prompt))
		}
		if a.err != nil && !errors.Is(a.err, io.EOF) {
			return "", a.err
		}
		return strings.TrimSpace(a.line), nil
	}
}

package screen

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/install"
)

// Plain asks and answers in lines, for an installer without a terminal: the deployment and the tests.
type Plain struct {
	// answers reads the answers, line by line, one read at a time; read receives the line of the read under way.
	answers *bufio.Reader
	read    chan answer
	reading bool
	out     io.Writer
	errOut  io.Writer
}

// answer is the outcome of a read of a line of the answers.
type answer struct {
	text string
	err  error
}

// NewPlain returns the screen that reads the answers from in, prints to out, and gives a step out and errOut.
func NewPlain(in io.Reader, out, errOut io.Writer) *Plain {
	return &Plain{answers: bufio.NewReader(in), read: make(chan answer, 1), out: out, errOut: errOut}
}

// plainSignIn is the plain screen of a sign-in: its own Ask, Refused and Check.
type plainSignIn struct {
	*Plain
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
	return p.until(ctx, question+": ", func(_ context.Context, answer string) (string, bool, error) {
		return answer, answer != "", nil
	})
}

// Header prints nothing.
func (*Plain) Header() error { return nil }

// Step runs run on the installer's own output and prints nothing of its own.
func (p *Plain) Step(ctx context.Context, _ string, run func(ctx context.Context, stdout, stderr io.Writer) error) error {
	return run(ctx, p.out, p.errOut)
}

// Choose prints the options by number and asks for a number until one names an option.
func (p *Plain) Choose(ctx context.Context, question string, options []install.Option) (string, error) {
	for n, option := range options {
		if _, err := fmt.Fprintf(p.out, "%d) %s\n", n+1, option.Name); err != nil {
			return "", err
		}
	}
	return p.until(ctx, fmt.Sprintf("%s [1-%d]: ", question, len(options)), func(_ context.Context, answer string) (string, bool, error) {
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			return options[n-1].Name, true, nil
		}
		return "", false, nil
	})
}

// Ask asks with the question's prompt until check accepts the answer, printing each problem as a line.
func (p *Plain) Ask(ctx context.Context, question install.Question, check install.Check) (string, error) {
	return p.until(ctx, question.Prompt, func(ctx context.Context, answer string) (string, bool, error) {
		problem, err := check(ctx, answer)
		if problem == "" {
			return answer, true, err
		}
		return problem, false, err
	})
}

// until asks with the prompt until accept accepts an answer, and returns what accept returned for it. A refusal prints
// the line accept returned with it, when it returned one.
func (p *Plain) until(ctx context.Context, prompt string, accept func(ctx context.Context, answer string) (string, bool, error)) (string, error) {
	for {
		answer, err := p.ask(ctx, prompt)
		if err != nil {
			return "", err
		}
		value, accepted, err := accept(ctx, answer)
		switch {
		case err != nil:
			return "", err
		case accepted:
			return value, nil
		case value != "":
			if _, err := fmt.Fprintln(p.out, value); err != nil {
				return "", err
			}
		}
	}
}

// Pair prints the prompt and the link as one line, then waits as Wait does.
func (p *Plain) Pair(ctx context.Context, prompt, link, title string, run func(ctx context.Context) (string, error)) error {
	if _, err := fmt.Fprintf(p.out, "%s: %s\n", prompt, link); err != nil {
		return err
	}
	return p.Wait(ctx, title, run)
}

// Wait runs run and prints the line it returned.
func (p *Plain) Wait(ctx context.Context, _ string, run func(ctx context.Context) (string, error)) error {
	line, err := run(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(p.out, line)
	return err
}

// Tell prints line as a line.
func (p *Plain) Tell(line string) error {
	_, err := fmt.Fprintln(p.out, line)
	return err
}

// Done prints the title.
func (p *Plain) Done(title, _ string) error {
	_, err := fmt.Fprintln(p.out, title)
	return err
}

// ask prints the prompt and returns the next line of the answers without the spaces around it. A cancelled ctx ends
// the wait for the answer: a read of a terminal cannot be cancelled, so its line goes to the next question.
func (p *Plain) ask(ctx context.Context, prompt string) (string, error) {
	if _, err := fmt.Fprint(p.out, prompt); err != nil {
		return "", err
	}
	if !p.reading {
		p.reading = true
		go func() {
			line, err := p.answers.ReadString('\n')
			p.read <- answer{line, err}
		}()
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case a := <-p.read:
		p.reading = false
		if errors.Is(a.err, io.EOF) && a.text == "" {
			return "", fmt.Errorf("%w %q", install.ErrNoAnswer, strings.TrimSpace(prompt))
		}
		if a.err != nil && !errors.Is(a.err, io.EOF) {
			return "", a.err
		}
		return strings.TrimSpace(a.text), nil
	}
}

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
	// answers reads the answers, line by line.
	answers *bufio.Reader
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
	return &Plain{answers: bufio.NewReader(in), out: out, errOut: errOut}
}

// Steps prints the heading and the numbered steps as lines.
func (p *Plain) Steps(steps []string) error {
	_, err := fmt.Fprint(p.out, numbered(stepsHeading, steps))
	return err
}

// Header prints nothing.
func (*Plain) Header() error { return nil }

// Step runs run on the installer's own output and prints nothing of its own.
func (p *Plain) Step(ctx context.Context, _ string, run func(ctx context.Context, stdout, stderr io.Writer) error) error {
	return run(ctx, p.out, p.errOut)
}

// Choose prints the options by number and asks for the number of one.
func (p *Plain) Choose(ctx context.Context, question string, options []install.Option) (string, error) {
	for n, option := range options {
		if _, err := fmt.Fprintf(p.out, "%d) %s\n", n+1, option.Name); err != nil {
			return "", err
		}
	}
	var name string
	prompt := fmt.Sprintf("%s [1-%d]: ", question, len(options))
	_, err := p.Ask(ctx, install.Question{Prompt: prompt}, func(_ context.Context, answer string) (string, error) {
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			name = options[n-1].Name
			return "", nil
		}
		return fmt.Sprintf("Answer with a number from 1 to %d.", len(options)), nil
	})
	return name, err
}

// Ask asks with the question's prompt until check accepts the answer, printing each problem as a line; an error of
// check ends the question.
func (p *Plain) Ask(ctx context.Context, question install.Question, check install.Check) (string, error) {
	for {
		answer, err := p.ask(ctx, question.Prompt)
		if err != nil {
			return "", err
		}
		problem, err := check(ctx, answer)
		if err != nil {
			return "", err
		}
		if problem == "" {
			return answer, nil
		}
		if _, err := fmt.Fprintln(p.out, problem); err != nil {
			return "", err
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

// Done prints the title.
func (p *Plain) Done(title, _ string) error {
	_, err := fmt.Fprintln(p.out, title)
	return err
}

// ask prints the prompt and returns the next line of the answers without the spaces around it. A cancelled ctx ends
// the wait for the answer and the installer with it: a read of a terminal cannot be cancelled.
func (p *Plain) ask(ctx context.Context, prompt string) (string, error) {
	if _, err := fmt.Fprint(p.out, prompt); err != nil {
		return "", err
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
		if errors.Is(a.err, io.EOF) && a.text == "" {
			return "", fmt.Errorf("%w %q", install.ErrNoAnswer, strings.TrimSpace(prompt))
		}
		if a.err != nil && !errors.Is(a.err, io.EOF) {
			return "", a.err
		}
		return strings.TrimSpace(a.text), nil
	}
}

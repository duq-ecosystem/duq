// This file holds a workaround: the one place of the repository that reads the screen of the Claude CLI, and it reads
// only the token.
//
// "claude setup-token" has no machine-readable mode: "claude setup-token --help" lists no option but --help, and the
// Claude Code documentation (https://code.claude.com/docs/en/authentication#generate-a-long-lived-token) says that the
// token prints to the terminal and is not saved anywhere. So the sign-in runs the CLI on a pseudo-terminal that passes
// the owner's terminal through, the CLI's own screen, and reads the token off the screen the CLI leaves when it exits.
// It reads nothing else and types nothing: the owner reads the CLI's link and types the code into the CLI.
//
// This file is to be reduced to the CLI's own sign-in when the CLI offers a machine-readable one.

package claude

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"

	"github.com/creack/pty"
	"github.com/muesli/cancelreader"
	"github.com/vito/midterm"
	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/engine"
)

var (
	errNoTerminal = errors.New("the Claude sign-in needs a terminal")
	errNoToken    = errors.New("the Claude CLI printed no token")
)

var (
	// tokenText matches a subscription token.
	tokenText = regexp.MustCompile(`sk-ant-oat[0-9]*-[A-Za-z0-9_-]+`)
	// tokenRest matches a row that holds nothing but characters of a token.
	tokenRest = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// Login runs "<CLI> setup-token" on a pseudo-terminal of the size of the owner's terminal that passes it through, reads
// the token off the screen the CLI leaves, and, within the dialogue's check, checks it by one step of the CLI with it
// and keeps it. The CLI's sign-in is a dialogue of its own, so Login needs a terminal.
func Login(ctx context.Context, cfg engine.Config, d engine.Dialogue, t engine.Terminal) error {
	if !term.IsTerminal(int(t.In.Fd())) {
		return errNoTerminal
	}
	cmd, err := command(ctx, cfg, "", "setup-token")
	if err != nil {
		return err
	}
	rows, err := onTerminal(cmd, t.In, t.Out)
	if err != nil {
		return err
	}
	token, ok := printedToken(rows)
	if !ok {
		return errNoToken
	}
	return d.Check(ctx, func(ctx context.Context) error {
		if err := check(ctx, cfg, token); err != nil {
			return err
		}
		return cfg.Credentials.Save(ctx, token)
	})
}

// onTerminal runs cmd on a pseudo-terminal of the size of the terminal in, passes what the owner types there to it
// and what it prints to out, and returns the rows of the screen it leaves. A terminal program draws by moving the
// cursor, so its text is read off a screen, not out of its output.
func onTerminal(cmd *exec.Cmd, in *os.File, out io.Writer) (rows []string, err error) {
	size, err := pty.GetsizeFull(in)
	if err != nil {
		return nil, err
	}
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, term.Restore(int(in.Fd()), state)) }()
	terminal, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, terminal.Close()) }()
	input, err := cancelreader.NewReader(in)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, input.Close()) }()
	typed := make(chan error, 1)
	go func() {
		_, err := io.Copy(terminal, input)
		typed <- err
	}()
	screen := midterm.NewTerminal(int(size.Rows), int(size.Cols))
	// A read of a pseudo-terminal whose program has exited fails with EIO on Linux: that is the end of its output.
	if _, err := io.Copy(io.MultiWriter(out, screen), terminal); !errors.Is(err, syscall.EIO) {
		return nil, errors.Join(err, stopTyping(input, typed), cmd.Process.Kill(), cmd.Wait())
	}
	// What the owner's terminal sends from now on is its next reader's, such as a terminal's late reply to a query of
	// the CLI: the copy stops reading it.
	if err := stopTyping(input, typed); err != nil {
		return nil, err
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	for _, row := range screen.Content {
		rows = append(rows, string(row))
	}
	return rows, nil
}

// stopTyping stops the copy of what the owner types to the CLI and waits for it to end. A write to a pseudo-terminal
// whose program has exited fails with EIO on Linux: what was typed was the exited CLI's.
func stopTyping(input cancelreader.CancelReader, typed <-chan error) error {
	input.Cancel()
	if err := <-typed; !errors.Is(err, cancelreader.ErrCanceled) && !errors.Is(err, syscall.EIO) {
		return err
	}
	return nil
}

// printedToken returns the last subscription token on the rows of a screen: its text and the rows right below that
// hold nothing but more of it, which is how the CLI shows a token on a terminal narrower than the token.
func printedToken(rows []string) (string, bool) {
	for i := len(rows) - 1; i >= 0; i-- {
		token := tokenText.FindString(rows[i])
		if token == "" {
			continue
		}
		for _, row := range rows[i+1:] {
			rest := strings.TrimSpace(row)
			if !tokenRest.MatchString(rest) {
				break
			}
			token += rest
		}
		return token, true
	}
	return "", false
}

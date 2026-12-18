// This file holds a workaround: the one place of the repository that reads the screen of the Claude CLI, and it reads
// only the token.
//
// "claude setup-token" has no machine-readable mode: "claude setup-token --help" lists no option but --help, and the
// Claude Code documentation (https://code.claude.com/docs/en/authentication#generate-a-long-lived-token) says that the
// token prints to the terminal and is not saved anywhere. So the sign-in runs the CLI on a pseudo-terminal that passes
// the owner's terminal through, the CLI's own screen, and reads the token off the screen the CLI leaves when it exits.
// It reads nothing else and types nothing: the owner reads the CLI's link and types the code into the CLI.
// From the moment the token appears on the CLI's screen, the owner's terminal receives only the control sequences of
// the CLI's output, so the token stays out of the terminal's screen and scrollback.
//
// This file is to be reduced to the CLI's own sign-in when the CLI offers a machine-readable one.

package claude

import (
	"bytes"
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
// and what it prints to out until its screen shows a token, and returns the rows of the screen it leaves. A terminal program draws by moving the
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
	if _, err := io.Copy(&untilToken{out: out, screen: screen}, terminal); !errors.Is(err, syscall.EIO) {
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

// untilToken passes the CLI's output to the owner's terminal out and draws it on screen. Once a row of the screen
// holds a token, it passes only the control sequences of the output, which keep the terminal's modes as the CLI sets
// them, and none of its text.
type untilToken struct {
	out    io.Writer
	screen *midterm.Terminal
	// shown is whether a row of the screen has held a token.
	shown bool
	// held is the start of a control sequence cut at the end of the last write.
	held []byte
}

// Write draws p on the screen and passes it, or once the screen has shown a token its control sequences, to out.
func (w *untilToken) Write(p []byte) (int, error) {
	if _, err := w.screen.Write(p); err != nil {
		return 0, err
	}
	if !w.shown {
		w.shown = w.showsToken()
	}
	if !w.shown {
		return w.out.Write(p)
	}
	var sequences []byte
	sequences, w.held = controlSequences(append(w.held, p...))
	if _, err := w.out.Write(sequences); err != nil {
		return 0, err
	}
	return len(p), nil
}

// showsToken returns whether a row of the screen holds a token.
func (w *untilToken) showsToken() bool {
	for _, row := range w.screen.Content {
		if tokenText.MatchString(string(row)) {
			return true
		}
	}
	return false
}

// controlSequences returns the control sequences of output (ECMA-48), without its other bytes, and the start of a
// sequence cut at its end: ESC [ up to its final byte; ESC ], ESC P, ESC X, ESC ^ and ESC _ with their string up to
// BEL or ESC \; any other ESC with its intermediate bytes and its final byte.
func controlSequences(output []byte) (sequences, cut []byte) {
	const esc = 0x1b
	for i := 0; i < len(output); {
		if output[i] != esc {
			i++
			continue
		}
		end := -1
		switch {
		case i+1 == len(output):
		case output[i+1] == '[':
			if j := bytes.IndexFunc(output[i+2:], func(r rune) bool { return r >= 0x40 && r <= 0x7e }); j >= 0 {
				end = i + 2 + j + 1
			}
		case bytes.IndexByte([]byte("]PX^_"), output[i+1]) >= 0:
			end = oscEnd(output, i+2)
		default:
			if j := bytes.IndexFunc(output[i+1:], func(r rune) bool { return r < 0x20 || r > 0x2f }); j >= 0 {
				end = i + 1 + j + 1
			}
		}
		if end < 0 {
			return sequences, output[i:]
		}
		sequences = append(sequences, output[i:end]...)
		i = end
	}
	return sequences, nil
}

// oscEnd returns the index after the BEL or ESC \ that ends the control string whose text starts at start, or -1 when
// output does not hold it.
func oscEnd(output []byte, start int) int {
	end := -1
	if j := bytes.IndexByte(output[start:], '\a'); j >= 0 {
		end = start + j + 1
	}
	if j := bytes.Index(output[start:], []byte("\x1b\\")); j >= 0 && (end < 0 || start+j+2 < end) {
		end = start + j + 2
	}
	return end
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

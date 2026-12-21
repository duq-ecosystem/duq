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

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

var (
	errNoTerminal = errors.New("the Claude sign-in needs a terminal")
	errNoToken    = errors.New("the Claude CLI printed no token")
)

// tokenStart is the beginning of every subscription token.
const tokenStart = "sk-ant-"

// runeClass is the class of the characters of a subscription token.
const runeClass = `[A-Za-z0-9_-]`

var (
	// tokenText matches a whole subscription token.
	tokenText = regexp.MustCompile(`^` + tokenStart + `oat[0-9]*-` + runeClass + `+$`)
	// tokenRest matches a text that holds nothing but characters of a token.
	tokenRest = regexp.MustCompile(`^` + runeClass + `+$`)
)

// Login runs "<CLI> setup-token" on a pseudo-terminal of the size of the owner's terminal that passes it through, reads
// the token off the CLI's screen while it runs, and, within the dialogue's check, checks it by one step of the CLI with it
// and keeps it. The CLI's sign-in is a dialogue of its own, so Login needs a terminal.
func Login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue, t adapter.Terminal) error {
	if !term.IsTerminal(int(t.In.Fd())) {
		return errNoTerminal
	}
	cmd, err := command(ctx, cfg, "", "setup-token")
	if err != nil {
		return err
	}
	token, shown, err := onTerminal(cmd, t.In, t.Out)
	if err != nil {
		return err
	}
	if !shown {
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
// and what it prints to out until its screen shows the beginning of a token, and returns the last whole token its
// screen showed and whether it showed one. A terminal program draws by moving the cursor, so its text is read off a
// screen, not out of its output. Every return after cmd started kills cmd and waits for it.
func onTerminal(cmd *exec.Cmd, in *os.File, out io.Writer) (token string, shown bool, err error) {
	size, err := pty.GetsizeFull(in)
	if err != nil {
		return "", false, err
	}
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return "", false, err
	}
	defer func() { err = errors.Join(err, term.Restore(int(in.Fd()), state)) }()
	input, err := cancelreader.NewReader(in)
	if err != nil {
		return "", false, err
	}
	defer func() { err = errors.Join(err, input.Close()) }()
	terminal, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return "", false, err
	}
	defer func() { err = errors.Join(err, terminal.Close()) }()
	defer func() {
		if killed := cmd.Process.Kill(); !errors.Is(killed, os.ErrProcessDone) {
			err = errors.Join(err, killed)
		}
		err = errors.Join(err, cmd.Wait())
	}()
	typed := make(chan error, 1)
	go func() {
		_, err := io.Copy(terminal, input)
		typed <- err
	}()
	screen := midterm.NewTerminal(int(size.Rows), int(size.Cols))
	drawn := &untilToken{out: out, screen: screen}
	_, copied := io.Copy(drawn, terminal)
	// A read of a pseudo-terminal whose program has exited fails with EIO on Linux: that is the end of its output.
	if errors.Is(copied, syscall.EIO) {
		copied = nil
	}
	// What the owner's terminal sends from now on is its next reader's, such as a terminal's late reply to a query of
	// the CLI: the copy stops reading it.
	if err := errors.Join(copied, stopTyping(input, typed)); err != nil {
		return "", false, err
	}
	return drawn.token, drawn.token != "", nil
}

// untilToken passes the CLI's output to the owner's terminal out and draws it on screen. Once the screen holds the
// beginning of a token, it passes only the control sequences of the output, which keep the terminal's modes as the CLI
// sets them, and none of its text. It keeps the last whole token the screen shows.
type untilToken struct {
	out    io.Writer
	screen *midterm.Terminal
	// shown is whether the screen has held the beginning of a token.
	shown bool
	// held is the start of a control sequence cut at the end of the last write.
	held []byte
	// token is the last whole token the screen has shown.
	token string
}

// Write draws p on the screen and passes it, or once the screen has shown the beginning of a token its control
// sequences, to out.
func (w *untilToken) Write(p []byte) (int, error) {
	if _, err := w.screen.Write(p); err != nil {
		return 0, err
	}
	rows := make([]string, 0, len(w.screen.Content))
	for _, row := range w.screen.Content {
		rows = append(rows, string(row))
	}
	if !w.shown {
		w.shown = strings.Contains(strings.Join(rows, ""), tokenStart)
	}
	if token, ok := printedToken(rows); ok {
		w.token = token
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

// printedToken returns the last subscription token on the rows of a screen. The CLI wraps its text, the token
// included, at the screen's width, even inside the token's beginning: the token starts at the last tokenStart of the
// rows joined end to end, runs over each row it fills to the end, and goes on into the row below while its beginning
// is not whole yet or that row holds nothing but more of it.
func printedToken(rows []string) (string, bool) {
	screen := make([][]rune, 0, len(rows))
	for _, row := range rows {
		screen = append(screen, []rune(row))
	}
	row, col, ok := lastStart(screen)
	if !ok {
		return "", false
	}
	var token []rune
	for row < len(screen) {
		for col < len(screen[row]) && tokenRest.MatchString(string(screen[row][col])) {
			token = append(token, screen[row][col])
			col++
		}
		if col < len(screen[row]) {
			break
		}
		row, col = row+1, 0
		if row < len(screen) && tokenText.MatchString(string(token)) &&
			!tokenRest.MatchString(strings.TrimSpace(string(screen[row]))) {
			break
		}
	}
	if !tokenText.MatchString(string(token)) {
		return "", false
	}
	return string(token), true
}

// lastStart returns the row and column of the last tokenStart on the screen, read row after row as one text.
func lastStart(screen [][]rune) (row, col int, ok bool) {
	var text []rune
	for _, r := range screen {
		text = append(text, r...)
	}
	start := []rune(tokenStart)
	for at := len(text) - len(start); at >= 0; at-- {
		if string(text[at:at+len(start)]) != tokenStart {
			continue
		}
		for row = 0; at >= len(screen[row]); row++ {
			at -= len(screen[row])
		}
		return row, at, true
	}
	return 0, 0, false
}

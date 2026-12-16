package claude

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"

	"github.com/creack/pty"
	"github.com/vito/midterm"
	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// What the sign-in shows and asks on Duq's screen.
const (
	linkPrompt   = "Open this link to sign in to Claude"
	codeQuestion = "Paste the code from the page"
	signingIn    = "Signing in to Claude"
	signedIn     = "Signed in to Claude"
)

var (
	errNoLink      = errors.New("the Claude CLI showed no link")
	errCodeRefused = errors.New("the Claude CLI refused the code")
)

// hyperlinkSequence matches an OSC 8 hyperlink with a target: ESC ] 8 ; parameters ; target, ended by BEL or by
// ESC \.
var hyperlinkSequence = regexp.MustCompile("\x1b\\]8;[^;\x07\x1b]*;([^\x07\x1b]+)(?:\x07|\x1b\\\\)")

// refusalMark is what the CLI writes before the text of a code it refuses.
const refusalMark = "OAuth error: "

// Login runs "<CLI> setup-token" on a pseudo-terminal of its own of the size of the owner's terminal, which the owner
// does not see. It shows the link of the CLI's hyperlink on stdio.Screen, asks there for the code the page of the link
// gives, and types it to the CLI. While the screen shows that it waits, it reads the token off the screen the CLI
// leaves, checks it by one step of the CLI with it, and keeps it. A code the CLI refuses ends the sign-in with the
// CLI's text. The size is the owner's terminal's, so Login needs a terminal.
func Login(ctx context.Context, cfg engine.Config, stdio engine.Stdio) (err error) {
	in, ok := stdio.In.(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) {
		return errNoTerminal
	}
	size, err := pty.GetsizeFull(in)
	if err != nil {
		return err
	}
	cmd, err := command(ctx, cfg, "", "setup-token")
	if err != nil {
		return err
	}
	s, err := startSignIn(cmd, size)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	link, err := s.link(ctx)
	if err != nil {
		return err
	}
	if err := stdio.Screen.Link(linkPrompt, link); err != nil {
		return err
	}
	code, err := stdio.Screen.Code(ctx, codeQuestion)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(s.terminal, code+"\r"); err != nil {
		return err
	}
	return stdio.Screen.Wait(ctx, signingIn, func(ctx context.Context) (string, error) {
		token, err := s.token(ctx)
		if err != nil {
			return "", err
		}
		if err := check(ctx, cfg, token); err != nil {
			return "", err
		}
		return signedIn, cfg.Credentials.Save(ctx, token)
	})
}

// signIn is a run of the CLI's sign-in on a pseudo-terminal of its own: what the CLI writes there is kept as written
// and as the screen it draws. A terminal program draws by moving the cursor, so its text is read off a screen.
type signIn struct {
	cmd      *exec.Cmd
	terminal *os.File

	mu      sync.Mutex
	written bytes.Buffer
	screen  *midterm.Terminal

	// changed is signalled after each write of the CLI; ended is closed when its output has ended, and copyErr is then
	// the error of the copy, if any.
	changed chan struct{}
	ended   chan struct{}
	copyErr error
	// exited says that the CLI's exit has been waited for.
	exited bool
}

// startSignIn starts cmd on a new pseudo-terminal of size and starts keeping what it writes.
func startSignIn(cmd *exec.Cmd, size *pty.Winsize) (*signIn, error) {
	terminal, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return nil, err
	}
	s := &signIn{
		cmd:      cmd,
		terminal: terminal,
		screen:   midterm.NewTerminal(int(size.Rows), int(size.Cols)),
		changed:  make(chan struct{}, 1),
		ended:    make(chan struct{}),
	}
	go func() {
		defer close(s.ended)
		// A read of a pseudo-terminal whose program has exited fails with EIO on Linux: that is the end of its output.
		if _, err := io.Copy(s, terminal); !errors.Is(err, syscall.EIO) {
			s.copyErr = err
		}
	}()
	return s, nil
}

// Write keeps what the CLI wrote and signals the change.
func (s *signIn) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.written.Write(p)
	if _, err := s.screen.Write(p); err != nil {
		return 0, err
	}
	select {
	case s.changed <- struct{}{}:
	default:
	}
	return len(p), nil
}

// wait waits until done holds for what the CLI has written and the rows of its screen, or its output has ended, and
// reports whether done holds.
func (s *signIn) wait(ctx context.Context, done func(written []byte, rows []string) bool) (bool, error) {
	for {
		select {
		case <-s.ended:
			return s.holds(done), s.copyErr
		default:
		}
		if s.holds(done) {
			return true, nil
		}
		select {
		case <-s.changed:
		case <-s.ended:
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
}

func (s *signIn) holds(done func(written []byte, rows []string) bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return done(s.written.Bytes(), s.rows())
}

// rows returns the rows of the screen; the caller holds the lock.
func (s *signIn) rows() []string {
	rows := make([]string, 0, len(s.screen.Content))
	for _, row := range s.screen.Content {
		rows = append(rows, string(row))
	}
	return rows
}

// link waits for the CLI's hyperlink and returns its target.
func (s *signIn) link(ctx context.Context) (string, error) {
	var link string
	shown, err := s.wait(ctx, func(written []byte, _ []string) bool {
		var ok bool
		link, ok = hyperlink(written)
		return ok
	})
	switch {
	case err != nil:
		return "", err
	case !shown:
		return "", errors.Join(errNoLink, s.exit())
	}
	return link, nil
}

// token waits for the outcome of the code: the token on the screen the CLI leaves when it exits, or the CLI's refusal,
// which stops it.
func (s *signIn) token(ctx context.Context) (string, error) {
	var text string
	refused, err := s.wait(ctx, func(_ []byte, rows []string) bool {
		var ok bool
		text, ok = refusal(rows)
		return ok
	})
	switch {
	case err != nil:
		return "", err
	case refused:
		return "", fmt.Errorf("%w: %s", errCodeRefused, text)
	}
	if err := s.exit(); err != nil {
		return "", err
	}
	s.mu.Lock()
	token, ok := printedToken(s.rows())
	s.mu.Unlock()
	if !ok {
		return "", errNoToken
	}
	return token, nil
}

// exit waits for the end of the CLI's output and for its exit.
func (s *signIn) exit() error {
	<-s.ended
	s.exited = true
	return errors.Join(s.copyErr, s.cmd.Wait())
}

// close stops the CLI if its exit has not been waited for, closes the pseudo-terminal and waits for the end of the
// copy. The exit status of a CLI it stopped is not an error.
func (s *signIn) close() error {
	if s.exited {
		err := s.terminal.Close()
		<-s.ended
		return err
	}
	if err := s.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	err := s.terminal.Close()
	<-s.ended
	var exitErr *exec.ExitError
	if waitErr := s.cmd.Wait(); !errors.As(waitErr, &exitErr) {
		err = errors.Join(err, waitErr)
	}
	return err
}

// hyperlink returns the target of the first whole OSC 8 hyperlink in written.
func hyperlink(written []byte) (string, bool) {
	match := hyperlinkSequence.FindSubmatch(written)
	if match == nil {
		return "", false
	}
	return string(match[1]), true
}

// refusal returns the text of the CLI's refusal of a code on the rows of its screen: what follows refusalMark on its
// row and the rows under it up to the first empty one, trimmed and joined by spaces.
func refusal(rows []string) (string, bool) {
	for i, row := range rows {
		at := strings.Index(row, refusalMark)
		if at < 0 {
			continue
		}
		text := []string{strings.TrimSpace(row[at+len(refusalMark):])}
		for _, next := range rows[i+1:] {
			next = strings.TrimSpace(next)
			if next == "" {
				break
			}
			text = append(text, next)
		}
		return strings.Join(text, " "), true
	}
	return "", false
}

// This file is a workaround, and the only place of the repository that reads the screen of the Claude CLI.
//
// "claude setup-token" has no machine-readable mode: "claude setup-token --help" lists no option but --help, and the
// authentication page of the Claude Code documentation
// (https://code.claude.com/docs/en/authentication#generate-a-long-lived-token) says that the token prints to the
// terminal after the browser approval and is not saved anywhere. So the sign-in runs the CLI on a pseudo-terminal and
// reads what it draws there: the link from its OSC 8 hyperlink, the version from its banner, the refusal of a code
// after refusalMark, and the token by tokenText. It types the owner's code, waits until the CLI has drawn something
// after it, and only then types a carriage return: the CLI (2.1.335 and 2.1.351 measured) takes a carriage return that
// arrives in one read with the text before it as part of a paste, not as Enter, and then never submits the code.
//
// A CLI version that shows any of them differently makes the sign-in stop at its time limit with an error that says
// the CLI's output is not what Duq expects and what its screen showed. TestTheInstalledCLIShowsItsLinkAndRefusesAMadeUpCode
// detects a change of the link, of the banner, of how the CLI takes the typed code and of its refusal, in the CLI the
// vendor's installer gives at the time of the run; the token comes after a real code, which needs an account, and is
// held by the tests on recorded output.
//
// This file is to be removed when the CLI offers a machine-readable sign-in.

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
	"time"

	"github.com/creack/pty"
	"github.com/vito/midterm"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// What the sign-in shows and asks the owner in the dialogue.
const (
	linkPrompt   = "Open this link to sign in to Claude"
	codeQuestion = "Paste the code from the page"
)

// The size of the CLI's pseudo-terminal: wide enough that the CLI shows its link and its token on one row each. A
// narrower screen would still be read: printedToken joins a token the CLI wraps.
const (
	screenRows    = 50
	screenColumns = 200
)

var (
	errNoLink      = errors.New("the Claude CLI showed no link")
	errCodeRefused = errors.New("the Claude CLI refused the code")
	errNoToken     = errors.New("the Claude CLI printed no token")
	// errUnexpectedOutput ends a sign-in whose wait for the CLI's output passed its time limit.
	errUnexpectedOutput = errors.New("the output of the installed Claude CLI is not what Duq expects")
	// errTimeLimit is the outcome of a wait whose time limit passed.
	errTimeLimit = errors.New("the time limit passed")
)

// hyperlinkSequence matches an OSC 8 hyperlink with a target: ESC ] 8 ; parameters ; target, ended by BEL or by
// ESC \.
var hyperlinkSequence = regexp.MustCompile("\x1b\\]8;[^;\x07\x1b]*;([^\x07\x1b]+)(?:\x07|\x1b\\\\)")

// refusalMark is what the CLI writes before the text of a code it refuses.
const refusalMark = "OAuth error: "

var (
	// bannerVersion matches the version in the CLI's banner, "Welcome to Claude Code v2.1.351".
	bannerVersion = regexp.MustCompile(`Claude Code v(\d+(?:\.\d+)+)`)
	// tokenText matches a subscription token.
	tokenText = regexp.MustCompile(`sk-ant-oat[0-9]*-[A-Za-z0-9_-]+`)
	// tokenRest matches a row that holds nothing but characters of a token.
	tokenRest = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// Login runs "<CLI> setup-token" on a pseudo-terminal of its own, which the owner does not see. It shows the link of
// the CLI's hyperlink in the dialogue, asks there for the code the page of the link gives, and types it to the CLI.
// Within the dialogue's check, it reads the token off the screen the CLI leaves, checks it by one step of the CLI with
// it, and keeps it. A code the CLI refuses ends the attempt with the CLI's text. The waits for the link and for the
// outcome of the code end at the time limits of cfg; the wait for the owner's code has none.
func Login(ctx context.Context, cfg engine.Config, d engine.Dialogue) (err error) {
	s, link, err := begin(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	if err := d.Link(ctx, linkPrompt, link); err != nil {
		return err
	}
	code, err := d.Ask(ctx, codeQuestion)
	if err != nil {
		return err
	}
	return d.Check(ctx, func(ctx context.Context) error {
		token, err := s.outcome(ctx, code, cfg.SignInOutcomeTimeout)
		if err != nil {
			return err
		}
		if err := check(ctx, cfg, token); err != nil {
			return err
		}
		return cfg.Credentials.Save(ctx, token)
	})
}

// begin starts "<CLI> setup-token" on a new pseudo-terminal of screenRows × screenColumns and waits for its link at
// most cfg.SignInLinkTimeout. On an error the CLI is stopped.
func begin(ctx context.Context, cfg engine.Config) (*signIn, string, error) {
	cmd, err := command(ctx, cfg, "", "setup-token")
	if err != nil {
		return nil, "", err
	}
	s, err := startSignIn(cmd, &pty.Winsize{Rows: screenRows, Cols: screenColumns})
	if err != nil {
		return nil, "", err
	}
	link, err := s.link(ctx, cfg.SignInLinkTimeout)
	if err != nil {
		return nil, "", errors.Join(err, s.close())
	}
	return s, link, nil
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
	// after returns a channel that fires when the time limit it is given has passed.
	after func(time.Duration) <-chan time.Time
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
		after:    time.After, //nolint:forbidigo // the time limit of a sign-in, change signin-time-limit.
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
// reports whether done holds. It fails with errTimeLimit when passed fires first.
func (s *signIn) wait(ctx context.Context, passed <-chan time.Time, done func(written []byte, rows []string) bool) (bool, error) {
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
		case <-passed:
			return false, errTimeLimit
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

// cli names the CLI with the version its banner shows, if it shows one.
func (s *signIn) cli() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range s.rows() {
		if match := bannerVersion.FindStringSubmatch(row); match != nil {
			return "the Claude CLI " + match[1]
		}
	}
	return "the Claude CLI"
}

// shownScreen returns the CLI's screen as masked shows it.
func (s *signIn) shownScreen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return masked(s.rows())
}

// unexpected returns the error of a wait whose limit passed: what the CLI did not show, and its screen.
func (s *signIn) unexpected(missing string, limit time.Duration) error {
	return fmt.Errorf("%s showed %s within %.0f seconds: %w; the CLI's screen: %s",
		s.cli(), missing, limit.Seconds(), errUnexpectedOutput, s.shownScreen())
}

// link waits for the CLI's hyperlink at most limit and returns its target.
func (s *signIn) link(ctx context.Context, limit time.Duration) (string, error) {
	var link string
	shown, err := s.wait(ctx, s.after(limit), func(written []byte, _ []string) bool {
		var ok bool
		link, ok = hyperlink(written)
		return ok
	})
	switch {
	case errors.Is(err, errTimeLimit):
		return "", s.unexpected("no sign-in link", limit)
	case err != nil:
		return "", err
	case !shown:
		return "", errors.Join(errNoLink, s.exit())
	}
	return link, nil
}

// outcome types the code, waits until the CLI has written something after it, types a carriage return, and returns
// the token or the refusal of the code, all within limit.
func (s *signIn) outcome(ctx context.Context, code string, limit time.Duration) (string, error) {
	passed := s.after(limit)
	var token string
	err := s.submit(ctx, code, passed)
	if err == nil {
		token, err = s.token(ctx, passed)
	}
	if errors.Is(err, errTimeLimit) {
		return "", s.unexpected("neither a token nor a refusal of the code", limit)
	}
	return token, err
}

// submit types the code and, once the CLI has written something after it, a carriage return. A CLI whose output ends
// first is given no carriage return.
func (s *signIn) submit(ctx context.Context, code string, passed <-chan time.Time) error {
	s.mu.Lock()
	before := s.written.Len()
	s.mu.Unlock()
	if _, err := io.WriteString(s.terminal, code); err != nil {
		return err
	}
	drawn, err := s.wait(ctx, passed, func(written []byte, _ []string) bool { return len(written) > before })
	if err != nil || !drawn {
		return err
	}
	_, err = io.WriteString(s.terminal, "\r")
	return err
}

// token waits until passed fires for the outcome of the code: the end of the CLI's output, after which it takes the
// token on the screen the CLI leaves when it exits, or the CLI's refusal, which stops it.
func (s *signIn) token(ctx context.Context, passed <-chan time.Time) (string, error) {
	var text string
	refused, err := s.wait(ctx, passed, func(_ []byte, rows []string) bool {
		var ok bool
		text, ok = refusal(rows)
		return ok
	})
	switch {
	case err != nil:
		return "", err
	case refused:
		return "", engine.Refusal{Err: fmt.Errorf("%w: %s", errCodeRefused, text)}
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

// secretText matches what may be a token, a code, the CLI's masked field of a code or a parameter of a link.
var secretText = regexp.MustCompile(`[A-Za-z0-9_#*-]{20,}`)

// masked returns the non-empty rows of a screen, trimmed and joined by " | ", with every match of secretText replaced
// by "[masked]".
func masked(rows []string) string {
	shown := make([]string, 0, len(rows))
	for _, row := range rows {
		if row = strings.TrimSpace(row); row != "" {
			shown = append(shown, secretText.ReplaceAllString(row, "[masked]"))
		}
	}
	return strings.Join(shown, " | ")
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

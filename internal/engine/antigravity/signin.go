// This file is a workaround, and the only place of the repository that reads the screen of the Antigravity CLI.
//
// "agy login" has no machine-readable mode: "agy login --help" documents only --no-browser and --status, and the
// authenticate method of the CLI's ACP server carries no link and no code
// (https://agentclientprotocol.com/protocol/schema, AuthenticateResponse). So the sign-in runs
// "agy login --no-browser" on a pseudo-terminal and reads what it prints there as plain lines: the link before
// codePrompt, and the refusal of a code after refusalMark. It types the owner's code with a carriage return and takes
// the CLI's exit as the outcome.
//
// A CLI version that shows the link, its question or a refusal differently makes the sign-in stop at its time limit
// with an error that says the CLI's output is not what Duq expects, or name a refusal without its text.
// TestTheInstalledCLIShowsItsSignInLink detects a change of the link and of the question in the CLI the vendor's
// installer gives at the time of the run; the refusal comes after a code and is held by the test on the recorded
// output in testdata.
//
// This file is to be removed when the CLI offers a machine-readable sign-in.

package antigravity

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

	"github.com/duq-ecosystem/duq/internal/engine"
)

// What the sign-in shows and asks the owner in the dialogue.
const (
	linkPrompt   = "Open this link to sign in with Google"
	codeQuestion = "Paste the authorization code from the page"
)

// The size of the CLI's pseudo-terminal: wide enough that the CLI prints its link on one row.
const (
	screenRows    = 50
	screenColumns = 200
)

// codePrompt is what the CLI prints when it waits for the code; its link is printed before it.
const codePrompt = "Paste the authorization code"

// refusalMark starts the line on which the CLI names why it did not sign in.
const refusalMark = "Error: "

// linkText matches the link the CLI prints.
var linkText = regexp.MustCompile(`https://\S+`)

var (
	errNoLink = errors.New("the Antigravity CLI showed no sign-in link")
	// errUnexpectedOutput ends a sign-in whose wait for the CLI's output passed its time limit.
	errUnexpectedOutput = errors.New("the output of the installed Antigravity CLI is not what Duq expects")
	errCodeRefused      = errors.New("the Antigravity CLI refused the code")
	errNotSignedIn      = errors.New("the Antigravity CLI reported a sign-in that its status does not show")
	// errTimeLimit is the outcome of a wait whose time limit passed.
	errTimeLimit = errors.New("the time limit passed")
)

// Login runs "<runtime> login --no-browser" with the engine's environment on a pseudo-terminal of its own, which the
// owner does not see. It shows the CLI's link in the dialogue, asks there for the code the page of the link gives,
// and, within the dialogue's check, types it to the CLI and takes the CLI's exit as the outcome, confirmed by the
// runtime's status. The waits for the
// link and for the outcome of the code end at the time limits of cfg; the wait for the owner's code has none.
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
		if _, err := io.WriteString(s.terminal, code+"\r"); err != nil {
			return err
		}
		if err := s.outcome(ctx, cfg.SignInOutcomeTimeout); err != nil {
			return err
		}
		signedIn, err := SignedIn(ctx, cfg)
		if err != nil {
			return err
		}
		if !signedIn {
			return errNotSignedIn
		}
		return nil
	})
}

// begin starts "<runtime> login --no-browser" on a new pseudo-terminal of screenRows × screenColumns and waits for its
// link at most cfg.SignInLinkTimeout. On an error the CLI is stopped.
func begin(ctx context.Context, cfg engine.Config) (*signIn, string, error) {
	cmd := command(ctx, cfg, "login", "--no-browser")
	terminal, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: screenRows, Cols: screenColumns})
	if err != nil {
		return nil, "", err
	}
	s := &signIn{
		cmd:      cmd,
		terminal: terminal,
		changed:  make(chan struct{}, 1),
		ended:    make(chan struct{}),
		after:    time.After, //nolint:forbidigo // the time limit of a sign-in, change signin-terminal.
	}
	go func() {
		defer close(s.ended)
		// A read of a pseudo-terminal whose program has exited fails with EIO on Linux: that is the end of its output.
		if _, err := io.Copy(s, terminal); !errors.Is(err, syscall.EIO) {
			s.copyErr = err
		}
	}()
	link, err := s.link(ctx, cfg.SignInLinkTimeout)
	if err != nil {
		return nil, "", errors.Join(err, s.close())
	}
	return s, link, nil
}

// signIn is a run of the CLI's sign-in on a pseudo-terminal of its own: what the CLI writes there is kept as written.
type signIn struct {
	cmd      *exec.Cmd
	terminal *os.File

	mu      sync.Mutex
	written bytes.Buffer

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

// Write keeps what the CLI wrote and signals the change.
func (s *signIn) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.written.Write(p)
	select {
	case s.changed <- struct{}{}:
	default:
	}
	return len(p), nil
}

// wait waits until done holds for what the CLI has written, or its output has ended, and reports whether done holds.
// It fails with errTimeLimit when limit passes first.
func (s *signIn) wait(ctx context.Context, limit time.Duration, done func(written []byte) bool) (bool, error) {
	passed := s.after(limit)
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

func (s *signIn) holds(done func(written []byte) bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return done(s.written.Bytes())
}

// link waits at most limit for the CLI to ask for the code and returns the link it printed before.
func (s *signIn) link(ctx context.Context, limit time.Duration) (string, error) {
	var link string
	shown, err := s.wait(ctx, limit, func(written []byte) bool {
		before, _, asked := bytes.Cut(written, []byte(codePrompt))
		link = string(linkText.Find(before))
		return asked && link != ""
	})
	switch {
	case errors.Is(err, errTimeLimit):
		return "", fmt.Errorf("the Antigravity CLI showed no sign-in link within %.0f seconds: %w", limit.Seconds(), errUnexpectedOutput)
	case err != nil:
		return "", err
	case !shown:
		return "", errors.Join(errNoLink, s.exit())
	}
	return link, nil
}

// outcome waits at most limit for the end of the CLI's output after the code, then for its exit. An exit with an
// error is the CLI's refusal of the code, named with its text.
func (s *signIn) outcome(ctx context.Context, limit time.Duration) error {
	_, err := s.wait(ctx, limit, func([]byte) bool { return false })
	switch {
	case errors.Is(err, errTimeLimit):
		return fmt.Errorf("the Antigravity CLI showed no outcome of the code within %.0f seconds: %w", limit.Seconds(), errUnexpectedOutput)
	case err != nil:
		return err
	}
	exitErr := s.exit()
	if exitErr == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return refused(s.written.Bytes(), exitErr)
}

// refused returns the refusal of the code by a CLI that exited with exitErr after it wrote written: named with the
// CLI's text when written holds one, with the exit otherwise.
func refused(written []byte, exitErr error) error {
	text, ok := refusal(written)
	if !ok {
		return engine.Refusal{Err: fmt.Errorf("%w: %w", errCodeRefused, exitErr)}
	}
	return engine.Refusal{Err: fmt.Errorf("%w: %s", errCodeRefused, text)}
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

// refusal returns what follows refusalMark on the last line of written that starts with it.
func refusal(written []byte) (string, bool) {
	lines := strings.Split(string(written), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if text, ok := strings.CutPrefix(strings.TrimRight(lines[i], "\r"), refusalMark); ok {
			return strings.TrimSpace(text), true
		}
	}
	return "", false
}

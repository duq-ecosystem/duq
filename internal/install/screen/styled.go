package screen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"
)

// The colours of the styled screen, ANSI 256 colours.
const (
	// accent is the warm yellow-orange of the duck's beak.
	accent  = lipgloss.ANSIColor(214)
	success = lipgloss.ANSIColor(42)
	failure = lipgloss.ANSIColor(196)
	dim     = lipgloss.ANSIColor(245)
	// qrDark and qrLight are the modules of a QR code: fixed black and white of the colour cube, whatever the theme.
	qrDark  = lipgloss.ANSIColor(16)
	qrLight = lipgloss.ANSIColor(231)
)

// linkHint is the line under a link, which says how a terminal acts on its hyperlink: Ctrl+click opens it, and its
// right-click menu copies its address.
const linkHint = "Ctrl+click opens the link · right-click copies it"

// linkID is the id parameter of the hyperlink of a link: cells of one id and one URI are one link, so the rows of a
// link the terminal wraps are one link, and the links of two prompts stay apart by their URI.
const linkID = "id=duq-link"

// qrQuietZone is the number of light modules around a QR code.
const qrQuietZone = 2

// linkRows is the number of rows of a link besides its QR code: the prompt, the link, the hint, and two rows of what
// follows: for the pairing, the empty line and the wait's line; for a sign-in, the title and the field of the code.
const linkRows = 5

// paddleInterval is the time between two frames of the paddling duck.
const paddleInterval = 120 * time.Millisecond

// styled draws the installer on a terminal with the Charm stack.
type styled struct {
	in, out *os.File
	environ []string
	// lines writes what is printed outside a program, in the colours the terminal shows.
	lines io.Writer
}

// Styled returns the styled screen on the terminals in and out, whose colours are found out from environ.
func Styled(in, out *os.File, environ []string) Screen {
	return &styled{in: in, out: out, environ: environ, lines: colorprofile.NewWriter(out, environ)}
}

// StyledPairing returns the styled pairing on the terminals in and out, whose colours are found out from environ.
func StyledPairing(in, out *os.File, environ []string) Pairing {
	return &styled{in: in, out: out, environ: environ, lines: colorprofile.NewWriter(out, environ)}
}

// StyledSignIn returns the styled sign-in on the terminals in and out, whose colours are found out from environ.
func StyledSignIn(in, out *os.File, environ []string) SignIn {
	return styledSignIn{&styled{in: in, out: out, environ: environ, lines: colorprofile.NewWriter(out, environ)}}
}

// styledSignIn is the styled screen of a sign-in: its own Ask, Refused and Check.
type styledSignIn struct {
	*styled
}

// Refused shows the text after a cross, on a line of its own.
func (s styledSignIn) Refused(_ context.Context, text string) error {
	_, err := fmt.Fprintln(s.lines, mark(false, text))
	return err
}

// Check runs run while the spinner of a step turns beside "Checking the answer", then shows a check mark with
// "Signed in", or a cross with "Checking the answer".
func (s styledSignIn) Check(ctx context.Context, run func(ctx context.Context) error) error {
	_, err := s.spin(ctx, checking, func(ctx context.Context) (string, error) {
		return signedIn, run(ctx)
	})
	return err
}

// Ask shows an input field with the question as its title, which stays with a problem under it while it is empty.
func (s styledSignIn) Ask(ctx context.Context, question string) (string, error) {
	return s.styled.Ask(ctx, Question{Title: question}, notEmpty)
}

// Header shows the wordmark and what the installer does.
func (s *styled) Header() error {
	wordmark := lipgloss.NewStyle().Bold(true).Foreground(accent).Render("Duq")
	line := lipgloss.NewStyle().Foreground(dim).Render("Personal AI assistant. Setting up this server.")
	_, err := fmt.Fprintf(s.lines, "%s\n%s\n\n", wordmark, line)
	return err
}

// Choose shows a menu of the options, each with its description.
func (s *styled) Choose(ctx context.Context, question string, options []Option) (string, error) {
	var name string
	choices := make([]huh.Option[string], 0, len(options))
	for _, option := range options {
		choices = append(choices, huh.NewOption(option.Name+" — "+option.Description, option.Name))
	}
	if err := s.form(ctx, huh.NewSelect[string]().Title(question).Options(choices...).Value(&name)); err != nil {
		return "", err
	}
	return name, nil
}

// Ask shows an input field. A problem of check is shown under the field, which stays; an error of check lets the
// field through and ends the question.
func (s *styled) Ask(ctx context.Context, question Question, check Check) (string, error) {
	var answer string
	var failed error
	validate := func(value string) error {
		if failed != nil {
			return nil //nolint:nilerr // the error of check is kept in failed and ends the question.
		}
		problem, err := check(ctx, strings.TrimSpace(value))
		switch {
		case err != nil:
			failed = err
			return nil //nolint:nilerr // the error of check is kept in failed and ends the question.
		case problem != "":
			return errors.New(problem)
		}
		return nil
	}
	input := huh.NewInput().Title(question.Title).Description(question.Description).Value(&answer).Validate(validate)
	if err := s.form(ctx, input); err != nil {
		return "", err
	}
	if failed != nil {
		return "", failed
	}
	return strings.TrimSpace(answer), nil
}

// form runs a form of the one field on the terminal. WithProgramOptions replaces the options of the program, so it
// comes before WithInput and WithOutput, which add to them.
func (s *styled) form(ctx context.Context, field huh.Field) error {
	err := huh.NewForm(huh.NewGroup(field)).
		WithProgramOptions(tea.WithEnvironment(s.environ)).
		WithTheme(huh.ThemeFunc(theme)).
		WithInput(s.in).
		WithOutput(s.out).
		RunWithContext(ctx)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, huh.ErrUserAborted):
		return ErrInterrupted
	}
	return err
}

// theme is the huh theme of the accent colour.
func theme(isDark bool) *huh.Styles {
	t := huh.ThemeBase(isDark)
	t.Focused.Base = t.Focused.Base.BorderForeground(accent)
	t.Focused.Card = t.Focused.Base
	t.Focused.Title = t.Focused.Title.Foreground(accent).Bold(true)
	t.Focused.Description = t.Focused.Description.Foreground(dim)
	t.Focused.ErrorIndicator = t.Focused.ErrorIndicator.Foreground(failure)
	t.Focused.ErrorMessage = t.Focused.ErrorMessage.Foreground(failure)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(accent)
	t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(accent)
	t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(accent)
	t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(accent)
	t.Blurred = t.Focused
	t.Blurred.Base = t.Blurred.Base.BorderStyle(lipgloss.HiddenBorder())
	t.Blurred.Card = t.Blurred.Base
	return t
}

// Step runs run with one buffer for its output while the spinner turns, then shows a check mark, or a cross and the
// buffer. When ctx is cancelled, as the SIGINT of Ctrl-C does, run is stopped and the step returns ctx's error once
// run has returned, without a line of its own.
func (s *styled) Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error {
	var output bytes.Buffer
	failed, err := s.spin(ctx, title, func(ctx context.Context) (string, error) {
		return title, run(ctx, &output, &output)
	})
	if failed {
		_, shown := s.lines.Write(output.Bytes())
		return errors.Join(err, shown)
	}
	return err
}

// Link shows the prompt; the link alone on its line in the accent colour, a hyperlink to the link; the hint; and a QR
// code of the link where the terminal shows colours and has room for it. Where the terminal keeps no escape sequence,
// it shows the prompt and the link alone.
func (s *styled) Link(_ context.Context, prompt, link string) error {
	if colorprofile.Detect(s.out, s.environ) <= colorprofile.NoTTY {
		_, err := fmt.Fprintf(s.lines, "%s:\n%s\n", prompt, link)
		return err
	}
	code, err := s.qrCode(link)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.lines, "%s:\n%s\n%s\n%s\n", prompt,
		hyperlinkTo(link, lipgloss.NewStyle().Foreground(accent).Render(link)),
		lipgloss.NewStyle().Foreground(dim).Render(linkHint), code)
	return err
}

// hyperlinkTo returns text as an OSC 8 hyperlink to link, ended by ST. It is written around text already styled, so
// that no styling code sees the sequence.
func hyperlinkTo(link, text string) string {
	return "\x1b]8;" + linkID + ";" + link + "\x1b\\" + text + "\x1b]8;;\x1b\\"
}

// qrCode returns the rows of the QR code of link, each ended by a line end, or nothing where the terminal shows no
// colours or has no room for the code and the rest of the link.
func (s *styled) qrCode(link string) (string, error) {
	if colorprofile.Detect(s.out, s.environ) <= colorprofile.ASCII {
		return "", nil
	}
	code, err := qr.Encode(link, qr.L, qr.Auto)
	if err != nil {
		return "", err
	}
	cols, rows, err := term.GetSize(int(s.out.Fd()))
	if err != nil {
		return "", err
	}
	size := code.Bounds().Dx() + 2*qrQuietZone
	if cols < size || rows < (size+1)/2+linkRows {
		return "", nil
	}
	dark := func(x, y int) bool {
		x, y = x-qrQuietZone, y-qrQuietZone
		return image.Pt(x, y).In(code.Bounds()) && code.At(x, y) == barcode.ColorScheme16.Foreground
	}
	style := lipgloss.NewStyle().Foreground(qrDark).Background(qrLight)
	var out strings.Builder
	for y := 0; y < size; y += 2 {
		var row strings.Builder
		for x := range size {
			row.WriteRune(halfBlock(dark(x, y), dark(x, y+1)))
		}
		out.WriteString(style.Render(row.String()) + "\n")
	}
	return out.String(), nil
}

// halfBlock returns the character of a cell whose upper and lower halves are dark or not.
func halfBlock(upper, lower bool) rune {
	switch {
	case upper && lower:
		return '█'
	case upper:
		return '▀'
	case lower:
		return '▄'
	}
	return ' '
}

// Wait runs run while the spinner turns beside the title, then shows a check mark with the line run returned, or a
// cross with the title. When ctx is cancelled, as the SIGINT of Ctrl-C does, run is stopped and the wait returns
// ctx's error once run has returned, without a line of its own.
func (s *styled) Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error {
	_, err := s.spin(ctx, title, run)
	return err
}

// spin runs run while the spinner turns beside the title, then shows a check mark with the line run returned, or a
// cross with the title. It reports whether it was run that failed, with run's error.
func (s *styled) spin(ctx context.Context, title string, run func(ctx context.Context) (string, error)) (failed bool, err error) {
	work, stop := context.WithCancel(ctx)
	defer stop()
	result := make(chan finished, 1)
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		line, err := run(work)
		result <- finished{line: line, err: err}
	}()
	model := &step{
		spinner:     spinner.New(spinner.WithSpinner(s.spinner()), spinner.WithStyle(lipgloss.NewStyle().Foreground(accent))),
		title:       title,
		result:      result,
		interrupted: ctx.Done(),
	}
	// The program has no input: it sends the terminal no query, so no reply of the terminal can come after it
	// returned, and the terminal stays in its line discipline, where Ctrl-C is the SIGINT that cancels ctx.
	_, err = tea.NewProgram(model,
		tea.WithInput(nil),
		tea.WithoutSignalHandler(),
		tea.WithOutput(s.out),
		tea.WithEnvironment(s.environ),
	).Run()
	if !model.ended {
		stop()
		<-returned
	}
	switch {
	case ctx.Err() != nil:
		return false, ctx.Err()
	case err != nil:
		return false, err
	}
	return model.err != nil, model.err
}

// spinner returns the paddling duck, or the braille dot where the terminal shows no colours and so, likely, no emoji.
func (s *styled) spinner() spinner.Spinner {
	if colorprofile.Detect(s.out, s.environ) <= colorprofile.ASCII {
		return spinner.Dot
	}
	return spinner.Spinner{
		Frames: []string{"🦆   ", " 🦆  ", "  🦆 ", "   🦆", "  🦆 ", " 🦆  "},
		FPS:    paddleInterval,
	}
}

// Done shows a check mark with the title, and the note dim under it unless the note is empty.
func (s *styled) Done(title, note string) error {
	if _, err := fmt.Fprintln(s.lines, mark(true, title)); err != nil || note == "" {
		return err
	}
	_, err := fmt.Fprintln(s.lines, lipgloss.NewStyle().Foreground(dim).Render(note))
	return err
}

// mark returns the title after a check mark when ok, and after a cross otherwise.
func mark(ok bool, title string) string {
	if ok {
		return lipgloss.NewStyle().Foreground(success).Render("✓") + " " + title
	}
	return lipgloss.NewStyle().Foreground(failure).Render("✗") + " " + title
}

// finished is the message of a step's command that returned: the line that names its outcome, or its error.
type finished struct {
	line string
	err  error
}

// step is the program of one step: the spinner and the title until the command returns.
type step struct {
	spinner spinner.Model
	title   string
	result  <-chan finished
	// interrupted is closed once the step is interrupted, which stops its command.
	interrupted <-chan struct{}
	ended       bool
	err         error
	// cleared is whether the step ended interrupted, which leaves no line of it.
	cleared bool
}

func (m *step) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, func() tea.Msg { return <-m.result })
}

func (m *step) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := msg.(finished); ok {
		m.ended, m.err = true, msg.err
		select {
		case <-m.interrupted:
			m.cleared = true
		default:
			if msg.err == nil {
				m.title = msg.line
			}
		}
		return m, tea.Quit
	}
	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)
	return m, cmd
}

func (m *step) View() tea.View {
	switch {
	case m.cleared:
		return tea.NewView("")
	case m.ended:
		return tea.NewView(mark(m.err == nil, m.title) + "\n")
	}
	return tea.NewView(m.spinner.View() + " " + m.title)
}

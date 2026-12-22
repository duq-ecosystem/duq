package screen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"github.com/charmbracelet/colorprofile"

	"github.com/duq-ecosystem/duq/internal/install"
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
// follows in Pair: the empty line and the wait's line.
const linkRows = 5

// paddleInterval is the time between two frames of the paddling duck.
const paddleInterval = 120 * time.Millisecond

// Styled draws the installer on a terminal with the Charm stack.
type Styled struct {
	in      io.Reader
	out     io.Writer
	environ []string
	// display is the colour profile of the terminal.
	display Display
	// lines writes what is printed outside a program, in the colours the terminal shows.
	lines io.Writer
}

// newStyled returns the styled screen on the terminal d of in and out, whose programs run with environ.
func newStyled(d Display, in io.Reader, out io.Writer, environ []string) *Styled {
	return &Styled{in: in, out: out, environ: environ, display: d, lines: &colorprofile.Writer{Forward: out, Profile: d.Profile}}
}

// program returns the options of a program of the Charm stack on the terminal: its environment, its first size where
// the output is no terminal, and its colours.
func (s *Styled) program() []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithEnvironment(s.environ), tea.WithWindowSize(s.display.Cols, s.display.Rows),
		tea.WithColorProfile(s.display.Profile)}
}

// styledSignIn is the styled screen of a sign-in: its own Ask, Refused and Check.
type styledSignIn struct {
	*Styled
}

// Steps shows the heading in the accent colour and the numbered steps under it, a line each.
func (s styledSignIn) Steps(steps []string) error {
	_, err := fmt.Fprint(s.lines, numbered(lipgloss.NewStyle().Bold(true).Foreground(accent).Render(stepsHeading), steps))
	return err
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
	}, nil)
	return err
}

// Ask shows an input field with the question as its title, which stays with a problem under it while it is empty.
func (s styledSignIn) Ask(ctx context.Context, question string) (string, error) {
	return s.Styled.Ask(ctx, install.Question{Title: question}, notEmpty)
}

// Header shows the wordmark and what the installer does.
func (s *Styled) Header() error {
	wordmark := lipgloss.NewStyle().Bold(true).Foreground(accent).Render("Duq")
	line := lipgloss.NewStyle().Foreground(dim).Render("Personal AI assistant. Setting up this server.")
	_, err := fmt.Fprintf(s.lines, "%s\n%s\n\n", wordmark, line)
	return err
}

// Choose shows a menu of the options, each with its description.
func (s *Styled) Choose(ctx context.Context, question string, options []install.Option) (string, error) {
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
func (s *Styled) Ask(ctx context.Context, question install.Question, check install.Check) (string, error) {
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
func (s *Styled) form(ctx context.Context, field huh.Field) error {
	err := huh.NewForm(huh.NewGroup(field)).
		WithProgramOptions(s.program()...).
		WithTheme(huh.ThemeFunc(theme)).
		WithInput(s.in).
		WithOutput(s.out).
		RunWithContext(ctx)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, huh.ErrUserAborted):
		return install.ErrInterrupted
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
func (s *Styled) Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error {
	var output bytes.Buffer
	failed, err := s.spin(ctx, title, func(ctx context.Context) (string, error) {
		return title, run(ctx, &output, &output)
	}, nil)
	if failed {
		_, shown := s.lines.Write(output.Bytes())
		return errors.Join(err, shown)
	}
	return err
}

// Pair shows the prompt; the link alone on its line in the accent colour, a hyperlink to the link; and the hint. Then it
// runs run while the spinner turns beside the title, under a QR code of the link where the terminal shows colours and
// has room for it, by the size the terminal reports while it waits, and an empty line. Where the terminal keeps no
// escape sequence, it shows the prompt and the link alone before the wait.
func (s *Styled) Pair(ctx context.Context, prompt, link, title string, run func(ctx context.Context) (string, error)) error {
	if s.display.Profile <= colorprofile.NoTTY {
		if _, err := fmt.Fprintf(s.lines, "%s:\n%s\n", prompt, link); err != nil {
			return err
		}
		_, err := s.spin(ctx, title, run, nil)
		return err
	}
	code, err := s.linkCode(link)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.lines, "%s:\n%s\n%s\n", prompt,
		hyperlinkTo(link, lipgloss.NewStyle().Foreground(accent).Render(link)),
		lipgloss.NewStyle().Foreground(dim).Render(linkHint))
	if err != nil {
		return err
	}
	_, err = s.spin(ctx, title, run, code)
	return err
}

// hyperlinkTo returns text as an OSC 8 hyperlink to link, ended by ST. It is written around text already styled, so
// that no styling code sees the sequence.
func hyperlinkTo(link, text string) string {
	return "\x1b]8;" + linkID + ";" + link + "\x1b\\" + text + "\x1b]8;;\x1b\\"
}

// linkCode returns what is drawn above the wait for link on a terminal of cols and rows: the rows of the QR code of
// link, each ended by a line end, and an empty line; or the empty line alone where the terminal shows no colours or
// has no room for the code and the rest of the link.
func (s *Styled) linkCode(link string) (func(cols, rows int) string, error) {
	code, err := qr.Encode(link, qr.L, qr.Auto)
	if err != nil {
		return nil, err
	}
	size := code.Bounds().Dx() + 2*qrQuietZone
	return func(cols, rows int) string {
		if s.display.Profile <= colorprofile.ASCII || cols < size || rows < (size+1)/2+linkRows {
			return "\n"
		}
		return qrDrawing(code, size) + "\n"
	}, nil
}

// qrDrawing returns the rows of the QR code with its quiet zone, size modules a side, each ended by a line end.
func qrDrawing(code barcode.Barcode, size int) string {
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
	return out.String()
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

// spin runs run while the spinner turns beside the title, under what above draws for the size of the terminal when it
// is not nil, then shows a check mark with the line run returned, or a cross with the title. When ctx is cancelled, as
// the SIGINT of Ctrl-C does, run is stopped and spin returns ctx's error once run has returned, without a line of its
// own. It reports whether it was run that failed, with run's error.
func (s *Styled) spin(ctx context.Context, title string, run func(ctx context.Context) (string, error),
	above func(cols, rows int) string,
) (failed bool, err error) {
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
		above:       above,
		result:      result,
		interrupted: ctx.Done(),
	}
	// The program has no input: it sends the terminal no query, so no reply of the terminal can come after it
	// returned, and the terminal stays in its line discipline, where Ctrl-C is the SIGINT that cancels ctx.
	_, err = tea.NewProgram(model, append(s.program(), tea.WithInput(nil), tea.WithoutSignalHandler(), tea.WithOutput(s.out))...).Run()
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
func (s *Styled) spinner() spinner.Spinner {
	if s.display.Profile <= colorprofile.ASCII {
		return spinner.Dot
	}
	return spinner.Spinner{
		Frames: []string{"🦆   ", " 🦆  ", "  🦆 ", "   🦆", "  🦆 ", " 🦆  "},
		FPS:    paddleInterval,
	}
}

// Done shows a check mark with the title, and the note dim under it unless the note is empty.
func (s *Styled) Done(title, note string) error {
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
	// above draws, for the size of the terminal the program was last told, what stays above the step's line.
	above      func(cols, rows int) string
	cols, rows int
	result     <-chan finished
	// interrupted is closed once the step is interrupted, which stops its command.
	interrupted <-chan struct{}
	ended       bool
	err         error
	// cleared is whether the step ended interrupted, which leaves no line of it.
	cleared bool
}

func (s *step) Init() tea.Cmd {
	return tea.Batch(s.spinner.Tick, func() tea.Msg { return <-s.result })
}

func (s *step) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		s.cols, s.rows = size.Width, size.Height
		return s, nil
	}
	if msg, ok := msg.(finished); ok {
		s.ended, s.err = true, msg.err
		select {
		case <-s.interrupted:
			s.cleared = true
		default:
			if msg.err == nil {
				s.title = msg.line
			}
		}
		return s, tea.Quit
	}
	var cmd tea.Cmd
	s.spinner, cmd = s.spinner.Update(msg)
	return s, cmd
}

func (s *step) View() tea.View {
	var above string
	if s.above != nil {
		above = s.above(s.cols, s.rows)
	}
	switch {
	case s.cleared:
		return tea.NewView(above)
	case s.ended:
		return tea.NewView(above + mark(s.err == nil, s.title) + "\n")
	}
	return tea.NewView(above + s.spinner.View() + " " + s.title)
}

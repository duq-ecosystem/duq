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

// linkHint says how to open and how to copy a link that is shown as plain text alone on its line: a terminal detects
// the visible URL and opens it on Ctrl+click (Cmd+click on macOS), and a triple-click selects the whole line.
const linkHint = "Open the link: Ctrl+click it (Cmd+click on macOS).\n" +
	"Copy the link: triple-click it, then press Ctrl+Shift+C (Cmd+C on macOS)."

// qrQuietZone is the number of light modules around a QR code.
const qrQuietZone = 2

// linkRows is the number of rows of a link besides its QR code: the prompt, the link, the two rows of the hint, and the
// two rows of the pairing that follow: the empty line and the wait's line.
const linkRows = 6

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
			return nil
		}
		problem, err := check(ctx, strings.TrimSpace(value))
		switch {
		case err != nil:
			failed = err
			return nil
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
// buffer. Ctrl-C stops run and returns ErrInterrupted once run has returned.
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

// Link shows the prompt, the link under it alone on its line as plain text in the accent colour, the hint under the
// link, and a QR code of the link where the terminal shows colours and has room for it.
func (s *styled) Link(prompt, link string) error {
	code, err := s.qrCode(link)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.lines, "%s:\n%s\n%s\n%s\n", prompt,
		lipgloss.NewStyle().Foreground(accent).Render(link),
		lipgloss.NewStyle().Foreground(dim).Render(linkHint), code)
	return err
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

// Follow runs next while the spinner turns beside the title and prints each line it returns above the spinner, then
// shows a check mark with the line it returns as done, or a cross with the title. Ctrl-C stops it and returns
// ErrInterrupted.
func (s *styled) Follow(ctx context.Context, title string, next func(ctx context.Context) (string, bool, error)) error {
	_, err := s.spinWith(ctx, title, func(ctx context.Context, show func(line string) error) (string, error) {
		for {
			line, done, err := next(ctx)
			if err != nil || done {
				return line, err
			}
			if err := show(line); err != nil {
				return "", err
			}
		}
	})
	return err
}

// Wait runs run while the spinner turns beside the title, then shows a check mark with the line run returned, or a
// cross with the title. Ctrl-C stops run and returns ErrInterrupted once run has returned.
func (s *styled) Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error {
	_, err := s.spin(ctx, title, run)
	return err
}

// spin runs run while the spinner turns beside the title, then shows a check mark with the line run returned, or a
// cross with the title. It reports whether it was run that failed, with run's error.
func (s *styled) spin(ctx context.Context, title string, run func(ctx context.Context) (string, error)) (failed bool, err error) {
	return s.spinWith(ctx, title, func(ctx context.Context, _ func(string) error) (string, error) { return run(ctx) })
}

// spinWith is spin whose run may print lines above the spinner with show, in order, before it returns.
func (s *styled) spinWith(ctx context.Context, title string, run func(ctx context.Context, show func(line string) error) (string, error)) (failed bool, err error) {
	work, stop := context.WithCancel(ctx)
	defer stop()
	// events carries the printed lines and then the finished run, in the order run produced them.
	events := make(chan tea.Msg, 1)
	returned := make(chan struct{})
	show := func(line string) error {
		select {
		case events <- printed(line):
			return nil
		case <-work.Done():
			return work.Err()
		}
	}
	go func() {
		defer close(returned)
		line, err := run(work, show)
		events <- finished{line: line, err: err}
	}()
	model := &step{
		spinner: spinner.New(spinner.WithSpinner(s.spinner()), spinner.WithStyle(lipgloss.NewStyle().Foreground(accent))),
		title:   title,
		events:  events,
	}
	_, err = tea.NewProgram(model,
		tea.WithContext(ctx),
		tea.WithInput(s.in),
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
	case model.interrupted:
		return false, ErrInterrupted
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

// Done shows a check mark with the title, and the note dim under it.
func (s *styled) Done(title, note string) error {
	_, err := fmt.Fprintf(s.lines, "%s\n%s\n", mark(true, title), lipgloss.NewStyle().Foreground(dim).Render(note))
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

// step is the program of one step: the spinner and the title until the command returns or Ctrl-C is pressed.
type step struct {
	spinner spinner.Model
	title   string
	// events delivers the lines to print above the spinner, and then the finished run.
	events      <-chan tea.Msg
	ended       bool
	err         error
	interrupted bool
}

// printed is the message of a line to print above the spinner.
type printed string

func (m *step) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.next)
}

// next waits for the next event of the run.
func (m *step) next() tea.Msg {
	return <-m.events
}

func (m *step) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case printed:
		return m, tea.Sequence(tea.Println(string(msg)), m.next)
	case finished:
		m.ended, m.err = true, msg.err
		if msg.err == nil {
			m.title = msg.line
		}
		return m, tea.Quit
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.interrupted = true
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)
	return m, cmd
}

func (m *step) View() tea.View {
	switch {
	case m.interrupted:
		return tea.NewView("")
	case m.ended:
		return tea.NewView(mark(m.err == nil, m.title) + "\n")
	}
	return tea.NewView(m.spinner.View() + " " + m.title)
}

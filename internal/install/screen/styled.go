package screen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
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

// Steps shows the heading in the accent colour and the numbered steps under it, a line each.
func (s *Styled) Steps(steps []string) error {
	_, err := fmt.Fprint(s.lines, numbered(lipgloss.NewStyle().Bold(true).Foreground(accent).Render(stepsHeading), steps))
	return err
}

// Wait runs run while the spinner of a step turns beside the title, then shows a check mark with the line run
// returned, or a cross with the title.
func (s *Styled) Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error {
	_, err := s.spin(ctx, title, run, nil)
	return err
}

// Header shows the wordmark and what the installer does.
func (s *Styled) Header() error {
	wordmark := lipgloss.NewStyle().Bold(true).Foreground(accent).Render("Duq")
	line := lipgloss.NewStyle().Foreground(dim).Render("Personal AI assistant. Setting up this server.")
	_, err := fmt.Fprintf(s.lines, "%s\n%s\n\n", wordmark, line)
	return err
}

// Choose shows a menu of the options, each with its description, then a check mark with the question and the name
// chosen.
func (s *Styled) Choose(ctx context.Context, question string, options []install.Option) (string, error) {
	var name string
	choices := make([]huh.Option[string], 0, len(options))
	for _, option := range options {
		choices = append(choices, huh.NewOption(option.Name+" — "+option.Description, option.Name))
	}
	if err := s.field(ctx, &field{}, huh.NewSelect[string]().Title(question).Options(choices...).Value(&name)); err != nil {
		return "", err
	}
	_, err := fmt.Fprintln(s.lines, mark(true, question+": "+name))
	return name, err
}

// Ask shows an input field, which stays until check accepts its answer. While check runs, the spinner of a step
// turns under the field beside "Checking the answer"; a problem of check is shown under the field; an error of check
// ends the question. An accepted answer leaves a check mark with the question's accepted line in place of the field.
func (s *Styled) Ask(ctx context.Context, question install.Question, check install.Check) (string, error) {
	work, stop := context.WithCancel(ctx)
	defer stop()
	f := &field{check: func(answer string) checked {
		problem, err := check(work, answer)
		return checked{answer: answer, problem: problem, err: err}
	}}
	input := huh.NewInput().Title(question.Title).Description(question.Description).Value(&f.typed).Validate(f.problem)
	err := s.field(ctx, f, input)
	stop()
	f.checks.Wait()
	switch {
	case err != nil:
		return "", err
	case f.outcome.err != nil:
		return "", f.outcome.err
	}
	_, err = fmt.Fprintln(s.lines, mark(true, question.Accepted))
	return f.outcome.answer, err
}

// field runs the program of f, the form of the one field input, on the terminal.
func (s *Styled) field(ctx context.Context, f *field, input huh.Field) error {
	f.keys = huh.NewDefaultKeyMap()
	f.form = huh.NewForm(huh.NewGroup(input)).WithKeyMap(f.keys).WithTheme(huh.ThemeFunc(theme))
	f.form.SubmitCmd, f.form.CancelCmd = tea.Quit, tea.Interrupt
	f.spinner = spinner.New(spinner.WithSpinner(s.spinner()), spinner.WithStyle(lipgloss.NewStyle().Foreground(accent)))
	f.results = make(chan checked, 1)
	_, err := tea.NewProgram(f, append(s.program(), tea.WithInput(s.in), tea.WithOutput(s.out), tea.WithContext(ctx))...).Run()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, tea.ErrInterrupted):
		return install.ErrInterrupted
	}
	return err
}

// checked is the outcome of the check of an answer: the problem that refuses it, or the error that ends the question.
type checked struct {
	answer  string
	problem string
	err     error
}

// field is the program of one question: a form of huh with one field, as huh is put into a program of Bubble Tea. A
// key that submits the field first starts the check of the answer, off the program's loop, and reaches the form with
// the outcome, which the validation of the field reads: huh shows a problem under the field, which stays.
type field struct {
	form    *huh.Form
	keys    *huh.KeyMap
	spinner spinner.Model
	// typed is what the field holds.
	typed string
	// check checks an answer; nil for a field that is not checked.
	check   func(answer string) checked
	checks  sync.WaitGroup
	results chan checked
	// checking is whether the field takes no key: a check runs, or has ended otherwise than with a problem. submitted
	// is the key that started the check.
	checking  bool
	submitted tea.KeyPressMsg
	// outcome is the outcome of the last check, until the field is typed in again.
	outcome checked
}

// problem is the validation of the field: the problem of the last check.
func (f *field) problem(string) error {
	if f.outcome.problem == "" {
		return nil
	}
	return errors.New(f.outcome.problem)
}

func (f *field) Init() tea.Cmd { return f.form.Init() }

// Update gives the form every message but those of a check. The outcome of a check reaches the form as the key that
// submitted the answer; only a refused answer opens the field to the keys again.
func (f *field) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case checked:
		f.checking, f.outcome = msg.problem == "", msg
		f.form.WithShowHelp(true)
		return f.pass(f.submitted)
	case spinner.TickMsg:
		var cmd tea.Cmd
		if f.checking {
			f.spinner, cmd = f.spinner.Update(msg)
		}
		return f, cmd
	case tea.PasteMsg:
		if f.checking {
			return f, nil
		}
	case tea.KeyPressMsg:
		return f.press(msg)
	}
	return f.pass(msg)
}

// press takes a key: none but the key that quits while a check runs, and a key that submits a checked field as the
// start of the check of what the field holds, without the spaces around it, during which the form shows no help of
// its keys.
func (f *field) press(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, f.keys.Quit):
	case f.checking:
		return f, nil
	case f.check != nil && key.Matches(msg, f.keys.Input.Next, f.keys.Input.Submit):
		f.checking, f.submitted = true, msg
		f.form.WithShowHelp(false)
		answer := strings.TrimSpace(f.typed)
		f.checks.Go(func() { f.results <- f.check(answer) })
		return f, tea.Batch(f.spinner.Tick, func() tea.Msg { return <-f.results })
	default:
		f.outcome = checked{}
	}
	return f.pass(msg)
}

// pass gives msg to the form.
func (f *field) pass(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := f.form.Update(msg)
	return f, cmd
}

// View draws the form and, while a check runs, the spinner beside "Checking the answer" under it, where the form
// shows the help of its keys when none runs. Like a form huh runs itself, it asks the terminal to report its focus.
func (f *field) View() tea.View {
	content := f.form.View()
	if f.checking && f.form.State == huh.StateNormal {
		content += "\n\n" + f.spinner.View() + " " + checking
	}
	view := tea.NewView(content)
	view.ReportFocus = true
	return view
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
		return s.Wait(ctx, title, run)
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
	case s.above != nil && s.cols == 0:
		return tea.NewView("") // the size, which Bubble Tea tells after the first frame, decides what stays above.
	}
	return tea.NewView(above + s.spinner.View() + " " + s.title)
}

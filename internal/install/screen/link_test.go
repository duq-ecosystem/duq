package screen_test

import (
	"context"
	"image/color"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/boombuler/barcode/qr"
	"github.com/charmbracelet/colorprofile"

	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// hint is the line under a link that says how to open and how to copy it.
const hint = "Ctrl+click opens the link · right-click copies it"

// hyperlink is the start of a terminal hyperlink sequence (OSC 8).
const hyperlink = "\x1b]8;"

// hyperlinks matches a terminal hyperlink sequence ended by ST: its parameters, and its URI, empty for the one that
// ends a hyperlink.
var hyperlinks = regexp.MustCompile(`\x1b\]8;([^;\x1b\x07]*);([^\x1b\x07]*)\x1b\\`)

// sgr matches a select graphic rendition.
var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// hyperlinked returns the hyperlinks of raw, each as its parameters, its URI and the text around which it is open, and
// the URI of each closing sequence: a link of the screen is one hyperlink, id=duq-link, to the link, around the link,
// and one closing sequence.
func hyperlinked(raw string) (opened []string, closed []string) {
	found := hyperlinks.FindAllStringSubmatchIndex(raw, -1)
	for i := 0; i+1 < len(found); i += 2 {
		open, end := found[i], found[i+1]
		opened = append(opened, raw[open[2]:open[3]], raw[open[4]:open[5]], sgr.ReplaceAllString(raw[open[1]:end[0]], ""))
		closed = append(closed, raw[end[4]:end[5]])
	}
	if len(found)%2 == 1 || strings.Count(raw, hyperlink) != len(found) {
		return append(opened, "unpaired"), closed
	}
	return opened, closed
}

// button matches the text of a button.
var button = regexp.MustCompile(`\[ [^]]* \]`)

// pairingLink is the link of the pairing tests.
const pairingLink = "https://chat.example/start?ABCDEFGH"

// halfBlocks are the characters a QR code is drawn with, but the space.
const halfBlocks = "▀▄█"

// quietZone is the number of light modules around a QR code.
const quietZone = 2

// colour matches a select graphic rendition that sets a colour.
var colour = regexp.MustCompile(`\x1b\[(?:[0-9]*;)*(?:3[0-9]|4[0-9]|9[0-7]|10[0-7])(?:;[0-9;]*)?m`)

// qrModules returns the modules of the QR code of link at level L with its quiet zone, dark ones true, by row.
func qrModules(t *testing.T, link string) [][]bool {
	t.Helper()
	code, err := qr.Encode(link, qr.L, qr.Auto)
	if err != nil {
		t.Fatalf("qr.Encode(%q): %v", link, err)
	}
	size := code.Bounds().Dx() + 2*quietZone
	modules := make([][]bool, size)
	for y := range modules {
		modules[y] = make([]bool, size)
		for x := range modules[y] {
			cx, cy := x-quietZone, y-quietZone
			modules[y][x] = code.Bounds().Dx() > cx && cx >= 0 && code.Bounds().Dy() > cy && cy >= 0 &&
				code.At(cx, cy) == color.Black
		}
	}
	return modules
}

// paired runs the pairing of pairingLink on the display with a wait that ends at once.
func (d *display) paired(t *testing.T) {
	t.Helper()
	err := d.pairing().Pair(t.Context(), "Open this link in the chat", pairingLink, "Waiting for you in the chat",
		func(context.Context) (string, error) { return "Owner: Ann", nil })
	if err != nil {
		t.Fatalf("Pair(ctx, prompt, pairingLink, title, run) = %v; want nil", err)
	}
}

// qrRows returns the number of rows of the terminal the QR code of modules takes.
func qrRows(modules [][]bool) int {
	return (len(modules) + 1) / 2
}

// Pipeline: The link is one hyperlink to the exact link under the prompt.
// Pipeline: The hyperlink of a link ends with ST.
// Pipeline: The pairing link is one hyperlink with one hint line under it.
func TestPairingLinkIsOneHyperlinkUnderThePromptWithTheHint(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	d.paired(t)
	raw := d.Raw()
	opened, closed := hyperlinked(raw)
	if !slices.Equal(opened, []string{"id=duq-link", pairingLink, pairingLink}) || !slices.Equal(closed, []string{""}) {
		t.Errorf("Link drew the hyperlinks %q, closed by %q; want one to the link around it, closed:\n%q", opened, closed, raw)
	}
	if screen := d.Text(); button.MatchString(screen) {
		t.Errorf("Link drew the button %q; want none:\n%s", button.FindString(screen), screen)
	}
	if prompt := d.rowOf("Open this link in the chat:"); prompt < 0 || d.rowOf(pairingLink) != prompt+1 || d.rowOf(hint) != prompt+2 {
		t.Errorf("Link drew the prompt on row %d, the link on %d and the hint on %d; want rows of their own in order:\n%s",
			prompt, d.rowOf(pairingLink), d.rowOf(hint), d.Text())
	}
}

// Pipeline: Without colours the link stays a hyperlink.
// Pipeline: Without colours the pairing link keeps its hyperlink and its hint.
func TestPairingLinkWithoutColoursKeepsTheHyperlinkWithoutAQRCode(t *testing.T) {
	t.Parallel()
	d := newDisplayOf(t, 30, 100, colorprofile.Ascii)
	d.paired(t)
	raw := d.Raw()
	opened, closed := hyperlinked(raw)
	if !slices.Equal(opened, []string{"id=duq-link", pairingLink, pairingLink}) || !slices.Equal(closed, []string{""}) {
		t.Errorf("Link drew the hyperlinks %q, closed by %q; want one to the link around it, closed:\n%q", opened, closed, raw)
	}
	if screen := d.Text(); button.MatchString(screen) {
		t.Errorf("Link drew the button %q; want none:\n%s", button.FindString(screen), screen)
	}
	if prompt := d.rowOf("Open this link in the chat:"); prompt < 0 || d.rowOf(pairingLink) != prompt+1 || d.rowOf(hint) != prompt+2 {
		t.Errorf("Link drew the prompt on row %d, the link on %d and the hint on %d; want rows of their own in order:\n%s",
			prompt, d.rowOf(pairingLink), d.rowOf(hint), d.Text())
	}
	if colour.MatchString(raw) || strings.ContainsAny(raw, halfBlocks) {
		t.Errorf("Link without colours drew a colour or a QR code; want neither:\n%q", raw)
	}
}

// Pipeline: A dumb terminal shows the link alone.
// Pipeline: A dumb terminal gets the pairing link as text.
func TestPairingLinkOnADumbTerminalIsThePromptAndTheLinkAlone(t *testing.T) {
	t.Parallel()
	d := newDisplayOf(t, 30, 100, colorprofile.NoTTY)
	d.paired(t)
	if raw, want := d.Raw(), "Open this link in the chat:\n"+pairingLink+"\n"; !strings.HasPrefix(raw, want) {
		t.Errorf("Pair on a dumb terminal drew %q; want it to begin %q", raw, want)
	}
}

// Pipeline: The link is on the screen before the wait begins.
// Pipeline: The QR code under the hint is the pairing link.
func TestQRCodeUnderTheHintIsThePairingLink(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	release := make(chan struct{})
	waited := make(chan error, 1)
	go func() {
		waited <- s.Pair(t.Context(), "Open this link in the chat", pairingLink, "Waiting for you in the chat", func(context.Context) (string, error) {
			<-release
			return "Owner: Ann", nil
		})
	}()
	d.WaitFor(t, "Waiting for you in the chat")
	raw, rows := d.Raw(), d.Rows()
	want := qrModules(t, pairingLink)
	under := d.rowOf(hint) + 1
	if under == 0 || under+qrRows(want)+2 > len(rows) {
		t.Fatalf("Link drew the hint on row %d of %d; want it with %d rows of the QR code and the wait under it:\n%s",
			under-1, len(rows), qrRows(want), d.Text())
	}
	got := make([][]bool, 2*qrRows(want))
	for r := range qrRows(want) {
		row := []rune(rows[under+r])
		got[2*r], got[2*r+1] = make([]bool, len(want)), make([]bool, len(want))
		for x := range want {
			got[2*r][x] = row[x] == '█' || row[x] == '▀'
			got[2*r+1][x] = row[x] == '█' || row[x] == '▄'
		}
	}
	after, wait := strings.TrimRight(rows[under+qrRows(want)], " "), rows[under+qrRows(want)+1]
modules:
	for y := range got {
		for x := range got[y] {
			if dark := y < len(want) && want[y][x]; got[y][x] != dark {
				t.Errorf("Link drew the module at row %d, column %d of the QR code dark %t; want %t", y, x, got[y][x], dark)
				break modules
			}
		}
	}
	if after != "" || !strings.Contains(wait, "Waiting for you in the chat") {
		t.Errorf("Wait drew under the QR code %q, then %q; want an empty line, then the wait", after, wait)
	}
	if !strings.Contains(raw, "38;5;16") || !strings.Contains(raw, "48;5;231") {
		t.Errorf("Link drew the QR code without 38;5;16 and 48;5;231; want it black on white:\n%q", raw)
	}
	close(release)
	if err := <-waited; err != nil {
		t.Errorf("Wait = %v; want nil", err)
	}
}

func TestQRCodeIsDrawnOnlyWhereItFits(t *testing.T) {
	t.Parallel()
	// The link is of version 3, 29 modules a side: 33 with the quiet zone, 17 rows of the terminal.
	modules := qrModules(t, pairingLink)
	const width, height = 33, 17 + 5
	if len(modules) != width || qrRows(modules)+5 != height {
		t.Fatalf("qrModules(pairingLink) = %d modules a side, %d rows; want %d and %d", len(modules), qrRows(modules), width, height-5)
	}
	for _, size := range []struct {
		name       string
		rows, cols int
		drawn      bool
	}{
		// Pipeline: A terminal exactly as large as the QR code needs shows it.
		{name: "exactly_as_large_as_needed", rows: height, cols: width, drawn: true},
		// Pipeline: A terminal too narrow or too short shows no QR code.
		{name: "one_column_narrower", rows: height, cols: width - 1},
		{name: "one_row_shorter", rows: height - 1, cols: width},
	} {
		t.Run(size.name, func(t *testing.T) {
			t.Parallel()
			d := newDisplayOf(t, size.rows, size.cols, colorprofile.ANSI256)
			d.paired(t)
			raw := d.Raw()
			if drawn := strings.ContainsAny(raw, halfBlocks); drawn != size.drawn {
				t.Errorf("Link on %d rows and %d columns drew the QR code %t; want %t:\n%s", size.rows, size.cols, drawn,
					size.drawn, d.Text())
			}
		})
	}
}

// Pipeline: The screen reads the terminal from the environment it is given.
func TestPipelineTheScreenReadsTheTerminalFromTheEnvironmentItIsGiven(t *testing.T) {
	t.Parallel()
	env := []string{"TERM=dumb"}
	d := newDisplayOf(t, 30, 100, colorprofile.Detect(io.Discard, env))
	p := screen.ForPairing(d.terminal, d.keys, d, env)
	if err := p.Pair(t.Context(), "Open this link in the chat", pairingLink, "Waiting for you in the chat",
		func(context.Context) (string, error) { return "Owner: Ann", nil }); err != nil {
		t.Fatalf("Pair = %v; want nil", err)
	}
	if raw, want := d.Raw(), "Open this link in the chat:\n"+pairingLink+"\n"; !strings.HasPrefix(raw, want) {
		t.Errorf("Pair with TERM=dumb drew %q; want it to begin %q without escape sequences", raw, want)
	}
}

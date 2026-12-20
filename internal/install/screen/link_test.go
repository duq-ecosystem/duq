package screen

import (
	"context"
	"image/color"
	"regexp"
	"strings"
	"testing"

	"github.com/boombuler/barcode/qr"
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

// checkHyperlink fails unless raw holds exactly one hyperlink, opened with the one id and the exact link and closed,
// around exactly the link.
func checkHyperlink(t *testing.T, raw, link string) {
	t.Helper()
	found := hyperlinks.FindAllStringSubmatchIndex(raw, -1)
	if len(found) != 2 || strings.Count(raw, hyperlink) != 2 {
		t.Fatalf("the output holds %d hyperlink sequences ended by ST, want 2, one opening and one closing:\n%q",
			len(found), raw)
	}
	open, end := found[0], found[1]
	if params, uri := raw[open[2]:open[3]], raw[open[4]:open[5]]; params != "id=duq-link" || uri != link {
		t.Errorf("the hyperlink opens with %q and %q, want %q and %q", params, uri, "id=duq-link", link)
	}
	if raw[end[4]:end[5]] != "" {
		t.Errorf("the hyperlink is not closed:\n%q", raw)
	}
	if text := sgr.ReplaceAllString(raw[open[1]:end[0]], ""); text != link {
		t.Errorf("the hyperlink is around %q, want the link %q", text, link)
	}
}

// button matches the text of a button.
var button = regexp.MustCompile(`\[ [^]]* \]`)

// checkNoButton fails if the screen holds a button.
func checkNoButton(t *testing.T, d *display) {
	t.Helper()
	if screen := d.screen(); button.MatchString(screen) {
		t.Errorf("the screen holds the button %q:\n%s", button.FindString(screen), screen)
	}
}

// pairingLink is the link of the pairing tests.
const pairingLink = "https://t.me/duq_bot?start=ABCDEFGH"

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
		t.Fatal(err)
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

// qrRows returns the number of rows of the terminal the QR code of modules takes.
func qrRows(modules [][]bool) int {
	return (len(modules) + 1) / 2
}

// rowOf returns the index of the row of the screen that is text, or fails.
func rowOf(t *testing.T, d *display, text string) int {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, row := range d.vt.Content {
		if strings.TrimRight(string(row), " ") == text {
			return i
		}
	}
	t.Fatalf("no row of the screen is %q:\n%s", text, d.screen())
	return 0
}

func TestPairingLinkIsOneHyperlinkUnderThePromptWithTheHint(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	if err := d.pairing().Link(t.Context(), "Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	raw := d.settled(t)
	checkHyperlink(t, raw, pairingLink)
	checkNoButton(t, d)
	prompt := rowOf(t, d, "Open this link in Telegram:")
	if rowOf(t, d, pairingLink) != prompt+1 || rowOf(t, d, hint) != prompt+2 {
		t.Errorf("the prompt, the link and the hint are not rows of their own in order:\n%s", d.screen())
	}
}

func TestPairingLinkWithoutColoursKeepsTheHyperlinkWithoutAQRCode(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := StyledPairing(d.tty, d.tty, []string{"TERM=xterm-256color", "NO_COLOR=1"})
	if err := s.Link(t.Context(), "Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	raw := d.settled(t)
	checkHyperlink(t, raw, pairingLink)
	checkNoButton(t, d)
	prompt := rowOf(t, d, "Open this link in Telegram:")
	if rowOf(t, d, pairingLink) != prompt+1 || rowOf(t, d, hint) != prompt+2 {
		t.Errorf("the prompt, the link and the hint are not rows of their own in order:\n%s", d.screen())
	}
	if colour.MatchString(raw) || strings.ContainsAny(raw, halfBlocks) {
		t.Errorf("the output without colours holds a colour or a QR code:\n%q", raw)
	}
}

func TestPairingLinkOnADumbTerminalIsThePromptAndTheLinkAlone(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := StyledPairing(d.tty, d.tty, []string{"TERM=dumb"})
	if err := s.Link(t.Context(), "Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	if raw, want := d.settled(t), "Open this link in Telegram:\r\n"+pairingLink+"\r\n"; raw != want {
		t.Errorf("the output on a dumb terminal is %q, want %q", raw, want)
	}
}

func TestQRCodeUnderTheHintIsThePairingLink(t *testing.T) {
	t.Parallel()
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link(t.Context(), "Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	waited := make(chan error, 1)
	go func() {
		waited <- s.Wait(t.Context(), "Waiting for you in Telegram", func(context.Context) (string, error) {
			<-release
			return "Owner: Ann", nil
		})
	}()
	d.waitFor(t, "Waiting for you in Telegram")
	raw := d.settled(t)
	want := qrModules(t, pairingLink)
	under := rowOf(t, d, hint) + 1
	d.mu.Lock()
	t.Logf("the pairing with its QR code:\n%s", d.screen())
	got := make([][]bool, 2*qrRows(want))
	for r := range qrRows(want) {
		row := d.vt.Content[under+r]
		got[2*r], got[2*r+1] = make([]bool, len(want)), make([]bool, len(want))
		for x := range want {
			got[2*r][x] = row[x] == '█' || row[x] == '▀'
			got[2*r+1][x] = row[x] == '█' || row[x] == '▄'
		}
	}
	after := strings.TrimRight(string(d.vt.Content[under+qrRows(want)]), " ")
	wait := string(d.vt.Content[under+qrRows(want)+1])
	d.mu.Unlock()
	for y := range got {
		for x := range got[y] {
			dark := y < len(want) && want[y][x]
			if got[y][x] != dark {
				t.Fatalf("the module at row %d, column %d of the QR code is dark %t, want %t", y, x, got[y][x], dark)
			}
		}
	}
	if after != "" || !strings.Contains(wait, "Waiting for you in Telegram") {
		t.Errorf("the QR code is not followed by an empty line and the wait: %q, %q", after, wait)
	}
	if !strings.Contains(raw, "38;5;16") || !strings.Contains(raw, "48;5;231") {
		t.Errorf("the QR code is not black on white:\n%q", raw)
	}
	close(release)
	if err := <-waited; err != nil {
		t.Fatal(err)
	}
}

func TestQRCodeIsDrawnOnlyWhereItFits(t *testing.T) {
	t.Parallel()
	// The link is of version 3, 29 modules a side: 33 with the quiet zone, 17 rows of the terminal.
	modules := qrModules(t, pairingLink)
	const width, height = 33, 17 + 5
	if len(modules) != width || qrRows(modules)+5 != height {
		t.Fatalf("the QR code of the link is %d modules a side, %d rows", len(modules), qrRows(modules))
	}
	for _, size := range []struct {
		name       string
		rows, cols uint16
		drawn      bool
	}{
		{"exactly as large as needed", height, width, true},
		{"one column narrower", height, width - 1, false},
		{"one row shorter", height - 1, width, false},
	} {
		t.Run(size.name, func(t *testing.T) {
			t.Parallel()
			d := newDisplayOf(t, size.rows, size.cols)
			if err := d.pairing().Link(t.Context(), "Open this link in Telegram", pairingLink); err != nil {
				t.Fatal(err)
			}
			raw := d.settled(t)
			if drawn := strings.ContainsAny(raw, halfBlocks); drawn != size.drawn {
				t.Errorf("on %d rows and %d columns the QR code is drawn %t, want %t:\n%s", size.rows, size.cols, drawn,
					size.drawn, d.screen())
			}
		})
	}
}

func TestPlainLinkIsOneLine(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if err := (&plain{out: &out}).Link(t.Context(), "Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	if want := "Open this link in Telegram: " + pairingLink + "\n"; out.String() != want {
		t.Errorf("the plain link is %q, want %q", out.String(), want)
	}
}

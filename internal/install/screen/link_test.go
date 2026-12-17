package screen

import (
	"context"
	"image/color"
	"regexp"
	"strings"
	"testing"

	"github.com/boombuler/barcode/qr"
)

// The two lines that say how to open and how to copy a link.
const (
	hintOpen = "Open the link: Ctrl+click it (Cmd+click on macOS)."
	hintCopy = "Copy the link: triple-click it, then press Ctrl+Shift+C (Cmd+C on macOS)."
)

// hyperlink is the start of a terminal hyperlink sequence (OSC 8).
const hyperlink = "\x1b]8;"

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

func TestPairingLinkIsPlainTextOnARowOfItsOwnWithTheHintUnderIt(t *testing.T) {
	d := newDisplay(t)
	if err := d.pairing().Link("Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	raw := d.settled(t)
	if strings.Contains(raw, hyperlink) {
		t.Errorf("the output holds a terminal hyperlink:\n%q", raw)
	}
	prompt := rowOf(t, d, "Open this link in Telegram:")
	if rowOf(t, d, pairingLink) != prompt+1 || rowOf(t, d, hintOpen) != prompt+2 || rowOf(t, d, hintCopy) != prompt+3 {
		t.Errorf("the prompt, the link and the two hint lines are not rows of their own in order:\n%s", d.screen())
	}
}

func TestPairingLinkWithoutColoursIsPlainTextWithoutAQRCode(t *testing.T) {
	d := newDisplay(t)
	s := StyledPairing(d.tty, d.tty, []string{"TERM=xterm-256color", "NO_COLOR=1"})
	if err := s.Link("Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	raw := d.settled(t)
	if !strings.Contains(raw, pairingLink) || !strings.Contains(raw, hintOpen) || !strings.Contains(raw, hintCopy) {
		t.Errorf("the output does not hold the link and the two hint lines:\n%q", raw)
	}
	if strings.Contains(raw, hyperlink) || colour.MatchString(raw) || strings.ContainsAny(raw, halfBlocks) {
		t.Errorf("the output without colours holds a hyperlink, a colour or a QR code:\n%q", raw)
	}
}

func TestPairingLinkOnADumbTerminalIsText(t *testing.T) {
	d := newDisplay(t)
	s := StyledPairing(d.tty, d.tty, []string{"TERM=dumb"})
	if err := s.Link("Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	raw := d.settled(t)
	if !strings.Contains(raw, pairingLink) || !strings.Contains(raw, hintOpen) || !strings.Contains(raw, hintCopy) ||
		strings.Contains(raw, "\x1b") || strings.ContainsAny(raw, halfBlocks) {
		t.Errorf("the output on a dumb terminal is not the link and the hint as text:\n%q", raw)
	}
}

func TestQRCodeUnderTheHintIsThePairingLink(t *testing.T) {
	d := newDisplay(t)
	s := d.pairing()
	if err := s.Link("Open this link in Telegram", pairingLink); err != nil {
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
	under := rowOf(t, d, hintCopy) + 1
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
	// The link is of version 3, 29 modules a side: 33 with the quiet zone, 17 rows of the terminal.
	modules := qrModules(t, pairingLink)
	const width, height = 33, 17 + 6
	if len(modules) != width || qrRows(modules)+6 != height {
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
			d := newDisplayOf(t, size.rows, size.cols)
			if err := d.pairing().Link("Open this link in Telegram", pairingLink); err != nil {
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

func TestStyledLinkHintIsTwoLinesOfTheirOwn(t *testing.T) {
	d := newDisplay(t)
	if err := d.styled().LinkHint(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.tty.WriteString("next\n"); err != nil {
		t.Fatal(err)
	}
	d.settled(t)
	if rowOf(t, d, hintCopy) != rowOf(t, d, hintOpen)+1 || rowOf(t, d, "next") != rowOf(t, d, hintCopy)+1 {
		t.Errorf("the two hint lines are not rows of their own:\n%s", d.screen())
	}
}

func TestPlainLinkHintWritesNothing(t *testing.T) {
	var out strings.Builder
	if err := Plain(strings.NewReader(""), &out, &out).LinkHint(); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("the plain hint wrote %q", out.String())
	}
}

func TestPlainLinkIsOneLine(t *testing.T) {
	var out strings.Builder
	if err := (&plain{out: &out}).Link("Open this link in Telegram", pairingLink); err != nil {
		t.Fatal(err)
	}
	if want := "Open this link in Telegram: " + pairingLink + "\n"; out.String() != want {
		t.Errorf("the plain link is %q, want %q", out.String(), want)
	}
}

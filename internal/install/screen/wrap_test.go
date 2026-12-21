package screen_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

// The links of the wrapping tests, with made-up codes: the pairing's start link, a short link whose query is encoded,
// and a long authorization link with its whole query.
var wrapLinks = []string{
	pairingLink,
	"https://auth.test/oauth/authorize?IQG7wbt3qd8GY81vBYVfH7RGKCyU6q1h9TV-XEWNRTN0",
	"https://signin.auth.example/o/oauth2/auth?access_type=offline&client_id=000000000000-" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.clients.auth.example&code_challenge=" +
		"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&code_challenge_method=S256&redirect_uri=" +
		"https%3A%2F%2Fapp.auth.example%2Fauth%2Fcallback&response_type=code&scope=" +
		"https%3A%2F%2Fapi.auth.example%2Fauth%2Fcloud-platform+openid+email&state=00000000000000000000000000",
}

// wrapWidths are the widths of the terminals the links are drawn on.
var wrapWidths = []int{40, 80, 120}

// wrapRows is the height of the terminals of the wrapping tests: enough for the longest link's QR code, so that
// nothing scrolls off the screen.
const wrapRows = 90

// pointerModes matches a sequence that turns on a mouse tracking mode of the terminal, in which a click is sent to the
// program instead of selecting text, or its alternate screen, which has no scrollback to select from.
var pointerModes = regexp.MustCompile(`\x1b\[\?(?:9|1000|1001|1002|1003|1005|1006|1015|1016|47|1047|1049)h`)

// focusIn and focusOut are what a terminal sends while focus reporting is on and the window gains or loses focus.
const (
	focusIn  = "\x1b[I"
	focusOut = "\x1b[O"
)

// linkPrompt is the prompt of the links of the wrapping tests.
const linkPrompt = "Open this link"

func TestTheLinkIsOneLineTheTerminalWrapsAndStaysSelectable(t *testing.T) {
	t.Parallel()
	for _, width := range wrapWidths {
		for _, link := range wrapLinks {
			t.Run(fmt.Sprintf("width%d_link%d", width, len(link)), func(t *testing.T) {
				t.Parallel()
				d := newDisplayOf(t, wrapRows, width, colorprofile.ANSI256)
				p := d.pairing()
				if err := p.Link(t.Context(), linkPrompt, link); err != nil {
					t.Fatalf("Link(ctx, linkPrompt, %q) = %v; want nil", link, err)
				}
				release := make(chan struct{})
				waited := make(chan error, 1)
				go func() {
					waited <- p.Wait(t.Context(), "Waiting", func(context.Context) (string, error) {
						<-release
						return "Paired", nil
					})
				}()
				d.WaitFor(t, "Waiting")
				drawn := rowsOfLink(d, link)
				if got := strings.TrimRight(strings.Join(drawn, ""), " "); got != link {
					t.Fatalf("Link drew under the prompt the rows %q; want the link %q wrapped by the terminal:\n%s", drawn, link, d.Text())
				}
				// The wait reads no input: the focus events stay typed, unread, until the keyboard is closed.
				go func() {
					if _, err := io.WriteString(d.keyboard, focusOut+focusIn); !errors.Is(err, io.ErrClosedPipe) {
						t.Errorf("typing the focus events = %v; want %v", err, io.ErrClosedPipe)
					}
				}()
				close(release)
				if err := <-waited; err != nil {
					t.Fatalf("Wait = %v; want nil", err)
				}
				raw := d.Raw()

				opened, closed := hyperlinked(raw)
				if !slices.Equal(opened, []string{"id=duq-link", link, link}) || !slices.Equal(closed, []string{""}) {
					t.Errorf("Link drew the hyperlinks %q, closed by %q; want one to the link around it, closed:\n%q", opened, closed, raw)
				}
				if n := strings.Count(hyperlinks.ReplaceAllString(raw, ""), link); n != 1 {
					t.Errorf("Link drew, without its hyperlink sequences, the link as one run of characters %d "+
						"times; want once:\n%q", n, raw)
				}
				if mode := pointerModes.FindString(raw); mode != "" {
					t.Errorf("Link and Wait turned on the mode %q, in which a click does not select the link; want none", mode)
				}
				if after := rowsOfLink(d, link); !slices.Equal(after, drawn) {
					t.Errorf("the rows of the link changed while the owner used it: %q, then %q; want them unchanged", drawn, after)
				}
			})
		}
	}
}

// rowsOfLink returns the rows of the screen that would show the link: the row under the prompt and as many after it
// as the terminal wraps the link onto; nil when no row is the prompt or the screen ends before them.
func rowsOfLink(d *display, link string) []string {
	screen := d.Rows()
	width := len([]rune(screen[0]))
	for i, row := range screen {
		if strings.TrimRight(row, " ") != linkPrompt+":" {
			continue
		}
		n := (len(link) + width - 1) / width
		if i+1+n > len(screen) {
			return nil
		}
		return screen[i+1 : i+1+n]
	}
	return nil
}

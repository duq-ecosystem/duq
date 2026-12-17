package screen

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// The links of the wrapping tests, one of each form a link of the installer takes, with made-up codes: the pairing's
// start link, the short link of a CLI that encodes its query, and a long authorization link with its whole query.
var wrapLinks = []string{
	pairingLink,
	"https://claude.ai/oauth/authorize?IQG7wbt3qd8GY81vBYVfH7RGKCyU6q1h9TV-XEWNRTN0",
	"https://accounts.google.com/o/oauth2/auth?access_type=offline&client_id=000000000000-" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.apps.googleusercontent.com&code_challenge=" +
		"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&code_challenge_method=S256&redirect_uri=" +
		"https%3A%2F%2Fantigravity.google%2Fauth%2Fcallback&response_type=code&scope=" +
		"https%3A%2F%2Fwww.googleapis.com%2Fauth%2Fcloud-platform+openid+email&state=0000000000000000",
}

// wrapWidths are the widths of the terminals the links are drawn on.
var wrapWidths = []uint16{40, 80, 120}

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

// flows are the screens that show a link and then wait while the owner uses it: the sign-in's question and the
// pairing's wait. Each shows the link and returns the title it then shows, and a function that ends the wait.
var flows = map[string]func(t *testing.T, d *display, link string) (title string, end func()){
	"sign-in": func(t *testing.T, d *display, link string) (string, func()) {
		s := d.signIn()
		if err := s.Link(t.Context(), signInPrompt, link); err != nil {
			t.Fatal(err)
		}
		asked := make(chan error, 1)
		go func() {
			_, err := s.Ask(t.Context(), signInQuestion)
			asked <- err
		}()
		return signInQuestion, func() {
			d.typeKeys(t, "code"+enter)
			if err := <-asked; err != nil {
				t.Fatal(err)
			}
		}
	},
	"pairing": func(t *testing.T, d *display, link string) (string, func()) {
		p := d.pairing()
		if err := p.Link(t.Context(), signInPrompt, link); err != nil {
			t.Fatal(err)
		}
		release := make(chan struct{})
		waited := make(chan error, 1)
		go func() {
			waited <- p.Wait(t.Context(), "Waiting", func(context.Context) (string, error) {
				<-release
				return "Paired", nil
			})
		}()
		return "Waiting", func() {
			close(release)
			if err := <-waited; err != nil {
				t.Fatal(err)
			}
		}
	},
}

func TestTheLinkIsOneLineTheTerminalWrapsAndStaysSelectable(t *testing.T) {
	for name, flow := range flows {
		for _, width := range wrapWidths {
			for _, link := range wrapLinks {
				t.Run(fmt.Sprintf("%s/%d/%d", name, width, len(link)), func(t *testing.T) {
					d := newDisplayOf(t, wrapRows, width)
					title, end := flow(t, d, link)
					d.waitFor(t, title)
					drawn := rowsOfLink(t, d, link)
					d.typeKeys(t, focusOut+focusIn)
					end()
					raw := d.settled(t)

					checkHyperlinks(t, raw, link)
					if n := strings.Count(hyperlinks.ReplaceAllString(raw, ""), link); n != 1 {
						t.Errorf("the output without its hyperlink sequences holds the link as one run of characters %d "+
							"times, want once:\n%q", n, raw)
					}
					if mode := pointerModes.FindString(raw); mode != "" {
						t.Errorf("the output turns on the mode %q, in which a click does not select the link", mode)
					}
					if after := rowsOfLink(t, d, link); after != drawn {
						t.Errorf("the rows of the link changed while the owner used it:\n%s\nthen:\n%s", drawn, after)
					}
				})
			}
		}
	}
}

// rowsOfLink returns the rows of the screen that show the link: the row under the prompt's row of buttons and as many
// after it as the terminal wrapped the link onto, which, joined, are the link. It fails when they are not.
func rowsOfLink(t *testing.T, d *display, link string) string {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	width := len(d.vt.Content[0])
	for i, row := range d.vt.Content {
		if strings.TrimRight(string(row), " ") != signInPrompt+":" {
			continue
		}
		n := (len(link) + width - 1) / width
		if i+2+n > len(d.vt.Content) {
			break
		}
		if got := strings.TrimRight(string(d.vt.Content[i+1]), " "); got != buttons {
			t.Fatalf("the row under the prompt is %q, want the buttons %q:\n%s", got, buttons, d.screen())
		}
		var rows []string
		for _, r := range d.vt.Content[i+2 : i+2+n] {
			rows = append(rows, string(r))
		}
		if got := strings.TrimRight(strings.Join(rows, ""), " "); got != link {
			t.Fatalf("the rows under the buttons are %q, want the link %q wrapped by the terminal:\n%s", got, link, d.screen())
		}
		return strings.Join(rows, "\n")
	}
	t.Fatalf("no row of the screen is the prompt:\n%s", d.screen())
	return ""
}

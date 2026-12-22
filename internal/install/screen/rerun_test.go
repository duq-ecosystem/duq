package screen_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

// A second run of the pairing draws its link anew.
func TestASecondPairingAfterAnInterruptedOneDrawsItsLinkAnewOnTheSameTerminal(t *testing.T) {
	t.Parallel()
	d := newDisplayOf(t, 30, 100, colorprofile.Ascii)
	// The context of the first duq pair, which the SIGINT of Ctrl-C cancels.
	ctx, interrupt := context.WithCancel(t.Context())
	waited := make(chan error, 1)
	go func() {
		waited <- d.pairing().Pair(ctx, "Open this link in the chat", "https://chat.example/start?FIRST", "Waiting for you in the chat",
			func(ctx context.Context) (string, error) {
				<-ctx.Done()
				return "", ctx.Err()
			})
	}()
	d.WaitFor(t, "Waiting for you in the chat")
	interrupt()
	if err := <-waited; !errors.Is(err, context.Canceled) {
		t.Fatalf("Pair(interrupted ctx, …) = %v; want %v", err, context.Canceled)
	}
	if _, err := io.WriteString(d, "duq: interrupted\n"); err != nil {
		t.Fatalf("writing a line after the wait: %v", err)
	}

	d.paired(t)

	rows := d.Rows()
	for i, row := range rows {
		rows[i] = strings.TrimRight(row, " ")
	}
	after := slices.Index(rows, "duq: interrupted") + 1
	want := []string{"Open this link in the chat:", pairingLink, hint}
	if after == 0 || after+len(want) > len(rows) || !slices.Equal(rows[after:after+len(want)], want) {
		t.Errorf("the second pairing drew under the interrupted one\n%s\nwant the rows %q under duq: interrupted", d.Text(), want)
	}
}

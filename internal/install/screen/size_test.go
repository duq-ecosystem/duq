package screen

import (
	"io"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// Pipeline: The QR code of the pairing follows the size of the terminal.
func TestTheQRCodeOfThePairingFollowsTheSizeOfTheTerminal(t *testing.T) {
	t.Parallel()
	code, err := newStyled(Display{Terminal: true, Profile: colorprofile.ANSI256}, nil, io.Discard, nil).linkCode("https://chat.example/start?ABCDEFGH")
	if err != nil {
		t.Fatalf("linkCode = %v; want nil", err)
	}
	wait := &step{spinner: spinner.New(), title: "Waiting for you in the chat", above: code}
	drawn := make([]bool, 0, 2)
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 20}, {Width: 120, Height: 40}} {
		wait.Update(size)
		drawn = append(drawn, strings.ContainsAny(wait.View().Content, "▀▄█"))
	}
	if !slices.Equal(drawn, []bool{false, true}) {
		t.Errorf("the wait told 80 by 20, then 120 by 40, drew the QR code %v; want [false true]", drawn)
	}
}

// Pipeline: The pairing draws nothing before it is told the size of the terminal.
func TestThePairingDrawsNothingBeforeItIsToldTheSizeOfTheTerminal(t *testing.T) {
	t.Parallel()
	wait := &step{spinner: spinner.New(), title: "Waiting", above: func(int, int) string { return "code\n" }}
	before := wait.View().Content
	wait.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if after := wait.View().Content; before != "" || !strings.HasPrefix(after, "code\n") {
		t.Errorf("the wait drew %q before its size and %q after; want nothing, then the code", before, after)
	}
}

package adapter

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Pipeline: One rule compares an adapter's text with its bound.
// Pipeline: An engine adapter measures a context against its one request.
func TestAContextFitsUpToTheBytesTheWindowLeavesBesideTheLongestAnswer(t *testing.T) {
	t.Parallel()
	bounded := Adapter{Text: func(req engine.Request) int { return len(req.System) }, RequestBytes: Window.RequestBytes}
	fits, err := bounded.Fits(Window{Context: 1000, Output: 200})
	if err != nil {
		t.Fatal(err)
	}
	of := func(bytes int) engine.Request { return engine.Request{System: strings.Repeat("a", bytes)} }
	if !fits(of(800)) {
		t.Error("a request of 800 bytes does not fit a window of 1000 tokens with an answer of 200; want it to")
	}
	if fits(of(801)) {
		t.Error("a request of 801 bytes fits a window of 1000 tokens with an answer of 200; want it not to")
	}
}

func TestAWindowThatLeavesNoRequestIsRefused(t *testing.T) {
	t.Parallel()
	bounded := Adapter{Text: func(engine.Request) int { return 0 }, RequestBytes: Window.RequestBytes}
	for _, w := range []Window{{}, {Context: 200, Output: 200}} {
		_, err := bounded.Fits(w)
		if want := "no context window above the longest answer"; err == nil || err.Error() != want {
			t.Errorf("the measure on the window %+v: %v; want %s", w, err, want)
		}
	}
}

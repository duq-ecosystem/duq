package antigravity

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// Pipeline: An engine adapter measures a context against its one request: the Antigravity adapter measures the system
// text and the request of a new session against the window of its model.
func TestTheContextFitsUpToTheBytesTheWindowOfTheModelCarries(t *testing.T) {
	t.Parallel()
	const system, requestBytes = "system", 800
	of := func(bytes int) engine.Request {
		history := "<conversation_history>\n<message role=\"user\"></message>\n<message role=\"assistant\">&lt;ok&gt;</message>\n</conversation_history>"
		summary := "<conversation_summary>\ns\n</conversation_summary>"
		return engine.Request{System: system, Summary: summary, Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, ""), dialog.TextMessage(dialog.Assistant, "<ok>"),
			dialog.TextMessage(dialog.User, strings.Repeat("a", bytes-len(system)-len(summary)-len(history)-len("\n\n\n\n"))),
		}}
	}
	fits, err := Adapter().Fits(adapter.Window{Context: 1000, Output: 200})
	if err != nil {
		t.Fatal(err)
	}
	if !fits(of(requestBytes)) {
		t.Errorf("a context whose request is %d bytes does not fit; want it to", requestBytes)
	}
	if fits(of(requestBytes + 1)) {
		t.Errorf("a context whose request is %d bytes fits; want it not to", requestBytes+1)
	}
}

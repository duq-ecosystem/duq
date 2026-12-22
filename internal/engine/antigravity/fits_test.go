package antigravity

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Pipeline: The Antigravity adapter measures the request of a new session.
func TestTheContextFitsUpToTheBytesOneRequestCarries(t *testing.T) {
	t.Parallel()
	of := func(bytes int) engine.Request {
		history := "<conversation_history>\n<message role=\"user\"></message>\n<message role=\"assistant\">&lt;ok&gt;</message>\n</conversation_history>"
		summary := "<conversation_summary>\ns\n</conversation_summary>"
		return engine.Request{Summary: summary, Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, ""), dialog.TextMessage(dialog.Assistant, "<ok>"),
			dialog.TextMessage(dialog.User, strings.Repeat("a", bytes-len(summary)-len(history)-len("\n\n\n\n"))),
		}}
	}
	fits := Adapter().Fits
	if !fits(of(requestBytes)) {
		t.Errorf("a context whose request is %d bytes does not fit; want it to", requestBytes)
	}
	if fits(of(requestBytes + 1)) {
		t.Errorf("a context whose request is %d bytes fits; want it not to", requestBytes+1)
	}
}

package native

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Pipeline: The native adapter measures the messages of its request.
func TestTheContextFitsUpToTheBytesOneRequestCarries(t *testing.T) {
	t.Parallel()
	of := func(bytes int) engine.Request {
		return engine.Request{System: "system", Summary: "summary", Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, strings.Repeat("a", bytes-len("system")-len("summary\n\n")-len(`{"n":1}`)-len("read"))),
			{Role: dialog.Assistant, Parts: dialog.ToolCalled("1", "read_note", []byte(`{"n":1}`), "read", false)},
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

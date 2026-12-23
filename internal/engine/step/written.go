package step

import (
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Written is what the model has written so far in a step: its reasoning, the answers it ended and went on after, and
// the text of its current model call, which a tool call drops, so that the text after the answers is that of the
// step's last model call. After every change it reports the message to its watcher.
type Written struct {
	watch func(dialog.Message)
	// thought is set once the model has started to think.
	thought   bool
	reasoning strings.Builder
	// answers are the texts of the answers a joined message continued, in order.
	answers []string
	text    strings.Builder
}

// NewWritten returns what nothing has been written of yet, reported to watch, which may be nil.
func NewWritten(watch func(dialog.Message)) *Written {
	return &Written{watch: watch}
}

// Reasoning adds text to the model's reasoning.
func (w *Written) Reasoning(text string) {
	w.thought = true
	w.reasoning.WriteString(text)
	w.report()
}

// Text adds text to the text of the current model call.
func (w *Written) Text(text string) {
	w.text.WriteString(text)
	w.report()
}

// ToolCalled drops the text of the model call that called a tool.
func (w *Written) ToolCalled() {
	w.text.Reset()
	w.report()
}

// Answered ends the text of the current model call as an answer that is kept: the model goes on because a message
// joined the step.
func (w *Written) Answered() {
	if w.text.Len() > 0 {
		w.answers = append(w.answers, w.text.String())
		w.text.Reset()
	}
}

// Message returns the model's message as it stands: a reasoning part once it has started to think, then toolParts,
// then a text part when the model wrote any: the answers and the text of the current model call (engine.Message).
func (w *Written) Message(toolParts ...dialog.Part) dialog.Message {
	text := w.text.String()
	for _, answer := range slices.Backward(w.answers) {
		text = strings.TrimRight(answer, "\n") + "\n\n" + strings.TrimLeft(text, "\n")
	}
	if len(w.answers) > 0 {
		text = strings.TrimRight(text, "\n")
	}
	return engine.Message(w.thought, w.reasoning.String(), text, toolParts...)
}

// report gives the watcher the message as it stands.
func (w *Written) report() {
	if w.watch != nil {
		w.watch(w.Message())
	}
}

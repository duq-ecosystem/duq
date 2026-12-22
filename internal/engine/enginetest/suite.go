package enginetest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// readNote is the arguments of the calls of read_note.
const readNote = `{"path":"a.md"}`

// notes returns the recording provider of the tool read_note, whose call returns err when it is set and the note
// otherwise.
func notes(err error) *toolstest.Memory {
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note", Description: "Reads a note.", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "the note"}, err
		})
	return provider
}

// contractCase is one case of the contract: a script, the provider the request offers, nil for none, and what the step
// returns.
type contractCase struct {
	name   string
	script Script
	tools  *toolstest.Memory
	// want is the reply's message, its tool parts without their identifiers.
	want  dialog.Message
	usage dialog.Usage
	// calls is the number of calls the provider is given.
	calls int
	// failure, when it is set, is what the text of the step's error holds.
	failure string
	// watched is the text of the last report to the watcher.
	watched string
}

// Contract runs the contract of engine.Engine on the engines newEngine returns, each playing the script of its case:
// one step of a request whose last message is the user's, with the recording provider of toolstest when the case
// offers tools.
func Contract(t *testing.T, newEngine func(t *testing.T, script Script) engine.Engine) {
	t.Helper()
	first := dialog.Usage{InputTokens: 100, OutputTokens: 20, CacheReadInputTokens: 50}
	last := dialog.Usage{InputTokens: 140, OutputTokens: 10, CacheReadInputTokens: 100}
	reading := []ToolCall{{Name: "read_note", Arguments: json.RawMessage(readNote)}}
	called := dialog.ToolCalled("", "read_note", json.RawMessage(readNote), "the note", false)
	failed := errors.New("the journal failed")
	for _, c := range []contractCase{
		{
			name:   "an_answer",
			script: Script{Calls: []Call{{Text: "pong", Usage: last}}},
			want:   dialog.TextMessage(dialog.Assistant, "pong"), usage: last, watched: "pong",
		},
		{
			// Pipeline: A reply has its parts in the port's order.
			name:   "a_reply_has_its_parts_in_the_ports_order",
			script: Script{Calls: []Call{{Reasoning: "Think", Tools: reading, Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(nil), want: engine.Message(true, "Think", "Done.", called...), usage: last, calls: 1, watched: "Done.",
		},
		{
			// Pipeline: Text written before a tool call is not in the reply.
			name:   "text_written_before_a_tool_call_is_not_in_the_reply",
			script: Script{Calls: []Call{{Text: "Let me look.", Tools: reading, Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(nil), want: engine.Message(false, "", "Done.", called...), usage: last, calls: 1, watched: "Done.",
		},
		{
			// Pipeline: A step with two model calls reports the second call's usage.
			name:   "a_step_with_two_model_calls_reports_the_second_calls_usage",
			script: Script{Calls: []Call{{Tools: reading, Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(nil), want: engine.Message(false, "", "Done.", called...), usage: last, calls: 1, watched: "Done.",
		},
		{
			// Pipeline: A call of a tool that was not offered does not fail the step.
			name: "a_call_of_a_tool_that_was_not_offered_does_not_fail_the_step",
			script: Script{Calls: []Call{
				{Tools: []ToolCall{{Name: "delete_note", Arguments: json.RawMessage(readNote)}}, Usage: first}, {Text: "I cannot.", Usage: last},
			}},
			tools: notes(nil), want: dialog.TextMessage(dialog.Assistant, "I cannot."), usage: last, watched: "I cannot.",
		},
		{
			name:   "a_call_of_a_tool_when_none_was_offered_does_not_fail_the_step",
			script: Script{Calls: []Call{{Tools: reading, Usage: first}, {Text: "I cannot.", Usage: last}}},
			want:   dialog.TextMessage(dialog.Assistant, "I cannot."), usage: last, watched: "I cannot.",
		},
		{
			// Pipeline: An answer without usage fails the step on every engine.
			name:    "an_answer_without_usage_fails_the_step",
			script:  Script{Calls: []Call{{Text: "pong"}}, NoUsage: true},
			failure: engine.ErrNoUsage.Error(),
		},
		{
			name:   "an_error_of_the_tools_call_fails_the_step",
			script: Script{Calls: []Call{{Tools: reading, Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(failed), calls: 1, failure: failed.Error(),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			c.run(t, newEngine(t, c.script))
		})
	}
}

// run runs one step of e and checks what it returns.
func (c contractCase) run(t *testing.T, e engine.Engine) {
	t.Helper()
	var watched []dialog.Message
	req := engine.Request{
		System:   "You are Duq.",
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "Read my note.")},
		Watch:    func(m dialog.Message) { watched = append(watched, m) },
	}
	if c.tools != nil {
		req.Tools = c.tools
	}
	reply, err := e.Step(t.Context(), req)
	if c.tools != nil && len(c.tools.Calls()) != c.calls {
		t.Errorf("Step called the provider %+v; want %d calls of read_note", c.tools.Calls(), c.calls)
	}
	switch {
	case c.failure != "":
		if err == nil || !strings.HasPrefix(err.Error(), c.failure) {
			t.Errorf("Step = %+v, %v; want an error that begins with %q", reply, err, c.failure)
		}
	case err != nil:
		t.Errorf("Step = _, %v; want nil", err)
	default:
		if got := withoutIdentifiers(t, reply.Message); !reflect.DeepEqual(got, c.want) || reply.Usage != c.usage {
			t.Errorf("Step = the message %+v and the usage %+v; want %+v and %+v", got, reply.Usage, c.want, c.usage)
		}
		c.reported(t, watched)
	}
}

// reported checks that the last report to the watcher holds the text the case names.
func (c contractCase) reported(t *testing.T, watched []dialog.Message) {
	t.Helper()
	if len(watched) == 0 || watched[len(watched)-1].Text() != c.watched {
		t.Errorf("Step reported %+v; want the text %q last", watched, c.watched)
	}
}

// withoutIdentifiers returns the message with the identifiers of its tool parts emptied, once each response has been
// seen to hold the identifier, not empty, of the call before it.
func withoutIdentifiers(t *testing.T, m dialog.Message) dialog.Message {
	t.Helper()
	parts := make([]dialog.Part, len(m.Parts))
	for i, p := range m.Parts {
		if p.Type == dialog.ToolResponse && (p.ID == "" || i == 0 || m.Parts[i-1].ID != p.ID) {
			t.Errorf("the tool response %+v does not hold the identifier of the call before it", p)
		}
		p.ID = ""
		parts[i] = p
	}
	return dialog.Message{Role: m.Role, Parts: parts}
}

package enginetest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// readNote is the arguments of the calls of read_note.
const readNote = `{"path":"a.md"}`

// errNotConcurrent is the error of a call of read_note when expected sibling calls do not overlap in flight.
var errNotConcurrent = errors.New("tool calls of the step did not run concurrently")

// notes returns the recording provider of the tool read_note, whose n-th call, counted from one, returns what fails
// says of n, nil for no error, and the note, and errNotConcurrent when fewer than concurrent calls run in flight at
// once. A call returns once everything else in the bubble of its test waits, so that any call the engine makes beside
// it has begun by then.
func notes(concurrent int32, fails func(n int) error) *toolstest.Memory {
	var running, peak, calls atomic.Int32
	var waiter atomic.Bool
	var initOnce sync.Once
	var released chan struct{}
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "read_note", Description: "Reads a note.", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			initOnce.Do(func() { released = make(chan struct{}) })
			cur := running.Add(1)
			defer running.Add(-1)
			for {
				seen := peak.Load()
				if cur <= seen || peak.CompareAndSwap(seen, cur) {
					break
				}
			}
			n := int(calls.Add(1))
			switch {
			case concurrent <= 1:
				synctest.Wait()
			case waiter.CompareAndSwap(false, true):
				synctest.Wait()
				close(released)
			default:
				select {
				case <-released:
				case <-ctx.Done():
					return tools.Result{}, ctx.Err()
				}
			}
			if peak.Load() < concurrent {
				return tools.Result{}, errNotConcurrent
			}
			return tools.Result{Content: "the note"}, fails(n)
		})
	return provider
}

// never is the error of the calls of a provider that fails none.
func never(int) error { return nil }

// contractCase is one case of the contract: a script, the provider the request offers, nil for none, and what the step
// returns.
type contractCase struct {
	name   string
	script Script
	tools  *toolstest.Memory
	// want is the reply's message, its tool parts without their identifiers; its text is the last report to the watcher.
	want dialog.Message
	// calls is the number of calls the provider is given.
	calls int
	// failure, when it is set, is what the text of the step's error holds.
	failure string
	// again runs the step a second time on the same engine, which then returns want.
	again bool
	// stopped ends the context of the step with a message on its way; the step returns its error.
	stopped bool
}

// Contract runs the contract of engine.Engine on the engines newEngine returns, each playing the script of its case:
// one step of a request whose last message is the user's, with the recording provider of toolstest when the case
// offers tools, in a bubble of testing/synctest. The messages a model call of the script reads arrive on Request.Joining,
// which stays open, during the call before it: while its tool runs, or once its text is reported. The usage of a reply is
// the accumulated usage across all model calls of its script.
func Contract(t *testing.T, newEngine func(t *testing.T, script Script) engine.Engine) {
	t.Helper()
	first, last := dialog.Usage{InputTokens: 100, OutputTokens: 20, CacheReadInputTokens: 50, CacheCreationInputTokens: 15, ReasoningOutputTokens: 7}, dialog.Usage{InputTokens: 140, OutputTokens: 10, CacheReadInputTokens: 100, CacheCreationInputTokens: 20, ReasoningOutputTokens: 3}
	reading := []ToolCall{{Name: "read_note", Arguments: json.RawMessage(readNote)}}
	called := dialog.ToolCalled("", "read_note", json.RawMessage(readNote), "the note", false)
	failed := errors.New("the journal failed")
	cases := []contractCase{
		{
			name:   "an_answer",
			script: Script{Calls: []Call{{Text: "pong", Usage: last}}},
			want:   dialog.TextMessage(dialog.Assistant, "pong"),
		},
		{
			// Pipeline: A reply has its parts in the port's order.
			name:   "a_reply_has_its_parts_in_the_ports_order",
			script: Script{Calls: []Call{{Reasoning: "Think", Tools: reading, Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(1, never), want: engine.Message(true, "Think", "Done.", called...), calls: 1,
		},
		{
			// Pipeline: Text written before a tool call is not in the reply.
			name:   "text_written_before_a_tool_call_is_not_in_the_reply",
			script: Script{Calls: []Call{{Text: "Let me look.", Tools: reading, Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(1, never), want: engine.Message(false, "", "Done.", called...), calls: 1,
		},
		{
			// Pipeline: A step with two model calls reports the second call's usage.
			name:   "a_step_with_two_model_calls_accumulates_their_usage",
			script: Script{Calls: []Call{{Tools: reading, Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(1, never), want: engine.Message(false, "", "Done.", called...), calls: 1,
		},
		{
			// Pipeline: A step's tool calls run concurrently and keep call order.
			name:   "the_tool_calls_of_a_step_run_concurrently_and_keep_call_order",
			script: Script{Calls: []Call{{Tools: slices.Repeat(reading, 2), Usage: first}, {Text: "Done.", Usage: last}}},
			tools:  notes(2, never), want: engine.Message(false, "", "Done.", slices.Repeat(called, 2)...), calls: 2,
		},
		{
			// Pipeline: A call of a tool that was not offered does not fail the step.
			name: "a_call_of_a_tool_that_was_not_offered_does_not_fail_the_step",
			script: Script{Calls: []Call{
				{Tools: []ToolCall{{Name: "delete_note", Arguments: json.RawMessage(readNote)}}, Usage: first}, {Text: "I cannot.", Usage: last},
			}},
			tools: notes(1, never), want: dialog.TextMessage(dialog.Assistant, "I cannot."),
		},
		{
			name:   "a_call_of_a_tool_when_none_was_offered_does_not_fail_the_step",
			script: Script{Calls: []Call{{Tools: reading, Usage: first}, {Text: "I cannot.", Usage: last}}},
			want:   dialog.TextMessage(dialog.Assistant, "I cannot."),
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
			tools:  notes(1, func(int) error { return failed }), calls: 1, failure: failed.Error(),
		},
	}
	for _, c := range append(cases, joiningCases(first, last)...) {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { c.run(t, newEngine(t, c.script), sumScriptUsage(c.script)) })
		})
	}
}

func sumScriptUsage(script Script) dialog.Usage {
	total := dialog.Usage{UsageState: dialog.UsageUnavailable}
	for _, call := range script.Calls {
		total = total.Add(call.Usage)
	}
	return total
}

// joiningCases returns the cases of the contract in which messages join the step, whose model calls have the usage first
// and, the last one, last.
func joiningCases(first, last dialog.Usage) []contractCase {
	reading := []ToolCall{{Name: "read_note", Arguments: json.RawMessage(readNote)}}
	called := dialog.ToolCalled("", "read_note", json.RawMessage(readNote), "the note", false)
	failed := errors.New("the journal failed")
	atSecond := func(n int) error {
		if n == 2 {
			return failed
		}
		return nil
	}
	return []contractCase{
		{
			// Pipeline: A message that comes while a tool runs is read by the next model call.
			name: "a_message_that_comes_while_a_tool_runs_is_read_by_the_next_model_call",
			script: Script{Calls: []Call{
				{Text: "Let me look.", Tools: reading, Usage: first}, {Joined: []string{"the other one"}, Text: "Done.", Usage: last},
			}},
			tools: notes(1, never), want: engine.Message(false, "", "Done.", called...), calls: 1,
		},
		{
			// Pipeline: An answer that a message continues is kept.
			name:   "an_answer_that_a_message_continues_is_kept",
			script: Script{Calls: []Call{{Text: "A", Usage: first}, {Joined: []string{"and B"}, Text: "B", Usage: last}}},
			want:   dialog.TextMessage(dialog.Assistant, "A\n\nB"), again: true,
		},
		{
			// Pipeline: Two messages in one step are both read.
			name: "two_messages_in_one_step_are_both_read",
			script: Script{Calls: []Call{
				{Tools: reading, Usage: first}, {Joined: []string{"one more"}, Tools: reading, Usage: first},
				{Joined: []string{"and another"}, Text: "Done.", Usage: last},
			}},
			tools: notes(1, never), want: engine.Message(false, "", "Done.", slices.Repeat(called, 2)...), calls: 2,
		},
		{
			// Pipeline: A step that fails after it took a message leaves a working engine.
			name: "a_step_that_fails_after_it_took_a_message_leaves_a_working_engine",
			script: Script{Calls: []Call{
				{Tools: reading, Usage: first}, {Joined: []string{"one more"}, Tools: reading, Usage: first}, {Text: "Done.", Usage: last},
			}},
			tools: notes(1, atSecond), want: engine.Message(false, "", "Done.", slices.Repeat(called, 2)...),
			calls: 2, failure: failed.Error(), again: true,
		},
		{
			// Pipeline: A step whose caller stops it while a message arrives leaves nothing running.
			name: "a_step_whose_caller_stops_it_while_a_message_arrives_leaves_nothing_running",
			script: Script{Calls: []Call{
				{Tools: reading, Usage: first}, {Joined: []string{"one more"}, Text: "Done.", Usage: last},
			}},
			tools: notes(1, never), calls: 1, failure: context.Canceled.Error(), stopped: true,
		},
	}
}

// run runs the step of the case on e, twice when it runs again, and checks what it returns, with the usage.
func (c contractCase) run(t *testing.T, e engine.Engine, usage dialog.Usage) {
	t.Helper()
	c.step(t, e, usage)
	if c.again {
		c.calls, c.failure = 2*c.calls, ""
		c.step(t, e, usage)
	}
}

// step runs one step of e and checks what it returns, with the usage.
func (c contractCase) step(t *testing.T, e engine.Engine, usage dialog.Usage) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	owner := &owner{script: c.script, joining: make(chan dialog.Message), ended: ctx.Done()}
	if c.stopped {
		owner.stop = cancel
	}
	var watched []dialog.Message
	req := engine.Request{
		System:   "You are Duq.",
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "Read my note.")},
		Watch: func(m dialog.Message) {
			watched = append(watched, m)
			owner.reads(m.Text())
		},
		Joining: owner.joining,
	}
	if c.tools != nil {
		req.Tools = owner.beside(c.tools)
	}
	reply, err := e.Step(ctx, req)
	c.called(t)
	switch {
	case c.failure != "":
		if err == nil || !strings.HasPrefix(err.Error(), c.failure) {
			t.Errorf("Step = %+v, %v; want an error that begins with %q", reply, err, c.failure)
		}
	case err != nil:
		t.Errorf("Step = _, %v; want nil", err)
	default:
		sent := owner.sentCount()
		if got := withoutIdentifiers(t, reply.Message); !reflect.DeepEqual(got, c.want) || reply.Usage != usage || reply.Joined != sent {
			t.Errorf("Step = the message %+v, the usage %+v and %d joined; want %+v, %+v and %d", got, reply.Usage, reply.Joined, c.want, usage, sent)
		}
		c.reported(t, watched)
	}
}

// called checks that the provider was given the calls of the case.
func (c contractCase) called(t *testing.T) {
	t.Helper()
	if c.tools != nil && len(c.tools.Calls()) != c.calls {
		t.Errorf("Step called the provider %+v; want %d calls of read_note", c.tools.Calls(), c.calls)
	}
}

// owner is the owner of a case, who writes the messages of the script while the step runs.
type owner struct {
	mu      sync.Mutex
	script  Script
	joining chan dialog.Message
	ended   <-chan struct{}
	// stop, when it is set, ends the context of the step after a tool's call, with a message on its way.
	stop func()
	// call is the model call the step is in, sent the count of the messages sent, and remaining the tools left in that call.
	call, sent, remaining int
}

func (o *owner) sentCount() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.sent
}

func (o *owner) onToolCall() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var texts []string
	if o.remaining == 0 {
		for o.call < len(o.script.Calls) && len(o.script.Calls[o.call].Tools) == 0 {
			o.call++
		}
		if o.call < len(o.script.Calls) {
			o.remaining = len(o.script.Calls[o.call].Tools)
		}
		o.call++
		texts = o.nextJoined()
	}
	if o.remaining > 0 {
		o.remaining--
	}
	return texts
}

// beside returns the provider whose first call of a model call also has the owner write.
func (o *owner) beside(provider tools.Provider) tools.Provider {
	return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) {
		list, err := provider.List(ctx)
		list = slices.Clone(list)
		for i, t := range list {
			list[i].Call = func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
				o.sendJoined(o.onToolCall())
				res, err := t.Call(ctx, arguments)
				if o.stop != nil {
					o.stop()
				}
				return res, err
			}
		}
		return list, err
	})
}

// reads has the owner write once the text of a model call without a tool, before the last, is reported.
func (o *owner) reads(text string) {
	o.mu.Lock()
	var texts []string
	if o.call < len(o.script.Calls)-1 && len(o.script.Calls[o.call].Tools) == 0 && strings.HasSuffix(text, o.script.Calls[o.call].Text) {
		o.call++
		texts = o.nextJoined()
	}
	o.mu.Unlock()
	o.sendJoined(texts)
}

func (o *owner) nextJoined() []string {
	if o.call >= len(o.script.Calls) || len(o.script.Calls[o.call].Joined) == 0 {
		return nil
	}
	texts := o.script.Calls[o.call].Joined
	o.sent += len(texts)
	return texts
}

// sendJoined sends the messages the model call reads on their way, and returns once everything else waits.
func (o *owner) sendJoined(texts []string) {
	if len(texts) == 0 {
		return
	}
	go func() {
		for _, text := range texts {
			select {
			case o.joining <- dialog.TextMessage(dialog.User, text):
			case <-o.ended:
				return
			}
		}
	}()
	synctest.Wait()
}

// reported checks that the last report to the watcher holds the text of the reply.
func (c contractCase) reported(t *testing.T, watched []dialog.Message) {
	t.Helper()
	if len(watched) == 0 || watched[len(watched)-1].Text() != c.want.Text() {
		t.Errorf("Step reported %+v; want the text %q last", watched, c.want.Text())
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

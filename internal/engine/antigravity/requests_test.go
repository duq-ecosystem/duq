package antigravity

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
)

// unnoted returns the texts of the requests joined, without the note each request but the last ends with; it fails the
// test when a request is above the bound, is not valid UTF-8 or, not being the last, lacks the note.
func unnoted(t *testing.T, reqs [][]acp.ContentBlock) string {
	t.Helper()
	var whole strings.Builder
	for i, req := range reqs {
		text := strings.Join(texts(req), "")
		if len(text) > requestLimit || !utf8.ValidString(text) {
			t.Errorf("request %d is %d bytes, valid UTF-8 %t; want at most %d and valid", i, len(text), utf8.ValidString(text), requestLimit)
		}
		if i < len(reqs)-1 {
			cut, noted := strings.CutSuffix(text, goesOn)
			if !noted {
				t.Errorf("request %d of %d bytes does not end with the note that the message goes on", i, len(text))
			}
			text = cut
		}
		whole.WriteString(text)
	}
	return whole.String()
}

// Pipeline: A prompt at the bound is one request and a byte more makes two.
func TestAPromptAtTheBoundIsOneRequestAndAByteMoreMakesTwo(t *testing.T) {
	t.Parallel()
	prompt := []string{"summary", strings.Repeat("h", requestLimit-len("summary")-len("last")), "last"}
	if got := requests(prompt); len(got) != 1 || !reflect.DeepEqual(texts(got...), prompt) {
		t.Errorf("requests of a prompt of %d bytes = %d requests of %d blocks; want one of the three texts", requestLimit, len(got), len(texts(got...)))
	}
	longer := []string{prompt[0], prompt[1], "last!"}
	got := requests(longer)
	if len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 1 || len(got[0][0].Text.Text) != requestLimit {
		t.Fatalf("requests of a prompt of %d bytes = %d requests; want two of one block, the first of %d bytes", requestLimit+1, len(got), requestLimit)
	}
	if whole := unnoted(t, got); whole != strings.Join(longer, "") {
		t.Errorf("the two requests without the note are %d bytes; want the %d of the prompt", len(whole), requestLimit+1)
	}
}

// long is a request whose prompt in a fresh session makes three requests.
var long = engine.Request{System: "System text.", Messages: []dialog.Message{
	dialog.TextMessage(dialog.User, "hi"), dialog.TextMessage(dialog.Assistant, strings.Repeat("h", 400_000)), dialog.TextMessage(dialog.User, "next"),
}}

// Pipeline: A prompt above the bound reaches the session as requests in order.
func TestAPromptAboveTheBoundReachesTheSessionAsRequestsInOrder(t *testing.T) {
	t.Parallel()
	a := &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage}}
	e, _ := served(t, a)
	reply, err := e.Step(t.Context(), long)
	if err != nil || reply.Session != "s1" || len(a.metas) != 1 || len(a.prompts) != 3 {
		t.Fatalf("Step(long) = session %q, %v, with %d new sessions and %d prompts; want s1, nil, one session and three prompts", reply.Session, err, len(a.metas), len(a.prompts))
	}
	if whole, want := unnoted(t, a.prompts), strings.Join(transcript.Prompt(long, true), ""); whole != want {
		t.Errorf("the three prompts without their notes are %d bytes; want the %d of the prompt, in order", len(whole), len(want))
	}
}

// Pipeline: A request that only carries the context writes nothing and runs no tool.
func TestARequestThatOnlyCarriesTheContextWritesNothingAndRunsNoTool(t *testing.T) {
	t.Parallel()
	a := &acpAgent{
		carried: &acpAgent{
			asked: []string{"mcp_duq_read_note"}, updates: []acp.SessionUpdate{acp.UpdateAgentThoughtText("thinking"), acp.UpdateAgentMessageText("OK")},
			response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage},
		},
		updates:  []acp.SessionUpdate{acp.UpdateAgentMessageText("done")},
		response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: &acp.Usage{InputTokens: 50_000, OutputTokens: 5, CachedReadTokens: acp.Ptr[int64](0)}},
	}
	e, _ := served(t, a)
	provider := notes("Reads a note")
	req := long
	req.Tools = provider
	var watched []dialog.Message
	req.Watch = func(m dialog.Message) { watched = append(watched, m) }
	reply, err := e.Step(t.Context(), req)
	want := engine.Reply{Message: engine.Message(false, "", "done"), Usage: dialog.Usage{InputTokens: 50_000, OutputTokens: 5}, Session: "s1"}
	if err != nil || !reflect.DeepEqual(reply, want) {
		t.Errorf("Step(req) = %+v, %v; want %+v, nil", reply, err, want)
	}
	if !reflect.DeepEqual(a.answers, []string{"deny", "deny"}) || len(provider.Calls()) != 0 {
		t.Errorf("the permission requests of the carrying requests were answered %q and the tool called %d times; want deny twice and no call", a.answers, len(provider.Calls()))
	}
	if !reflect.DeepEqual(watched, []dialog.Message{want.Message}) {
		t.Errorf("the watcher was given %+v; want the answer of the last request alone", watched)
	}
}

// Pipeline: A carrying request that fails fails the step.
func TestACarryingRequestThatFailsFailsTheStep(t *testing.T) {
	t.Parallel()
	a := &acpAgent{
		carried:  &acpAgent{response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn}},
		response: acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: promptUsage},
	}
	e, _ := served(t, a)
	if _, err := e.Step(t.Context(), long); !errors.Is(err, engine.ErrNoUsage) || len(a.prompts) != 1 {
		t.Errorf("Step(long) = %v after %d prompts; want %v after one", err, len(a.prompts), engine.ErrNoUsage)
	}
}

// Pipeline: The pieces of a prompt are its text whole.
func TestThePiecesOfAPromptAreItsTextWhole(t *testing.T) {
	t.Parallel()
	before := strings.Repeat("a", requestLimit-len(goesOn)-1)
	prompt := []string{before, "€", strings.Repeat("b", 400_000-len(before)-len("€"))}
	got := requests(prompt)
	if whole := unnoted(t, got); len(got) != 3 || whole != strings.Join(prompt, "") {
		t.Errorf("requests of a prompt of 400000 bytes = %d requests of %d bytes without their notes; want three that are the prompt", len(got), len(whole))
	}
}

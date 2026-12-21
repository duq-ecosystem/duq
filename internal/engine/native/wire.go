package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/openai/openai-go/v4"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The texts of these errors are shown to the owner as sentences, so they end with a period.
var (
	errBalance     = errors.New("the model provider's balance is used up.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	errStreamEnded = errors.New("the model provider's stream ended early.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
)

// reasoningField is the field the provider adds to a message of the protocol for the model's reasoning.
const reasoningField = "reasoning_content"

// completion is the provider's completion of a call, with the reasoning the provider streams beside the protocol and
// whether it reported the call's usage.
type completion struct {
	openai.ChatCompletion
	reasoning string
	reported  bool
}

// reasoning returns the piece of the model's reasoning a delta carries, empty when it carries none.
func reasoning(delta openai.ChatCompletionChunkChoiceDelta) (string, error) {
	field, ok := delta.JSON.ExtraFields[reasoningField]
	if !ok {
		return "", nil
	}
	var piece string
	if err := json.Unmarshal([]byte(field.Raw()), &piece); err != nil {
		return "", fmt.Errorf("the model provider sent the reasoning %s: %w", field.Raw(), err)
	}
	return piece, nil
}

// indexed returns the error of a tool call of the chunk at a negative index; the accumulator would read -1 as 0.
func indexed(chunk openai.ChatCompletionChunk) error {
	for _, choice := range chunk.Choices {
		for _, tc := range choice.Delta.ToolCalls {
			if tc.Index < 0 {
				return fmt.Errorf("the model provider sent negative tool call index %d", tc.Index)
			}
		}
	}
	return nil
}

// add returns total with the usage of the completion added.
func (c completion) add(total dialog.Usage) dialog.Usage {
	return dialog.Usage{
		InputTokens:          total.InputTokens + c.Usage.PromptTokens,
		OutputTokens:         total.OutputTokens + c.Usage.CompletionTokens,
		CacheReadInputTokens: total.CacheReadInputTokens + c.Usage.PromptTokensDetails.CachedTokens,
	}
}

// reply returns the model's message, a reasoning part when it thought, then toolParts, then its text, with its usage
// added to total, or the error its finish reason, its empty text or its missing usage names.
func (c completion) reply(total dialog.Usage, toolParts []dialog.Part) (engine.Reply, error) {
	choice := c.Choices[0]
	switch choice.FinishReason {
	case "stop":
	case "length":
		return engine.Reply{}, engine.ErrCutOff
	case "content_filter":
		return engine.Reply{}, engine.ErrRefused
	default:
		return engine.Reply{}, fmt.Errorf("the model call ended early: %s.", choice.FinishReason) //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	}
	if choice.Message.Content == "" {
		return engine.Reply{}, engine.ErrNoText
	}
	if !c.reported {
		return engine.Reply{}, engine.ErrNoUsage
	}
	message := engine.Message(c.reasoning != "", c.reasoning, choice.Message.Content, toolParts...)
	return engine.Reply{Message: message, Usage: c.add(total)}, nil
}

// named returns the error of a failed request as the step names it: the status 401 is engine.ErrSignedOut, 402
// errBalance, any other the provider's status and message, or the status text when the provider gives none.
func named(err error) error {
	var failure *openai.Error
	if !errors.As(err, &failure) {
		return err
	}
	switch failure.StatusCode {
	case http.StatusUnauthorized:
		return engine.ErrSignedOut
	case http.StatusPaymentRequired:
		return errBalance
	}
	message := failure.Message
	if message == "" {
		message = http.StatusText(failure.StatusCode)
	}
	return fmt.Errorf("the model provider answered %d: %s", failure.StatusCode, message)
}

// round is one tool round of a step: the model's reasoning and text before its calls, then the calls and their
// answers.
type round struct {
	reasoning, text string
	parts           []dialog.Part
}

// answer adds a call of the round and its result.
func (r *round) answer(id, name string, args json.RawMessage, res tools.Result) {
	r.parts = append(r.parts,
		dialog.Part{Type: dialog.ToolCall, ID: id, Name: name, Arguments: args},
		dialog.Part{Type: dialog.ToolResponse, ID: id, Name: name, Content: res.Content, IsError: res.IsError},
	)
}

// answered reports whether the round has an answer to its last call, so that what comes next begins another round.
func (r round) answered() bool {
	return len(r.parts) > 0 && r.parts[len(r.parts)-1].Type == dialog.ToolResponse
}

// messages returns the messages of the round: the model's message with the round's reasoning, text and calls, then
// a tool message for every answer.
func (r round) messages() []openai.ChatCompletionMessageParamUnion {
	asked := openai.ChatCompletionAssistantMessageParam{}
	asked.Content.OfString = openai.String(r.text)
	if r.reasoning != "" {
		asked.SetExtraFields(map[string]any{reasoningField: r.reasoning})
	}
	out := []openai.ChatCompletionMessageParamUnion{{OfAssistant: &asked}}
	for _, p := range r.parts {
		if p.Type == dialog.ToolResponse {
			out = append(out, openai.ToolMessage(p.Content, p.ID))
			continue
		}
		asked.ToolCalls = append(asked.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
			OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
				ID:       p.ID,
				Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: p.Name, Arguments: string(tools.Arguments(string(p.Arguments)))},
			},
		})
	}
	return out
}

// replay returns the messages of a model's message with tool parts in one pass over its parts: a round of
// calls ends with the answer to its last call, and reasoning or text after it begins the next; the text after the
// last round is a message of its own.
func replay(m dialog.Message) []openai.ChatCompletionMessageParamUnion {
	var out []openai.ChatCompletionMessageParamUnion
	var r round
	for _, p := range m.Parts {
		if p.Type != dialog.ToolResponse && r.answered() {
			out = append(out, r.messages()...)
			r = round{}
		}
		switch p.Type {
		case dialog.Reasoning:
			r.reasoning += p.Content
		case dialog.Text:
			r.text += p.Content
		case dialog.ToolCall, dialog.ToolResponse:
			r.parts = append(r.parts, p)
		}
	}
	if len(r.parts) > 0 || r.text != "" {
		out = append(out, r.messages()...)
	}
	return out
}

// messages returns the messages of a call: the system text, the summary as a user message when there is one, and
// every message of the request. Neighbouring text messages of one role are joined into one, their texts separated by
// an empty line: a provider may refuse two in a row.
func messages(req engine.Request) []openai.ChatCompletionMessageParamUnion {
	said := req.Messages
	if req.Summary != "" {
		said = append([]dialog.Message{dialog.TextMessage(dialog.User, engine.Summary(req.Summary))}, said...)
	}
	out := []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(req.System)}
	for _, m := range joined(said) {
		switch {
		case m.HasToolParts():
			out = append(out, replay(m)...)
		case m.Role == dialog.User:
			out = append(out, openai.UserMessage(m.Text()))
		default:
			out = append(out, openai.AssistantMessage(m.Text()))
		}
	}
	return out
}

// joined returns the messages with every run of neighbouring text messages of one role joined into one.
func joined(said []dialog.Message) []dialog.Message {
	var out []dialog.Message
	for _, m := range said {
		if n := len(out); n > 0 && out[n-1].Role == m.Role && !out[n-1].HasToolParts() && !m.HasToolParts() {
			out[n-1] = dialog.TextMessage(m.Role, out[n-1].Text()+"\n\n"+m.Text())
			continue
		}
		out = append(out, m)
	}
	return out
}

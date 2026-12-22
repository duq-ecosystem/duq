// Package dialog holds the values of a conversation. Their form follows the message structure of the OpenTelemetry
// semantic conventions for generative AI (A-19).
package dialog

import (
	"encoding/json"
	"slices"
	"strings"
)

// Role tells who said a message.
type Role string

// The roles of a message.
const (
	User      Role = "user"
	Assistant Role = "assistant"
)

// PartType tells what a part of a message holds.
type PartType string

// The types of a part.
const (
	Text         PartType = "text"
	Reasoning    PartType = "reasoning"
	ToolCall     PartType = "tool_call"
	ToolResponse PartType = "tool_call_response"
)

// Part is one piece of a message.
type Part struct {
	Type      PartType        `json:"type"`
	Content   string          `json:"content,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}

// Message is one message of the conversation.
type Message struct {
	Role  Role   `json:"role"`
	Parts []Part `json:"parts"`
}

// Text returns the contents of the text parts, concatenated.
func (m Message) Text() string {
	var b strings.Builder
	for _, p := range m.Parts {
		if p.Type == Text {
			b.WriteString(p.Content)
		}
	}
	return b.String()
}

// TextMessage returns the message of role that holds one text part, the text.
func TextMessage(role Role, text string) Message {
	return Message{Role: role, Parts: []Part{{Type: Text, Content: text}}}
}

// ToolCalled returns the parts of a tool call and of its response, the call first.
func ToolCalled(id, name string, arguments json.RawMessage, content string, isError bool) []Part {
	return []Part{
		{Type: ToolCall, ID: id, Name: name, Arguments: arguments},
		{Type: ToolResponse, ID: id, Name: name, Content: content, IsError: isError},
	}
}

// HasToolParts reports whether the message holds a tool call or a tool response.
func (m Message) HasToolParts() bool {
	return slices.ContainsFunc(m.Parts, func(p Part) bool { return p.Type == ToolCall || p.Type == ToolResponse })
}

// Usage is the token counts a model call reports. InputTokens is the whole input the call sent, what the runtime read
// from and wrote to its prompt cache included. CacheReadInputTokens is the part of it the runtime reported as read
// from its prompt cache, zero when it reported none; it is never above InputTokens and never added to it again.
type Usage struct {
	InputTokens          int64 `json:"input_tokens"`
	OutputTokens         int64 `json:"output_tokens"`
	CacheReadInputTokens int64 `json:"cache_read_input_tokens"`
}

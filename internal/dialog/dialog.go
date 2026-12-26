// Package dialog holds the values of a conversation. Their form follows the message structure of the OpenTelemetry
// semantic conventions for generative AI (A-19).
package dialog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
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
	Blob         PartType = "blob"
)

// Part is one piece of a message.
type Part struct {
	Type      PartType        `json:"type"`
	Content   string          `json:"content,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	MimeType  string          `json:"mime_type,omitempty"`
	Data      []byte          `json:"data,omitempty"`
}

// maxInlineTextBytes is the largest UTF-8 text file inlined into a prompt without truncation.
const maxInlineTextBytes = 512 << 10

// IsImage reports whether the blob part holds an image format natively supported by multimodal models.
func (p Part) IsImage() bool {
	if p.Type != Blob {
		return false
	}
	switch baseMime(p.MimeType) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

// IsPDF reports whether the blob part holds a PDF document.
func (p Part) IsPDF() bool {
	return p.Type == Blob && baseMime(p.MimeType) == "application/pdf"
}

// IsAudio reports whether the blob part holds an audio clip.
func (p Part) IsAudio() bool {
	return p.Type == Blob && strings.HasPrefix(baseMime(p.MimeType), "audio/")
}

// IsVideo reports whether the blob part holds a video clip.
func (p Part) IsVideo() bool {
	return p.Type == Blob && strings.HasPrefix(baseMime(p.MimeType), "video/")
}

// IsTextFile reports whether the blob part holds UTF-8 text suitable for inline display to the model.
func (p Part) IsTextFile() bool {
	if p.Type != Blob || len(p.Data) == 0 || len(p.Data) > maxInlineTextBytes {
		return false
	}
	if bytes.IndexByte(p.Data, 0) >= 0 || !utf8.Valid(p.Data) {
		return false
	}
	mt := baseMime(p.MimeType)
	if strings.HasPrefix(mt, "text/") {
		return true
	}
	switch mt {
	case "application/json", "application/xml", "application/javascript",
		"application/x-javascript", "application/yaml", "application/x-yaml",
		"application/toml", "application/x-sh", "application/sql",
		"application/octet-stream", "":
		return true
	default:
		return false
	}
}

// InlineText formats a text blob part with its filename and size header, or returns a metadata placeholder for binary blobs.
func (p Part) InlineText() string {
	name := p.Name
	if name == "" {
		name = "attachment"
	}
	mime := p.MimeType
	if mime == "" {
		mime = "application/octet-stream"
	}
	if p.IsTextFile() {
		return fmt.Sprintf("[attached file: %s (%s, %d bytes)]\n%s", name, mime, len(p.Data), string(p.Data))
	}
	return fmt.Sprintf("[attached file: %s (%s, %d bytes); binary content]", name, mime, len(p.Data))
}

// BlobNote returns a compact one-line description of a blob part without its raw data.
func (p Part) BlobNote() string {
	name := p.Name
	if name == "" {
		name = "attachment"
	}
	mime := p.MimeType
	if mime == "" {
		mime = "application/octet-stream"
	}
	return fmt.Sprintf("[attached %s (%s, %d bytes)]", name, mime, len(p.Data))
}

func baseMime(mimeType string) string {
	base, _, _ := strings.Cut(mimeType, ";")
	return strings.ToLower(strings.TrimSpace(base))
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

// HasBlobs reports whether the message holds at least one blob attachment part.
func (m Message) HasBlobs() bool {
	return slices.ContainsFunc(m.Parts, func(p Part) bool { return p.Type == Blob })
}

// Blobs returns all blob parts of the message, in order.
func (m Message) Blobs() []Part {
	var out []Part
	for _, p := range m.Parts {
		if p.Type == Blob {
			out = append(out, p)
		}
	}
	return out
}

// BlobSummary returns a concise human-readable label for the message's blob parts, or empty if none.
func (m Message) BlobSummary() string {
	blobs := m.Blobs()
	if len(blobs) == 0 {
		return ""
	}
	labels := make([]string, 0, len(blobs))
	for _, b := range blobs {
		switch {
		case b.IsImage() && (b.Name == "" || b.Name == "photo.jpg"):
			labels = append(labels, "[photo]")
		case b.Name != "":
			labels = append(labels, "[file: "+b.Name+"]")
		default:
			labels = append(labels, "[file]")
		}
	}
	return strings.Join(labels, " ")
}

// Usage is the token counts a model call reports. InputTokens is the whole input the call sent, what the runtime read
// from and wrote to its prompt cache included. CacheReadInputTokens is the part of it the runtime reported as read
// from its prompt cache, zero when it reported none; it is never above InputTokens and never added to it again.
type Usage struct {
	InputTokens          int64 `json:"input_tokens"`
	OutputTokens         int64 `json:"output_tokens"`
	CacheReadInputTokens int64 `json:"cache_read_input_tokens"`
}
